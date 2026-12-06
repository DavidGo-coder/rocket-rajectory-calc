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
)

type ResultSimulation struct {
	x             float64
	y             float64
	z             float64
	trajectoryCSV string
	score         float64
	resultIndex   int
}

func readPlanetCharacteristics(bufferedReader *bufio.Reader) (float64, float64, float64, float64, error) {
	listCharacterisics, err := core.ReadInputSliced(bufferedReader)
	if err != nil {
		return 0.0, 0.0, 0.0, 0.0, err
	}

	radius, err := core.ParseFloat(listCharacterisics, 0)
	if err != nil {
		return 0.0, 0.0, 0.0, 0.0, err
	}
	airResistance, err := core.ParseFloat(listCharacterisics, 1)
	if err != nil {
		return 0.0, 0.0, 0.0, 0.0, err
	}

	gravity, err := core.ParseFloat(listCharacterisics, 2)
	if err != nil {
		return 0.0, 0.0, 0.0, 0.0, err
	}

	height, err := core.ParseFloat(listCharacterisics, 3)
	if err != nil {
		return 0.0, 0.0, 0.0, 0.0, err
	}

	return radius, airResistance, gravity, height, nil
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

func appendPoints(trajectoryBuffer []byte, pointX, pointY, pointZ float64) []byte {
	if len(trajectoryBuffer) > 0 {
		trajectoryBuffer = append(trajectoryBuffer, ';')
	}

	trajectoryBuffer = strconv.AppendFloat(trajectoryBuffer, pointX, 'f', 2, 64)
	trajectoryBuffer = append(trajectoryBuffer, ',')

	trajectoryBuffer = strconv.AppendFloat(trajectoryBuffer, pointY, 'f', 2, 64)
	trajectoryBuffer = append(trajectoryBuffer, ',')

	trajectoryBuffer = strconv.AppendFloat(trajectoryBuffer, pointZ, 'f', 2, 64)

	return trajectoryBuffer
}

func calculateOneRocketTrajectory(channelResultSimulation chan ResultSimulation, wg *sync.WaitGroup, index int, targetX, targetY, targetZ, pitchDegree, yawDegree, firstFuel, secondFuel, firstBurnRate, secondBurnRate, bodyMass, engineEfficiency, gravityLimit, radius, airResistance, gravity, height float64) {
	defer wg.Done()

	timeFirstStage := 0.0
	if firstBurnRate > 0 {
		timeFirstStage = firstFuel / firstBurnRate
	}

	timeSecondStage := 0.0
	if secondBurnRate > 0 {
		timeSecondStage = secondFuel / secondBurnRate
	}

	totalBurnTime := timeFirstStage + timeSecondStage

	addFlightTime := math.Max(60.0, totalBurnTime*0.5)

	dynamicTimeSimulation := totalBurnTime + addFlightTime

	if dynamicTimeSimulation < 100.0 {
		dynamicTimeSimulation = 100.0
	} else if dynamicTimeSimulation > 3600.0 {
		dynamicTimeSimulation = 3600.0
	}

	recordStep := max(50, int(dynamicTimeSimulation/core.OneMomentSimulation)/500)

	if gravityLimit <= 0.0 {
		gravityLimit = core.StructuralGThreshold
	}

	pitchRadians := pitchDegree * math.Pi / 180.0
	yawRadians := yawDegree * math.Pi / 180.0

	vx, vy, vz := 0.0, 0.0, 0.0
	x, y, z := 0.0, 0.0, 0.0
	maxY := 0.0

	var trajectoryBuffer []byte
	minDistToTarget := math.Sqrt(targetX*targetX + targetY*targetY + targetZ*targetZ)

	totalFuel := firstFuel + secondFuel
	massFirstStage := 0.0
	if totalFuel > 0 {
		massFirstStage = (bodyMass * 0.6) * (firstFuel / totalFuel)
	}

	structuralFailure := false
	maxGLoad := 0.0
	firstStageDropped := false
	rocketLifted := false
	if gravity <= 0.0 || radius <= 0.0 || radius >= 1e15 {
		rocketLifted = true
	}

	firstDynamicThrust := firstBurnRate * engineEfficiency
	secondDynamicThrust := secondBurnRate * engineEfficiency

	directX := math.Cos(pitchRadians) * math.Cos(yawRadians)
	directY := math.Sin(pitchRadians)
	directZ := math.Cos(pitchRadians) * math.Sin(yawRadians)

	for stepTimeSimulation := 0; stepTimeSimulation < int(dynamicTimeSimulation/core.OneMomentSimulation); stepTimeSimulation++ {
		if firstFuel <= 0 && !firstStageDropped {
			bodyMass -= massFirstStage
			firstStageDropped = true
		}

		currentMass := bodyMass + firstFuel + secondFuel
		if currentMass < 0.1 {
			currentMass = 0.1
		}

		v := math.Sqrt(vx*vx + vy*vy + vz*vz)
		currentDragCoef := 0.0
		if airResistance > 0 && height > 1.0 {
			currentDragCoef = airResistance * math.Exp(-y/height)
		}

		var thrustForceX, thrustForceY, thrustForceZ float64
		var currentThrustTotal float64
		actualTurnAngle := 0.0

		if firstFuel > 0 {
			fuelConsumed := firstBurnRate * core.OneMomentSimulation

			if fuelConsumed > firstFuel {
				firstDynamicThrust = (firstFuel / core.OneMomentSimulation) * engineEfficiency
				firstFuel = 0
			} else {
				firstFuel -= fuelConsumed
			}

			currentThrustTotal = firstDynamicThrust
			thrustForceX = currentThrustTotal * directX
			thrustForceY = currentThrustTotal * directY
			thrustForceZ = currentThrustTotal * directZ

		} else if secondFuel > 0 {
			fuelConsumed := secondBurnRate * core.OneMomentSimulation

			if fuelConsumed > secondFuel {
				secondDynamicThrust = (secondFuel / core.OneMomentSimulation) * engineEfficiency
				secondFuel = 0
			} else {
				secondFuel -= fuelConsumed
			}

			toTargetX := targetX - x
			toTargetY := targetY - y
			toTargetZ := targetZ - z
			distToTarget := math.Sqrt(toTargetX*toTargetX + toTargetY*toTargetY + toTargetZ*toTargetZ)

			if distToTarget > 0.001 {
				desX := toTargetX / distToTarget
				desY := toTargetY / distToTarget
				desZ := toTargetZ / distToTarget

				dot := directX*desX + directY*desY + directZ*desZ
				if dot > 1.0 {
					dot = 1.0
				} else if dot < -1.0 {
					dot = -1.0
				}

				if dot < -0.9999 {
					if math.Abs(directX) < 0.9 {
						desX, desY, desZ = 0.0, directZ, -directY
					} else {
						desX, desY, desZ = -directZ, 0.0, directX
					}
					dot = 0.0
				}

				angle := math.Acos(dot)

				thrustControl := (secondDynamicThrust / currentMass) * 0.08
				aeroControl := (currentDragCoef * v) / currentMass * 0.5
				availableTurnRate := thrustControl + aeroControl
				if availableTurnRate < 0.2 {
					availableTurnRate = 0.2
				}

				if v > 1.0 {
					axialG := ((secondDynamicThrust + currentDragCoef*v*v) / currentMass) / core.SurfaceGravityEarth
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

				maxStepAngle := availableTurnRate * core.OneMomentSimulation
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

			currentThrustTotal = secondDynamicThrust
			thrustForceX = currentThrustTotal * directX
			thrustForceY = currentThrustTotal * directY
			thrustForceZ = currentThrustTotal * directZ
		}

		var fdragX, fdragY, fdragZ float64
		fdragTotal := 0.0
		if v > 0.001 {
			fdragTotal = currentDragCoef * v * v
			fdragX = fdragTotal * (vx / v)
			fdragY = fdragTotal * (vy / v)
			fdragZ = fdragTotal * (vz / v)
		}

		netNonGravX := thrustForceX - fdragX
		netNonGravY := thrustForceY - fdragY
		netNonGravZ := thrustForceZ - fdragZ

		axialAccel := math.Sqrt(netNonGravX*netNonGravX+netNonGravY*netNonGravY+netNonGravZ*netNonGravZ) / currentMass
		omega := actualTurnAngle / core.OneMomentSimulation
		lateralAccel := v * omega
		totalGLoad := math.Sqrt(axialAccel*axialAccel+lateralAccel*lateralAccel) / core.SurfaceGravityEarth

		if totalGLoad > maxGLoad {
			maxGLoad = totalGLoad
		}

		if totalGLoad > gravityLimit {
			structuralFailure = true
			trajectoryBuffer = appendPoints(trajectoryBuffer, x, y, z)
			break
		}

		currentGravitation := 0.0
		if radius > 0 && radius < 1e15 {
			t := radius / (radius + y)
			currentGravitation = gravity * (t * t)
		}

		ax := (thrustForceX - fdragX) / currentMass
		ay := ((thrustForceY - fdragY) / currentMass) - currentGravitation
		az := (thrustForceZ - fdragZ) / currentMass

		if !rocketLifted {
			if ay > 0 || (currentGravitation == 0 && (ax != 0 || az != 0)) {
				rocketLifted = true
			} else {
				ax, ay, az = 0, 0, 0
				vx, vy, vz = 0, 0, 0
			}
		}

		x += vx * core.OneMomentSimulation
		y += vy * core.OneMomentSimulation
		z += vz * core.OneMomentSimulation

		vx += ax * core.OneMomentSimulation
		vy += ay * core.OneMomentSimulation
		vz += az * core.OneMomentSimulation

		if rocketLifted && radius > 0 && radius < 1e15 && y <= 0 && vy < 0 {
			y = 0
			vx, vy, vz = 0, 0, 0
			trajectoryBuffer = appendPoints(trajectoryBuffer, x, y, z)
			break
		}

		if y > maxY {
			maxY = y
		}

		dx := targetX - x
		dy := targetY - y
		dz := targetZ - z
		currentDist := math.Sqrt(dx*dx + dy*dy + dz*dz)

		if currentDist < minDistToTarget {
			minDistToTarget = currentDist
		}

		if stepTimeSimulation%recordStep == 0 {
			trajectoryBuffer = appendPoints(trajectoryBuffer, x, y, z)
		}
	}

	efficiencyScore := minDistToTarget
	if structuralFailure {
		overloadRatio := maxGLoad / gravityLimit
		efficiencyScore += core.FailedLaunchPenalty * overloadRatio
	} else if maxY < 5.0 && radius < 1e15 && radius > 0 {
		efficiencyScore += core.FailedLaunchPenalty
	} else {
		proximity := math.Exp(-minDistToTarget / 500.0)
		remainingFuel := firstFuel + secondFuel
		efficiencyScore -= remainingFuel * 2.0 * proximity
	}

	channelResultSimulation <- ResultSimulation{
		x:             x,
		y:             maxY,
		z:             z,
		score:         efficiencyScore,
		trajectoryCSV: string(trajectoryBuffer),
		resultIndex:   index,
	}
}

func CalculationTrajectory(radius, airResistance, gravity, height float64, targetCoordinateX, targetCoordinateY, targetCoordinateZ, populationSize int, rocketPopulation []core.Rocket) (float64, []core.Rocket) {
	if len(rocketPopulation) < populationSize {
		populationSize = len(rocketPopulation)
	}
	if populationSize == 0 {
		fmt.Println("⚠️  \x1b[33m[PHYSICS WARNING]\x1b[0m Empty population received for simulation. Skipping.")
		return 0.0, nil
	}
	if populationSize < 0 {
		fmt.Println("⚠️  \x1b[33m[PHYSICS WARNING]\x1b[0m Negative population received for simulation. Skipping.")
		return 0.0, nil
	}

	fmt.Printf("🚀 %s[PHYSICS]%s Starting simulation for %s%d%s rockets targeting (%d, %d)...\n",
		cyan, reset, purple, populationSize, reset, targetCoordinateX, targetCoordinateY)

	var wg sync.WaitGroup
	wg.Add(populationSize)

	channelResultSimulation := make(chan ResultSimulation, populationSize)

	targetX := float64(targetCoordinateX)
	targetY := float64(targetCoordinateY)
	targetZ := float64(targetCoordinateZ)

	var currentRocket core.Rocket
	for indexSimulation := 0; indexSimulation < populationSize; indexSimulation++ {
		currentRocket = rocketPopulation[indexSimulation]
		go calculateOneRocketTrajectory(channelResultSimulation, &wg, indexSimulation, targetX, targetY, targetZ, currentRocket.PitchDegree, currentRocket.YawDegree, currentRocket.FirstFuel, currentRocket.SecondFuel, currentRocket.FirstBurnRate, currentRocket.SecondBurnRate, currentRocket.BodyMass, currentRocket.EngineEfficiency, currentRocket.GravityLimit, radius, airResistance, gravity, height)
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
	fmt.Printf("🧬 %s[EVOLUTION]%s Median Miss: %s%.2f meters%s\n",
		cyan, reset, yellow, medianFitness, reset)
	fmt.Printf("🏆 %s[TOP ROCKET]%s Best Score: %s%.2f%s | Max Altitude: %s%.1f m%s\n",
		green, reset, green, bestFitness, reset, purple, bestMaxY, reset)
	fmt.Println("──────────────────────────────────────────────────")

	var bestRockets []core.Rocket
	for b := 0; b < 10 && b < populationSize; b++ {
		bestRockets = append(bestRockets, rocketPopulation[b])
	}

	return medianFitness, bestRockets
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

	_, err = fmt.Fprintln(connection, "I|AM|PHYSICS")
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

	radius := 0.0
	airResistance := 0.0
	gravity := 0.0
	height := 0.0
	for {
		obtainedCommand, err := core.ReadInput(tools.Reader)
		if err != nil {
			fmt.Printf("❌ %s[NETWORK DISCONNECT]%s Connection lost or closed by remote host: %v\n", red, reset, err)
			return
		}

		switch obtainedCommand {
		case "COMMAND1":
			listCharacterisics, err := core.ReadInputSliced(tools.Reader)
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

			rocketPopulation, err := core.ParseNRocket(length, tools.Reader)
			if err != nil {
				fmt.Printf("❌ %s[PARSE ERROR]%s Failed to parse population DNA: %v\n", red, reset, err)
				return
			}

			median, bestRockets := CalculationTrajectory(radius, airResistance, gravity, height, targetX, targetY, targetZ, populationSize, rocketPopulation)

			_, err = fmt.Fprintf(tools.Writer, "%v|%v\n", len(bestRockets), median)
			if err != nil {
				fmt.Printf("❌ %s[TRANSMISSION ERROR]%s Failed to send generational median score to server: %v\n", red, reset, err)
				return
			}

			for i := 0; i < len(bestRockets); i++ {
				currentRocket := bestRockets[i]
				_, err := fmt.Fprintf(tools.Writer, "%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v\n", currentRocket.PitchDegree, currentRocket.YawDegree, currentRocket.FirstFuel, currentRocket.SecondFuel, currentRocket.FirstBurnRate, currentRocket.SecondBurnRate, currentRocket.BodyMass, currentRocket.EngineEfficiency, currentRocket.GravityLimit, currentRocket.X, currentRocket.Y, currentRocket.Z, currentRocket.Fitness, currentRocket.TrajectoryCSV)
				if err != nil {
					fmt.Printf("❌ %s[TRANSMISSION ERROR]%s Failed to stream optimized rocket DNA payload back to server: %v\n", red, reset, err)
					return
				}
			}
			err = core.GlobalFlush(tools)
			if err != nil {
				fmt.Printf("❌ %s[IO ERROR]%s Failed to flush best rockets DNA payload to network: %v\n", red, reset, err)
				return
			}

			fmt.Printf("📤 %s[TRANSMISSION]%s Successfully sent back %d best rocket DNA sets.\n", green, reset, len(bestRockets))
		case "COMMAND2":
			radius, airResistance, gravity, height, err = readPlanetCharacteristics(tools.Reader)
			if err != nil {
				fmt.Printf("❌ %s[PLANET DATA ERROR]%s Failed to read or parse new environment metrics: %v\n", red, reset, err)
				return
			}

			fmt.Printf("🌍 %s[ENV UPDATE]%s Applied new planetary physics (G: %.2f, Atmosphere Height: %.0f)\n", green, reset, gravity, height)

		case "FINISHWORKING":
			fmt.Printf("🛑 %s[SHUTDOWN]%s Received termination command from server. Exiting...\n", yellow, reset)
			return
		default:

			fmt.Printf("⚠️  %s[PROTOCOL WARNING]%s Received unknown command sequence from server: %s\n", yellow, reset, obtainedCommand)
			continue
		}
	}
}
