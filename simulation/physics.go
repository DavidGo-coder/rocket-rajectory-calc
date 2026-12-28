package main

import (
	"bufio"
	"fmt"
	"math"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"

	core "github.com/DavidGo-coder/rocket-trajecory-calc"
)

const (
	portConnection string = "8800"
	hostConnection string = "127.0.0.1"
	reset                 = "\x1b[0m"
	red                   = "\x1b[31m"
	green                 = "\x1b[32m"
	yellow                = "\x1b[33m"
	blue                  = "\x1b[34m"
	cyan                  = "\x1b[36m"
	bold                  = "\x1b[1m"
	purple                = "\x1b[35m"

	maxSimSteps = 40000
)

type ResultSimulation struct {
	x             float64
	y             float64
	z             float64
	trajectoryCSV string
	score         float64
	resultIndex   int
}

type trajPoint struct {
	x, y, z float64
}

type fastBody struct {
	code     string
	x, y, z  float64
	r, rSq   float64
	gm       float64
	airRes   float64
	scaleH   float64
	isOrigin bool
	isTarget bool
}

func segmentHitsSphere(x0, y0, z0, x1, y1, z1, cx, cy, cz, r, rSq float64) (bool, float64) {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	fx, fy, fz := x0-cx, y0-cy, z0-cz

	distSq := fx*fx + fy*fy + fz*fz
	c := distSq - rSq
	b := 2.0 * (fx*dx + fy*dy + fz*dz)
	a := dx*dx + dy*dy + dz*dz

	if a < 1e-12 {
		return c < -1e-3, 0.0
	}

	if c < -1e-3 || (c <= 1e-3 && b < 0) {
		return true, 0.0
	}

	disc := b*b - 4.0*a*c
	if disc < 0 {
		return false, 0.0
	}

	sqrtDisc := math.Sqrt(disc)
	t1 := (-b - sqrtDisc) / (2.0 * a)
	if t1 >= 0.0 && t1 <= 1.0 {
		return true, t1
	}
	return false, 0.0
}

func segmentMinDistSqToPoint(x0, y0, z0, x1, y1, z1, tx, ty, tz float64) float64 {
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	lenSq := dx*dx + dy*dy + dz*dz
	if lenSq < 1e-12 {
		ex, ey, ez := tx-x0, ty-y0, tz-z0
		return ex*ex + ey*ey + ez*ez
	}
	t := ((tx-x0)*dx + (ty-y0)*dy + (tz-z0)*dz) / lenSq
	if t < 0.0 {
		t = 0.0
	} else if t > 1.0 {
		t = 1.0
	}
	ex := tx - (x0 + t*dx)
	ey := ty - (y0 + t*dy)
	ez := tz - (z0 + t*dz)
	return ex*ex + ey*ey + ez*ez
}

func calculateOneRocketTrajectory(channelResultSimulation chan ResultSimulation, wg *sync.WaitGroup, index int, targetX, targetY, targetZ float64, pitchDegree, yawDegree, firstFuel, secondFuel, firstBurnRate, secondBurnRate, bodyMass, engineEfficiency, gravityLimit float64, originCode string, bodies []fastBody, originExtGravAx, originExtGravAy, originExtGravAz float64, hasOriginBody bool, originX, originY, originZ float64, targetBodyRadius float64) {
	defer wg.Done()

	pitchRadians := pitchDegree * math.Pi / 180.0
	yawRadians := yawDegree * math.Pi / 180.0

	directX := math.Cos(pitchRadians) * math.Cos(yawRadians)
	directY := math.Sin(pitchRadians)
	directZ := math.Cos(pitchRadians) * math.Sin(yawRadians)

	isSpaceOrigin := originCode == "Sp"
	initialDistSq := targetX*targetX + targetY*targetY + targetZ*targetZ
	initialDist := math.Sqrt(initialDistSq)

	if !isSpaceOrigin && directY <= 0.0 {
		channelResultSimulation <- ResultSimulation{
			x:             0,
			y:             0,
			z:             0,
			score:         initialDist + core.FailedLaunchPenalty*2.0,
			trajectoryCSV: "0.0,0.0,0.0",
			resultIndex:   index,
		}
		return
	}

	if firstBurnRate <= 0 {
		firstFuel = 0
	}
	if secondBurnRate <= 0 {
		secondFuel = 0
	}

	timeFirstStage := 0.0
	if firstFuel > 0 {
		timeFirstStage = firstFuel / firstBurnRate
	}
	timeSecondStage := 0.0
	if secondFuel > 0 {
		timeSecondStage = secondFuel / secondBurnRate
	}

	totalBurnTime := timeFirstStage + timeSecondStage
	estCruisingSpeed := math.Max(500.0, engineEfficiency*0.8)
	flightByDistance := initialDist / estCruisingSpeed
	dynamicTimeSimulation := math.Max(100.0, totalBurnTime+math.Max(60.0, totalBurnTime*0.5)+flightByDistance*1.5)

	if gravityLimit <= 0.0 {
		gravityLimit = core.StructuralGThreshold
	}

	vx, vy, vz := 0.0, 0.0, 0.0
	x, y, z := 0.0, 0.0, 0.0
	maxOriginAltitude := 0.0
	minDistToTargetSq := initialDistSq
	minDistToTarget := initialDist

	pts := make([]trajPoint, 1, 256)
	pts[0] = trajPoint{0, 0, 0}

	totalFuel := firstFuel + secondFuel
	massFirstStage := 0.0
	if totalFuel > 0 {
		massFirstStage = (bodyMass * 0.6) * (firstFuel / totalFuel)
	}

	structuralFailure := false
	crashed := false
	hitTargetBody := false
	maxGLoad := 0.0
	firstStageDropped := false
	rocketLifted := isSpaceOrigin

	elapsedTime := 0.0
	stepCounter := 0
	lastRecordTime := 0.0
	recordInterval := 1.0
	stepLimit := min(maxSimSteps, core.MaxSteps)

	for elapsedTime < dynamicTimeSimulation && stepCounter < stepLimit {
		stepCounter++

		if firstFuel <= 0 && !firstStageDropped {
			bodyMass = math.Max(0.1, bodyMass-massFirstStage)
			firstStageDropped = true
		}

		currentMass := math.Max(0.1, bodyMass+firstFuel+secondFuel)

		var gravAx, gravAy, gravAz float64
		minSurfaceAlt := math.Inf(1)
		var nearestAirRes, nearestScaleH float64

		for i := range bodies {
			b := &bodies[i]
			rx := b.x - x
			ry := b.y - y
			rz := b.z - z
			distSq := rx*rx + ry*ry + rz*rz
			if distSq < 1.0 {
				distSq = 1.0
			}
			dist := math.Sqrt(distSq)

			alt := dist - b.r
			if alt < minSurfaceAlt {
				minSurfaceAlt = alt
				nearestAirRes = b.airRes
				nearestScaleH = b.scaleH
			}
			if b.isOrigin && alt > maxOriginAltitude {
				maxOriginAltitude = alt
			}

			if b.gm > 0 {
				invDist := 1.0 / dist
				gMag := b.gm / distSq
				gravAx += gMag * rx * invDist
				gravAy += gMag * ry * invDist
				gravAz += gMag * rz * invDist
			}
		}

		gravAx -= originExtGravAx
		gravAy -= originExtGravAy
		gravAz -= originExtGravAz

		vSq := vx*vx + vy*vy + vz*vz
		v := math.Sqrt(vSq)
		enginesOff := firstFuel <= 0 && secondFuel <= 0

		if !rocketLifted && enginesOff {
			break
		}

		inVacuum := nearestAirRes <= 0 || minSurfaceAlt > nearestScaleH*8.0
		var dt float64
		if !inVacuum {
			dt = 0.02
		} else if !enginesOff {
			dt = 0.25
		} else {
			dxT, dyT, dzT := targetX-x, targetY-y, targetZ-z
			distToTargetNow := math.Sqrt(dxT*dxT + dyT*dyT + dzT*dzT)
			gravMag := math.Sqrt(gravAx*gravAx + gravAy*gravAy + gravAz*gravAz)

			safeStepByTarget := distToTargetNow / math.Max(100.0, v*8.0)
			safeStepBySurface := math.Max(1.0, minSurfaceAlt) / math.Max(100.0, v*4.0)
			safeStepByGravity := 25.0 / math.Max(1e-5, gravMag)

			maxDt := 30.0
			if minSurfaceAlt > 1e8 && distToTargetNow > 1e8 {
				maxDt = 7200.0
			} else if minSurfaceAlt > 5e6 && distToTargetNow > 5e6 {
				maxDt = 300.0
			}
			dt = math.Max(0.05, math.Min(maxDt, math.Min(safeStepByTarget, math.Min(safeStepBySurface, safeStepByGravity))))
		}

		currentDragCoef := 0.0
		if nearestAirRes > 0 && nearestScaleH > 1.0 && minSurfaceAlt >= 0 && minSurfaceAlt < nearestScaleH*16.0 {
			currentDragCoef = nearestAirRes * math.Exp(-minSurfaceAlt/nearestScaleH)
		}

		var thrustForceX, thrustForceY, thrustForceZ float64
		actualTurnAngle := 0.0
		maxSafeThrust := (gravityLimit * 0.90) * core.SurfaceGravityEarth * currentMass

		if firstFuel > 0 {
			effectiveBurn := firstBurnRate
			if effectiveBurn*engineEfficiency > maxSafeThrust {
				effectiveBurn = math.Max(firstBurnRate*0.05, maxSafeThrust/engineEfficiency)
			}
			fuelConsumed := effectiveBurn * dt
			thrust := effectiveBurn * engineEfficiency
			if fuelConsumed > firstFuel {
				thrust = (firstFuel / dt) * engineEfficiency
				firstFuel = 0
			} else {
				firstFuel -= fuelConsumed
			}
			thrustForceX = thrust * directX
			thrustForceY = thrust * directY
			thrustForceZ = thrust * directZ
		} else if secondFuel > 0 {
			effectiveBurn := secondBurnRate
			if effectiveBurn*engineEfficiency > maxSafeThrust {
				effectiveBurn = math.Max(secondBurnRate*0.05, maxSafeThrust/engineEfficiency)
			}
			fuelConsumed := effectiveBurn * dt
			thrust := effectiveBurn * engineEfficiency
			if fuelConsumed > secondFuel {
				thrust = (secondFuel / dt) * engineEfficiency
				secondFuel = 0
			} else {
				secondFuel -= fuelConsumed
			}

			toTargetX := targetX - x
			toTargetY := targetY - y
			toTargetZ := targetZ - z
			distToTarget := math.Sqrt(toTargetX*toTargetX + toTargetY*toTargetY + toTargetZ*toTargetZ)

			if distToTarget > 0.001 {
				invD := 1.0 / distToTarget
				desX := toTargetX * invD
				desY := toTargetY * invD
				desZ := toTargetZ * invD

				dot := math.Max(-1.0, math.Min(1.0, directX*desX+directY*desY+directZ*desZ))
				if dot < -0.9999 {
					if math.Abs(directX) < 0.9 {
						desX, desY, desZ = 0.0, directZ, -directY
					} else {
						desX, desY, desZ = -directZ, 0.0, directX
					}
					dNorm := math.Sqrt(desX*desX + desY*desY + desZ*desZ)
					if dNorm > 0 {
						desX /= dNorm
						desY /= dNorm
						desZ /= dNorm
					}
					dot = 0.0
				}

				angle := math.Acos(dot)
				thrustControl := (thrust / currentMass) * 0.08
				aeroControl := (currentDragCoef * v) / currentMass * 0.5
				availableTurnRate := math.Max(0.2, thrustControl+aeroControl)

				if v > 1.0 {
					axialG := math.Abs(thrust-currentDragCoef*vSq) / currentMass / core.SurfaceGravityEarth
					availableLateralG := (gravityLimit * 0.85) - axialG
					if availableLateralG <= 0.0 {
						availableTurnRate = 0.0
					} else {
						safeTurnRate := (availableLateralG * core.SurfaceGravityEarth) / v
						if availableTurnRate > safeTurnRate {
							availableTurnRate = safeTurnRate
						}
					}
				}

				maxStepAngle := availableTurnRate * dt
				if angle > 0.0001 && maxStepAngle > 0.0 {
					if angle <= maxStepAngle {
						actualTurnAngle = angle
						directX, directY, directZ = desX, desY, desZ
					} else {
						actualTurnAngle = maxStepAngle
						sinAngle := math.Sin(angle)
						w1 := math.Sin(angle-maxStepAngle) / sinAngle
						w2 := math.Sin(maxStepAngle) / sinAngle

						directX = w1*directX + w2*desX
						directY = w1*directY + w2*desY
						directZ = w1*directZ + w2*desZ

						norm := math.Sqrt(directX*directX + directY*directY + directZ*directZ)
						if norm > 0 {
							directX /= norm
							directY /= norm
							directZ /= norm
						}
					}
				}
			}

			thrustForceX = thrust * directX
			thrustForceY = thrust * directY
			thrustForceZ = thrust * directZ
		}

		var fdragX, fdragY, fdragZ float64
		if v > 0.001 && currentDragCoef > 0 {
			fdragTotal := currentDragCoef * vSq
			invV := 1.0 / v
			fdragX = fdragTotal * vx * invV
			fdragY = fdragTotal * vy * invV
			fdragZ = fdragTotal * vz * invV
		}

		netNonGravX := thrustForceX - fdragX
		netNonGravY := thrustForceY - fdragY
		netNonGravZ := thrustForceZ - fdragZ

		axialAccel := math.Sqrt(netNonGravX*netNonGravX+netNonGravY*netNonGravY+netNonGravZ*netNonGravZ) / currentMass
		lateralAccel := v * (actualTurnAngle / dt)
		totalGLoad := math.Sqrt(axialAccel*axialAccel+lateralAccel*lateralAccel) / core.SurfaceGravityEarth

		if totalGLoad > maxGLoad {
			maxGLoad = totalGLoad
		}
		if totalGLoad > gravityLimit {
			structuralFailure = true
			pts = append(pts, trajPoint{x, y, z})
			break
		}

		ax := (netNonGravX / currentMass) + gravAx
		ay := (netNonGravY / currentMass) + gravAy
		az := (netNonGravZ / currentMass) + gravAz

		if !rocketLifted && hasOriginBody {
			rx0 := originX - x
			ry0 := originY - y
			rz0 := originZ - z
			dist0 := math.Sqrt(rx0*rx0 + ry0*ry0 + rz0*rz0)
			outwardAccel := -(ax*rx0 + ay*ry0 + az*rz0) / math.Max(1.0, dist0)
			if outwardAccel > 0 {
				rocketLifted = true
			} else {
				ax, ay, az = 0, 0, 0
				vx, vy, vz = 0, 0, 0
			}
		}

		prevX, prevY, prevZ := x, y, z
		vx += ax * dt
		vy += ay * dt
		vz += az * dt

		x += vx * dt
		y += vy * dt
		z += vz * dt
		elapsedTime += dt

		stepMove := math.Sqrt((x-prevX)*(x-prevX) + (y-prevY)*(y-prevY) + (z-prevZ)*(z-prevZ))
		surfaceHit := false
		for i := range bodies {
			b := &bodies[i]
			if !rocketLifted && b.isOrigin {
				continue
			}

			// Быстрая отсечка далёких планет без вызова segmentHitsSphere
			dxB := x - b.x
			dyB := y - b.y
			dzB := z - b.z
			bound := b.r + stepMove + 100.0
			if dxB*dxB+dyB*dyB+dzB*dzB > bound*bound {
				continue
			}

			hit, tHit := segmentHitsSphere(prevX, prevY, prevZ, x, y, z, b.x, b.y, b.z, b.r, b.rSq)
			if hit {
				hx := prevX + (x-prevX)*tHit
				hy := prevY + (y-prevY)*tHit
				hz := prevZ + (z-prevZ)*tHit

				nx := hx - b.x
				ny := hy - b.y
				nz := hz - b.z
				nLen := math.Max(1.0, math.Sqrt(nx*nx+ny*ny+nz*nz))
				scale := b.r / nLen
				x = b.x + nx*scale
				y = b.y + ny*scale
				z = b.z + nz*scale

				if b.isTarget {
					hitTargetBody = true
					minDistToTarget = targetBodyRadius
					minDistToTargetSq = targetBodyRadius * targetBodyRadius
				} else {
					crashed = true
				}
				surfaceHit = true
				break
			}
		}

		if !hitTargetBody {
			stepMinDistSq := segmentMinDistSqToPoint(prevX, prevY, prevZ, x, y, z, targetX, targetY, targetZ)
			if stepMinDistSq < minDistToTargetSq {
				minDistToTargetSq = stepMinDistSq
				minDistToTarget = math.Sqrt(stepMinDistSq)
			}
		}

		if surfaceHit {
			pts = append(pts, trajPoint{x, y, z})
			break
		}

		if elapsedTime-lastRecordTime >= recordInterval {
			pts = append(pts, trajPoint{x, y, z})
			lastRecordTime = elapsedTime
			if len(pts) >= 2400 {
				thinned := make([]trajPoint, 0, len(pts)/2+1)
				for i := 0; i < len(pts); i += 2 {
					thinned = append(thinned, pts[i])
				}
				pts = thinned
				recordInterval *= 2.0
			}
		}
	}

	pts = append(pts, trajPoint{x, y, z})

	effectiveMiss := math.Max(0.0, minDistToTarget-targetBodyRadius)
	if hitTargetBody {
		effectiveMiss = 0.0
	}

	efficiencyScore := effectiveMiss
	if structuralFailure {
		overloadRatio := maxGLoad / gravityLimit
		efficiencyScore += core.FailedLaunchPenalty * overloadRatio
	} else if !isSpaceOrigin && maxOriginAltitude < 5.0 {
		efficiencyScore += core.FailedLaunchPenalty
	} else if crashed && effectiveMiss > 10.0 {
		efficiencyScore += core.FailedLaunchPenalty
	} else if effectiveMiss > 0 {
		proximity := math.Exp(-effectiveMiss / 500.0)
		remainingFuel := firstFuel + secondFuel
		fuelBonus := math.Min(effectiveMiss*0.1, remainingFuel*0.5*proximity)
		efficiencyScore -= fuelBonus
	}

	channelResultSimulation <- ResultSimulation{
		x:             x,
		y:             y,
		z:             z,
		score:         efficiencyScore,
		trajectoryCSV: formatTrajectoryCSV(pts, 80),
		resultIndex:   index,
	}
}

func formatTrajectoryCSV(pts []trajPoint, maxPts int) string {
	n := len(pts)
	if n == 0 {
		return "0.0,0.0,0.0"
	}

	// Прореживаем до maxPts, обязательно оставляя первую и последнюю точки
	var sampled []trajPoint
	if n <= maxPts {
		sampled = pts
	} else {
		sampled = make([]trajPoint, 0, maxPts)
		step := float64(n-1) / float64(maxPts-1)
		for i := 0; i < maxPts-1; i++ {
			sampled = append(sampled, pts[int(float64(i)*step)])
		}
		sampled = append(sampled, pts[n-1])
	}

	buf := make([]byte, 0, len(sampled)*24)
	for i, p := range sampled {
		if i > 0 {
			buf = append(buf, ';')
		}
		buf = strconv.AppendFloat(buf, p.x, 'f', 1, 64)
		buf = append(buf, ',')
		buf = strconv.AppendFloat(buf, p.y, 'f', 1, 64)
		buf = append(buf, ',')
		buf = strconv.AppendFloat(buf, p.z, 'f', 1, 64)
	}
	return string(buf)
}

func readPlanetCharacteristics(bufferedReader *bufio.Reader) (string, float64, float64, error) {
	listCharacterisics, err := core.ReadPacketSliced(bufferedReader)
	if err != nil {
		return "", 0.0, 0.0, err
	}

	var planetCode string
	if len(listCharacterisics) > 0 {
		planetCode = listCharacterisics[0]
	} else {
		return "", 0.0, 0.0, fmt.Errorf("index out of slice: 0")
	}

	gravity, err := core.ParseFloat(listCharacterisics, 1)
	if err != nil {
		return "", 0.0, 0.0, err
	}

	height, err := core.ParseFloat(listCharacterisics, 2)
	if err != nil {
		return "", 0.0, 0.0, err
	}

	return planetCode, gravity, height, nil
}

func readCalculationParameters(listCharacterisics []string) (int, int, int, int, int, error) {
	targetX, err := core.ParseInt(listCharacterisics, 0)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	targetY, err := core.ParseInt(listCharacterisics, 1)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	targetZ, err := core.ParseInt(listCharacterisics, 2)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	populationSize, err := core.ParseInt(listCharacterisics, 3)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	length, err := core.ParseInt(listCharacterisics, 4)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	return targetX, targetY, targetZ, populationSize, length, nil
}

func calculationTrajectory(planetCode string, systemPlanets []core.Planet, targetCoordinateX, targetCoordinateY, targetCoordinateZ, populationSize int, rocketPopulation []core.Rocket) ([]core.Rocket, error) {
	if len(rocketPopulation) < populationSize {
		populationSize = len(rocketPopulation)
	}
	if populationSize == 0 {
		fmt.Println("⚠️  \x1b[33m[PHYSICS WARNING]\x1b[0m Empty population received for simulation. Skipping.")
		return nil, fmt.Errorf("population size is equal zero: %v", populationSize)
	}
	if populationSize < 0 {
		fmt.Println("⚠️  \x1b[33m[PHYSICS WARNING]\x1b[0m Negative population received for simulation. Skipping.")
		return nil, fmt.Errorf("population size is less than zero: %v", populationSize)
	}

	fmt.Printf("🚀 %s[PHYSICS]%s Starting simulation for %s%d%s rockets targeting (%d, %d, %d)...\n",
		cyan, reset, purple, populationSize, reset, targetCoordinateX, targetCoordinateY, targetCoordinateZ)

	targetX := float64(targetCoordinateX)
	targetY := float64(targetCoordinateY)
	targetZ := float64(targetCoordinateZ)

	targetPlanetCode := ""
	targetBodyRadius := 0.0
	hasOriginBody := false
	var originX, originY, originZ float64

	bodies := make([]fastBody, len(systemPlanets))
	for i, body := range systemPlanets {
		rSq := body.Radius * body.Radius
		isOrg := body.Planet == planetCode
		if isOrg {
			hasOriginBody = true
			originX, originY, originZ = body.CoordinateX, body.CoordinateY, body.CoordinateZ
		}
		isTgt := false
		if !isOrg {
			dx := targetX - body.CoordinateX
			dy := targetY - body.CoordinateY
			dz := targetZ - body.CoordinateZ
			if dx*dx+dy*dy+dz*dz < 5000.0*5000.0 && targetPlanetCode == "" {
				targetPlanetCode = body.Planet
				targetBodyRadius = body.Radius
				isTgt = true
			}
		}
		bodies[i] = fastBody{
			code:     body.Planet,
			x:        body.CoordinateX,
			y:        body.CoordinateY,
			z:        body.CoordinateZ,
			r:        body.Radius,
			rSq:      rSq,
			gm:       body.Gravity * rSq,
			airRes:   body.AirResistance,
			scaleH:   body.Height,
			isOrigin: isOrg,
			isTarget: isTgt,
		}
	}

	var originExtGravAx, originExtGravAy, originExtGravAz float64
	if planetCode != "Sp" && hasOriginBody {
		for i := range bodies {
			b := &bodies[i]
			if b.isOrigin || b.gm <= 0 {
				continue
			}
			rx := b.x - originX
			ry := b.y - originY
			rz := b.z - originZ
			distSq := rx*rx + ry*ry + rz*rz
			if distSq < 1.0 {
				distSq = 1.0
			}
			dist := math.Sqrt(distSq)
			invDist := 1.0 / dist
			gMag := b.gm / distSq
			originExtGravAx += gMag * rx * invDist
			originExtGravAy += gMag * ry * invDist
			originExtGravAz += gMag * rz * invDist
		}
	}

	var wg sync.WaitGroup
	wg.Add(populationSize)
	channelResultSimulation := make(chan ResultSimulation, populationSize)

	for indexSimulation := 0; indexSimulation < populationSize; indexSimulation++ {
		currentRocket := rocketPopulation[indexSimulation]
		go calculateOneRocketTrajectory(channelResultSimulation, &wg, indexSimulation, targetX, targetY, targetZ, currentRocket.PitchDegree, currentRocket.YawDegree, currentRocket.FirstFuel, currentRocket.SecondFuel, currentRocket.FirstBurnRate, currentRocket.SecondBurnRate, currentRocket.BodyMass, currentRocket.EngineEfficiency, currentRocket.GravityLimit, planetCode, bodies, originExtGravAx, originExtGravAy, originExtGravAz, hasOriginBody, originX, originY, originZ, targetBodyRadius)
	}
	wg.Wait()
	close(channelResultSimulation)

	for result := range channelResultSimulation {
		rocketPopulation[result.resultIndex].Fitness = result.score
		rocketPopulation[result.resultIndex].X = result.x
		rocketPopulation[result.resultIndex].Y = result.y
		rocketPopulation[result.resultIndex].Z = result.z
		rocketPopulation[result.resultIndex].TrajectoryCSV = result.trajectoryCSV
	}

	sort.Slice(rocketPopulation[:populationSize], func(i, j int) bool {
		return rocketPopulation[i].Fitness < rocketPopulation[j].Fitness
	})

	var medianFitness float64
	if populationSize%2 == 0 {
		firstMedian := rocketPopulation[int(float64(populationSize/2)+0.5)].Fitness
		secondMedian := rocketPopulation[int(float64(populationSize/2)-0.5)].Fitness
		medianFitness = (firstMedian + secondMedian) / 2
	} else {
		medianFitness = rocketPopulation[populationSize/2].Fitness
	}
	bestFitness := rocketPopulation[0].Fitness
	bestMaxY := rocketPopulation[0].Y

	fmt.Println("─────────────── Generation Summary ───────────────")
	fmt.Printf("🧬 %s[EVOLUTION]%s Median Miss: %s%.2f meters%s\n", cyan, reset, yellow, medianFitness, reset)
	fmt.Printf("🏆 %s[TOP ROCKET]%s Best Score: %s%.2f%s | Max Altitude: %s%.1f m%s\n", green, reset, green, bestFitness, reset, purple, bestMaxY, reset)
	fmt.Println("──────────────────────────────────────────────────")

	for b := 10; b < populationSize; b++ {
		rocketPopulation[b].TrajectoryCSV = ""
	}

	return rocketPopulation[:populationSize], nil
}

func main() {
	address := net.JoinHostPort(hostConnection, portConnection)

	fmt.Printf("🌐 %s[NETWORK]%s Attempting to connect to remote host at %s...\n", cyan, reset, address)

	connection, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		fmt.Printf("❌ %s%s[CONNECTION ERROR]%s Could not establish connection to remote host at %v: %v\n",
			red, bold, reset, address, err)
		return
	}
	defer connection.Close()
	fmt.Printf("✅ %s[CONNECTED]%s Successfully established TCP tunnel with server.\n", green, reset)

	err = core.SendPacket(connection, []byte("I|AM|PHYSICS"))
	if err != nil {
		fmt.Printf("❌ %s[HANDSHAKE FAILED]%s Protocol verification message rejected by server: %v\n", red, reset, err)
		return
	}

	reader := bufio.NewReader(connection)
	tools, err := core.CreateTools(connection, reader)
	if err != nil {
		fmt.Printf("❌ %s[TOOLS ERROR]%s Failed to initialize connection tools: %v\n", red, reset, err)
		return
	}

	err = core.GlobalFlush(tools)
	if err != nil {
		fmt.Printf("❌ %s[IO ERROR]%s Failed to flush handshake data buffer to network: %v\n", red, reset, err)
		return
	}

	fmt.Printf("🤝 %s[HANDSHAKE]%s Sent identity 'I|AM|PHYSICS' to remote server.\n", blue, reset)

	var gravity float64
	var height float64
	planetCode := "Ea"
	systemPlanets := core.LocalPlanetCoordinates(planetCode)

	for {
		obtainedCommand, err := core.ReadPacket(tools.Reader)
		if err != nil {
			fmt.Printf("❌ %s[NETWORK DISCONNECT]%s Connection lost or closed by remote host: %v\n", red, reset, err)
			return
		}

		switch obtainedCommand {
		case "COMMAND1":
			listCharacterisics, err := core.ReadPacketSliced(tools.Reader)
			if err != nil {
				fmt.Printf("❌ %s[DATA ERROR]%s Failed to read simulation configuration parameters: %v\n", red, reset, err)
				return
			}

			targetX, targetY, targetZ, populationSize, length, err := readCalculationParameters(listCharacterisics)
			if err != nil {
				fmt.Printf("❌ %s[PARSING ERROR]%s Invalid format in simulation parameters: %v\n", red, reset, err)
				return
			}

			fmt.Printf("📥 %s[COMMAND1]%s Received command. Target: (%d, %d, %d) | Population Size: %d\n",
				blue, reset, targetX, targetY, targetZ, populationSize)

			rocketPopulation, err := core.ParseNRocket(length, tools.Reader, "S")
			if err != nil {
				fmt.Printf("❌ %s[PARSE ERROR]%s Failed to parse population DNA: %v\n", red, reset, err)
				return
			}

			calculatedRockets, err := calculationTrajectory(planetCode, systemPlanets, targetX, targetY, targetZ, populationSize, rocketPopulation)
			if err != nil {
				return
			}

			err = core.SendMessage(tools, "%v\n", len(calculatedRockets))
			if err != nil {
				fmt.Printf("❌ %s[TRANSMISSION ERROR]%s Failed to send generational median score to server: %v\n", red, reset, err)
				return
			}

			err = core.NRocketProtocol(tools, calculatedRockets, "S")
			if err != nil {
				fmt.Printf("❌ %s[TRANSMISSION ERROR]%s Failed to stream optimized rocket DNA payload back to server: %v\n", red, reset, err)
			}

			err = core.GlobalFlush(tools)
			if err != nil {
				fmt.Printf("❌ %s[IO ERROR]%s Failed to flush rockets DNA payload to network: %v\n", red, reset, err)
				return
			}

			fmt.Printf("📤 %s[TRANSMISSION]%s Successfully sent back %d rocket DNA sets.\n", green, reset, len(calculatedRockets))
		case "COMMAND2":
			planetCode, gravity, height, err = readPlanetCharacteristics(tools.Reader)
			if err != nil {
				fmt.Printf("❌ %s[PLANET DATA ERROR]%s Failed to read or parse new environment metrics: %v\n", red, reset, err)
				return
			}
			systemPlanets = core.LocalPlanetCoordinates(planetCode)

			fmt.Printf("🌍 %s[ENV UPDATE]%s Applied new planetary physics (Origin: %s, G: %.2f, Atmosphere Height: %.0f)\n", green, reset, planetCode, gravity, height)
		case "FINISHWORKING":
			fmt.Printf("🛑 %s[SHUTDOWN]%s Received termination command from server. Exiting...\n", yellow, reset)
			return
		default:
			fmt.Printf("⚠️  %s[PROTOCOL WARNING]%s Received unknown command sequence from server: %s\n", yellow, reset, obtainedCommand)
			continue
		}
	}
}
