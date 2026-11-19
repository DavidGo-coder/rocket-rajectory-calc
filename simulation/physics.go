package main

import (
	"bufio"
	"fmt"
	"math"
	"net"
	"sort"
	"strings"
	"sync"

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
)

func readPlanetCharacteristics(bufferedReader *bufio.Reader) (float64, float64, float64, float64, error) {
	listCharacerisics, err := core.ReadInputSliced(bufferedReader)
	if err != nil {
		return 0.0, 0.0, 0.0, 0.0, err
	}

	radius, err := core.ParseFloat(listCharacerisics, 0)
	if err != nil {
		return 0.0, 0.0, 0.0, 0.0, err
	}
	airResistance, err := core.ParseFloat(listCharacerisics, 1)
	if err != nil {
		return 0.0, 0.0, 0.0, 0.0, err
	}

	gravity, err := core.ParseFloat(listCharacerisics, 2)
	if err != nil {
		return 0.0, 0.0, 0.0, 0.0, err
	}

	height, err := core.ParseFloat(listCharacerisics, 3)
	if err != nil {
		return 0.0, 0.0, 0.0, 0.0, err
	}

	return radius, airResistance, gravity, height, nil
}

func readCalculationParameters(listCharacerisics []string) (int, int, int, int, int, error) {
	targetX, err := core.ParseInt(listCharacerisics, 0)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	targetY, err := core.ParseInt(listCharacerisics, 1)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	targetZ, err := core.ParseInt(listCharacerisics, 2)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	populationSize, err := core.ParseInt(listCharacerisics, 3)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	length, err := core.ParseInt(listCharacerisics, 4)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}

	return targetX, targetY, targetZ, populationSize, length, nil
}

func CalculationTrajectory(radius, airResistance, gravity, height float64, targetCoordinateX, targetCoordinateY, targetCoordinateZ, populationSize int, rocketPopulation []core.Rocket) ([]core.Rocket, float64) {
	if len(rocketPopulation) < populationSize {
		populationSize = len(rocketPopulation)
	}
	if populationSize == 0 {
		fmt.Println("⚠️  \x1b[33m[PHYSICS WARNING]\x1b[0m Empty population received for simulation. Skipping.")
		return nil, 0.0
	}

	const (
		colorReset  = "\x1b[0m"
		colorCyan   = "\x1b[36m"
		colorGreen  = "\x1b[32m"
		colorYellow = "\x1b[33m"
		colorPurple = "\x1b[35m"
	)

	fmt.Printf("🚀 %s[PHYSICS]%s Starting simulation for %s%d%s rockets targeting (%d, %d)...\n",
		colorCyan, colorReset, colorPurple, populationSize, colorReset, targetCoordinateX, targetCoordinateY)

	var wg sync.WaitGroup
	wg.Add(populationSize)

	type ResultSimulation struct {
		x             float64
		y             float64
		z             float64
		trajectoryCSV string
		score         float64
		resultIndex   int
	}

	channelResultSimulation := make(chan ResultSimulation, populationSize)

	for countSimulation := 0; countSimulation < populationSize; countSimulation++ {
		go func(index int, pitchDegree, yawDegree, firstFuel, secondFuel, firstBurnRate, secondBurnRate, bodyMass, engineEfficiency, radius, airResistance, gravity, height, timeSimulation float64) {
			defer wg.Done()

			pitchRadians := pitchDegree * math.Pi / 180.0
			yawRadians := yawDegree * math.Pi / 180.0

			vx, vy, vz := 0.0, 0.0, 0.0
			x, y, z := 0.0, 0.0, 0.0
			time := 0.0
			maxY := 0.0

			var trajectoryPoints []string
			stepCounter := 0

			targetX := float64(targetCoordinateX)
			targetY := float64(targetCoordinateY)
			targetZ := float64(targetCoordinateZ)

			minDistToTarget := math.Sqrt(targetX*targetX + targetY*targetY + targetZ*targetZ)

			totalFuel := firstFuel + secondFuel
			massfirstStage := 0.0
			if totalFuel > 0 {
				massfirstStage = (bodyMass * 0.6) * (firstFuel / totalFuel)
			}
			firstStageDropped := false

			for time < timeSimulation {
				if firstFuel <= 0 && !firstStageDropped {
					bodyMass -= massfirstStage
					firstStageDropped = true
				}

				currentMass := bodyMass + firstFuel + secondFuel
				if currentMass < 0.1 {
					currentMass = 0.1
				}

				var thrustForceX, thrustForceY, thrustForceZ float64
				if firstFuel > 0 {
					dynamicThrust := firstBurnRate * engineEfficiency
					fuelConsumed := firstBurnRate * core.OneMomentSimulation

					if fuelConsumed > firstFuel {
						dynamicThrust = (firstFuel / core.OneMomentSimulation) * engineEfficiency
						firstFuel = 0
					} else {
						firstFuel -= fuelConsumed
					}

					thrustForceX = dynamicThrust * math.Cos(pitchRadians) * math.Cos(yawRadians)
					thrustForceZ = dynamicThrust * math.Cos(pitchRadians) * math.Sin(yawRadians)
					thrustForceY = dynamicThrust * math.Sin(pitchRadians)

				} else if secondFuel > 0 {
					dynamicThrust := secondBurnRate * engineEfficiency
					fuelConsumed := secondBurnRate * core.OneMomentSimulation

					if fuelConsumed > secondFuel {
						dynamicThrust = (secondFuel / core.OneMomentSimulation) * engineEfficiency
						secondFuel = 0
					} else {
						secondFuel -= fuelConsumed
					}

					thrustForceX = dynamicThrust * math.Cos(pitchRadians) * math.Cos(yawRadians)
					thrustForceZ = dynamicThrust * math.Cos(pitchRadians) * math.Sin(yawRadians)
					thrustForceY = dynamicThrust * math.Sin(pitchRadians)
				}

				var fdragX, fdragY, fdragZ float64
				v := math.Sqrt(vx*vx + vy*vy + vz*vz)
				if v > 0.001 {
					currentDragCoef := 0.0
					if airResistance > 0 && height > 1.0 {
						currentDragCoef = airResistance * math.Exp(-y/height)
					}

					fdragTotal := currentDragCoef * v * v

					fdragX = fdragTotal * (vx / v)
					fdragY = fdragTotal * (vy / v)
					fdragZ = fdragTotal * (vz / v)
				}

				currentGravitation := 0.0
				if radius > 0 && radius < 1e15 {
					t := radius / (radius + y)
					currentGravitation = gravity * (t * t)
				}

				ax := (thrustForceX - fdragX) / currentMass
				ay := ((thrustForceY - fdragY) / currentMass) - currentGravitation
				az := (thrustForceZ - fdragZ) / currentMass

				x += vx * core.OneMomentSimulation
				y += vy * core.OneMomentSimulation
				z += vz * core.OneMomentSimulation

				vx += ax * core.OneMomentSimulation
				vy += ay * core.OneMomentSimulation
				vz += az * core.OneMomentSimulation

				if radius > 0 && y <= 0 && vy < 0 {
					y = 0
					if time < 0.5 || thrustForceY > currentGravitation {
						vy = 0
					} else {
						x -= vx * core.OneMomentSimulation
						z -= vz * core.OneMomentSimulation
						vx = 0
						vz = 0
						vy = 0
						trajectoryPoints = append(trajectoryPoints, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z))
						break
					}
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

				if stepCounter%50 == 0 {
					trajectoryPoints = append(trajectoryPoints, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z))
				}
				stepCounter++
				time += core.OneMomentSimulation
			}

			efficiencyScore := minDistToTarget
			if maxY < 5.0 {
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
				trajectoryCSV: strings.Join(trajectoryPoints, ";"),
				resultIndex:   index,
			}
		}(countSimulation, rocketPopulation[countSimulation].PitchDegree, rocketPopulation[countSimulation].YawDegree, rocketPopulation[countSimulation].FirstFuel, rocketPopulation[countSimulation].SecondFuel, rocketPopulation[countSimulation].FirstBurnRate, rocketPopulation[countSimulation].SecondBurnRate, rocketPopulation[countSimulation].BodyMass, rocketPopulation[countSimulation].EngineEfficiency, radius, airResistance, gravity, height, core.TimeSimulation)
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

	medianFitness := rocketPopulation[populationSize/2].Fitness
	bestFitness := rocketPopulation[0].Fitness
	bestMaxY := rocketPopulation[0].Y

	fmt.Println("─────────────── Generation Summary ───────────────")
	fmt.Printf("🧬 %s[EVOLUTION]%s Median Miss: %s%.2f meters%s\n",
		colorCyan, colorReset, colorYellow, medianFitness, colorReset)
	fmt.Printf("🏆 %s[TOP ROCKET]%s Best Score: %s%.2f%s | Max Altitude: %s%.1f m%s\n",
		colorGreen, colorReset, colorGreen, bestFitness, colorReset, colorPurple, bestMaxY, colorReset)
	fmt.Println("──────────────────────────────────────────────────")

	var bestRockets []core.Rocket
	for b := 0; b < 10 && b < populationSize; b++ {
		bestRockets = append(bestRockets, rocketPopulation[b])
	}

	return bestRockets, medianFitness
}

func main() {
	address := net.JoinHostPort(hostConnection, portConnection)

	fmt.Printf("🌐 %s[NETWORK]%s Attempting to connect to remote host at %s...\n", cyan, reset, address)
	connection, err := net.Dial("tcp", address)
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

	defer func() {
		err := core.GlobalFlush(tools)
		if err != nil {
			fmt.Printf("❌ %s[IO ERROR]%s Failed to flush final data buffer to network: %v\n", red, reset, err)
		} else {
			fmt.Printf("✨ %s[SUCCESS]%s Data synchronization completed successfully. Connection closed cleanly.\n", green, reset)
		}
	}()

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
			listCharacerisics, err := core.ReadInputSliced(tools.Reader)
			if err != nil {
				fmt.Printf("❌ %s[DATA ERROR]%s Failed to read simulation configuration parameters: %v\n", red, reset, err)
				continue
			}

			targetX, targetY, targetZ, populationSize, length, err := readCalculationParameters(listCharacerisics)
			if err != nil {
				fmt.Printf("❌ %s[PARSING ERROR]%s Invalid format in simulation parameters: %v\n", red, reset, err)
				continue
			}

			fmt.Printf("📥 %s[COMMAND1]%s Received command. Target: (%d, %d, %d) | Population Size: %d\n",
				blue, reset, targetX, targetY, targetZ, populationSize)

			rocketPopulation, err := core.ParseNRocket(length, tools.Reader)
			if err != nil {
				fmt.Printf("❌ %s[PARSE ERROR]%s Failed to parse population DNA: %v\n", red, reset, err)
				continue
			}

			bestRockets, median := CalculationTrajectory(radius, airResistance, gravity, height, targetX, targetY, targetZ, populationSize, rocketPopulation)

			_, err = fmt.Fprintf(tools.Writer, "%v|%v\n", median, len(bestRockets))
			if err != nil {
				fmt.Printf("❌ %s[TRANSMISSION ERROR]%s Failed to send generational median score to server: %v\n", red, reset, err)
			}
			err = core.GlobalFlush(tools)
			if err != nil {
				fmt.Printf("❌ %s[IO ERROR]%s Failed to flush generation summary buffer to network: %v\n", red, reset, err)
				return
			}

			for i := 0; i < len(bestRockets); i++ {
				currentRocket := bestRockets[i]
				_, err := fmt.Fprintf(tools.Writer, "%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v\n", currentRocket.PitchDegree, currentRocket.YawDegree, currentRocket.FirstFuel, currentRocket.SecondFuel, currentRocket.FirstBurnRate, currentRocket.SecondBurnRate, currentRocket.BodyMass, currentRocket.EngineEfficiency, currentRocket.X, currentRocket.Y, currentRocket.Z, currentRocket.Fitness, currentRocket.TrajectoryCSV)
				if err != nil {
					fmt.Printf("❌ %s[TRANSMISSION ERROR]%s Failed to stream optimized rocket DNA payload back to server: %v\n", red, reset, err)
					break
				}
			}
			err = core.GlobalFlush(tools)
			if err != nil {
				fmt.Printf("❌ %s[IO ERROR]%s Failed to flush best rockets DNA payload to network: %v\n", red, reset, err)
				return
			}

			fmt.Printf("📤 %s[TRANSMISSION]%s Successfully sent back median (%.2f) and %d best rocket DNA sets.\n",
				green, reset, median, len(bestRockets))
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
