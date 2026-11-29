package main

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"net"
	"sort"
	"strings"
	"time"

	core "github.com/DavidGo-coder/rocket-trajecory-calc"
)

const (
	portConnection     string = "8800"
	totalProgramPython int    = 3

	reset      = "\x1b[0m"
	red        = "\x1b[31m"
	colorGreen = "\x1b[32m"
	yellow     = "\x1b[33m"
	blue       = "\x1b[34m"
	purple     = "\x1b[35m"
	cyan       = "\x1b[36m"
	bold       = "\x1b[1m"
)

func parseAdvancedRocketCharaceristics(rocketParameters []string) (core.Rocket, error) {
	rocket, err := core.ParseRocket(rocketParameters)
	if err != nil {
		return core.Rocket{}, err
	}

	x, err := core.ParseFloat(rocketParameters, 9)
	if err != nil {
		return core.Rocket{}, err
	}

	y, err := core.ParseFloat(rocketParameters, 10)
	if err != nil {
		return core.Rocket{}, err
	}

	z, err := core.ParseFloat(rocketParameters, 11)
	if err != nil {
		return core.Rocket{}, err
	}

	fitness, err := core.ParseFloat(rocketParameters, 12)
	if err != nil {
		return core.Rocket{}, err
	}

	trajectoryCSV := rocketParameters[13]

	rocket = core.Rocket{PitchDegree: rocket.PitchDegree, YawDegree: rocket.YawDegree, FirstFuel: rocket.FirstFuel, SecondFuel: rocket.SecondFuel, FirstBurnRate: rocket.FirstBurnRate, SecondBurnRate: rocket.SecondBurnRate, BodyMass: rocket.BodyMass, EngineEfficiency: rocket.EngineEfficiency, GravityLimit: rocket.GravityLimit, X: x, Y: y, Z: z, Fitness: fitness, TrajectoryCSV: trajectoryCSV}
	return rocket, err
}

func parseMedianAndLength(bufferedReader *bufio.Reader) (int, float64, error) {
	parameters, err := core.ReadInputSliced(bufferedReader)
	if err != nil {
		return 0, 0, err
	}

	length, err := core.ParseInt(parameters, 0)
	if err != nil {
		return 0, 0, err
	}

	median, err := core.ParseFloat(parameters, 1)
	if err != nil {
		return 0, 0, err
	}

	return length, median, nil
}

func parseNAdvancedRocket(totalRocket int, connectionReader *bufio.Reader) ([]core.Rocket, error) {
	rockets := make([]core.Rocket, totalRocket)

	for countRocket := 0; countRocket < totalRocket; countRocket++ {

		rocketParameters, err := core.ReadInputSliced(connectionReader)
		if err != nil {
			return rockets, err
		}
		rocket, err := parseAdvancedRocketCharaceristics(rocketParameters)
		if err != nil {
			return rockets, err
		}
		rockets[countRocket] = rocket
	}

	return rockets, nil
}

func finishWorkOneConn(tools core.ConnectionTools) error {
	_, err := fmt.Fprintln(tools.Writer, "FINISHWORKING")
	if err != nil {
		return err
	}

	err = core.GlobalFlush(tools)
	if err != nil {
		return err
	}
	err = core.CloseWriters(tools)
	if err != nil {
		return err
	}

	return nil
}

func finishWorking(workers1, workers2 *[]core.ConnectionTools) error {
	var err error = nil
	for _, tools := range *workers1 {
		err = finishWorkOneConn(tools)
		if err != nil {
			return err
		}
	}

	for _, tools := range *workers2 {
		err = finishWorkOneConn(tools)
		if err != nil {
			return err
		}
	}

	fmt.Println("\n🛌 ────────────── SERVER IS GOING TO SLEEP ──────────────")
	fmt.Printf("😴 %s[DISCONNECTING TUNNELS]%s All cluster nodes freed. Session cleared safely.\n", colorGreen, reset)
	fmt.Println("💤 Simulation destroyed. Going offline... See you next launch! zZz...")
	fmt.Println("───────────────────────────────────────────────────")

	return nil
}

func closePythonConn(tools1, tools2, tools3 core.ConnectionTools) error {
	var err error

	if tools1.Conn != nil {
		err = finishWorkOneConn(tools1)
		if err != nil {
			return err
		}
	}

	if tools2.Conn != nil {
		err = finishWorkOneConn(tools2)
		if err != nil {
			return err
		}
	}

	if tools3.Conn != nil {
		err = core.CloseWriters(tools3)
		if err != nil {
			return err
		}
	}

	fmt.Println("\n🛌 ────────────── PYTHON SESSION ENDED ──────────────")
	fmt.Printf("😴 %s[TUNNELS CLOSED]%s UI disconnected. Go workers stay online for next launch!\n", colorGreen, reset)
	fmt.Println("─────────────────────────────────────────────────────")
	return nil
}

func transferPlanetCharacteristics(planet core.Planet, workers []core.ConnectionTools) error {
	for _, tools := range workers {
		_, err := fmt.Fprintln(tools.Writer, "COMMAND2")
		if err != nil {
			return err
		}
		err = core.GlobalFlush(tools)
		if err != nil {
			return err
		}

		_, err = fmt.Fprintf(tools.Writer, "%v|%v|%v|%v\n", planet.Radius, planet.AirResistance, planet.Gravity, planet.Height)
		if err != nil {
			return err
		}
		err = core.GlobalFlush(tools)
		if err != nil {
			return err
		}
	}

	return nil
}

func waitSlowPython(bufferedReader *bufio.Reader) error {
	currentTime := time.Now()

	for {
		message, err := bufferedReader.ReadString('\n')
		if err != nil && err != io.EOF {
			fmt.Printf("🤬 %s[PYTHON CRASHED]%s Oh come on! The visualization client just walked out on us: %v\n", red, bold, err)
			return err
		}

		if strings.TrimSpace(message) != "" || err == io.EOF {
			break
		}

	}

	timeSpent := time.Since(currentTime)

	if timeSpent < 35*time.Millisecond {
		time.Sleep(35*time.Millisecond - timeSpent)
		fmt.Printf("🥱 %s[WAITING FOR PYTHON]%s Go is too fast, Python is sweating! Taking a %v power nap...\n", yellow, reset, 35*time.Millisecond-timeSpent)
	}

	fmt.Printf("✨ %s[SYNC SUCCESS]%s Python finally caught up! Generation data rendered beautifully! 🎉\n", colorGreen, reset)
	return nil
}

func readAllInput(bufferedReader *bufio.Reader) (planet string, targetX, targetY, targetZ, populationSize, generations int, firstRocket core.Rocket, err error) {
	targetCoordinatesAndPlanet, err := core.ReadInputSliced(bufferedReader)
	if err != nil {
		return planet, targetX, targetY, targetZ, populationSize, generations, firstRocket, err
	}

	targetX, err = core.ParseInt(targetCoordinatesAndPlanet, 1)
	if err != nil {
		return planet, targetX, targetY, targetZ, populationSize, generations, firstRocket, err
	}

	targetY, err = core.ParseInt(targetCoordinatesAndPlanet, 2)
	if err != nil {
		return planet, targetX, targetY, targetZ, populationSize, generations, firstRocket, err
	}

	targetZ, err = core.ParseInt(targetCoordinatesAndPlanet, 3)
	if err != nil {
		return planet, targetX, targetY, targetZ, populationSize, generations, firstRocket, err
	}

	rocketParameters, err := core.ReadInputSliced(bufferedReader)
	if err != nil {
		return planet, targetX, targetY, targetZ, populationSize, generations, firstRocket, err
	}

	firstRocket, err = core.ParseRocket(rocketParameters)
	if err != nil {
		return planet, targetX, targetY, targetZ, populationSize, generations, firstRocket, err
	}

	generalParameters, err := core.ReadInputSliced(bufferedReader)
	if err != nil {
		return planet, targetX, targetY, targetZ, populationSize, generations, firstRocket, err
	}

	populationSize, err = core.ParseInt(generalParameters, 0)
	if err != nil {
		return planet, targetX, targetY, targetZ, populationSize, generations, firstRocket, err
	}

	generations, err = core.ParseInt(generalParameters, 1)
	if err != nil {
		return planet, targetX, targetY, targetZ, populationSize, generations, firstRocket, err
	}

	return targetCoordinatesAndPlanet[0], targetX, targetY, targetZ, populationSize, generations, firstRocket, nil
}

func activeWorkers(populationSize int, geneticWorkers, simulationWorkers []core.ConnectionTools) ([]core.ConnectionTools, []core.ConnectionTools, error) {
	if len(geneticWorkers) == 0 || len(simulationWorkers) == 0 {
		return nil, nil, fmt.Errorf("workers not connected yet")
	}
	countActiveGeneticWorkers := min(populationSize, len(geneticWorkers))
	activeGeneticWorkers := geneticWorkers[:countActiveGeneticWorkers]

	countActiveSimulationWorkers := min(populationSize, len(simulationWorkers))
	activeSimulationWorkers := simulationWorkers[:countActiveSimulationWorkers]
	return activeGeneticWorkers, activeSimulationWorkers, nil
}

func ValidatePlanet(code string) (core.Planet, error) {
	for _, currentPlanet := range core.AvaliablePlanets {
		if currentPlanet.Planet == code {
			return currentPlanet, nil
		}
	}

	return core.AvaliablePlanets[2], fmt.Errorf("error of reading: %v, plannet shifted to Earth", code)
}

func startCalculation(workers []core.ConnectionTools, targetX, targetY, targetZ, populationSize int, rocketPopulation []core.Rocket) (float64, []core.Rocket, error) {
	populationOneWorker := populationSize / len(workers)
	rocketsOneWorker := len(rocketPopulation) / len(workers)
	var bestRockets []core.Rocket
	var medians []float64

	for index, worker := range workers {
		startCalculating := index * rocketsOneWorker
		endCalculating := startCalculating + rocketsOneWorker
		if index == len(workers)-1 {
			endCalculating = len(rocketPopulation)
			populationOneWorker += populationSize % len(workers)
		}

		median, bestWorkerRockets, err := startPartCalculation(worker, targetX, targetY, targetZ, populationOneWorker, rocketPopulation[startCalculating:endCalculating])
		if err != nil {
			return 0.0, nil, err
		}

		bestRockets = append(bestRockets, bestWorkerRockets...)
		medians = append(medians, median)
	}

	sort.Slice(bestRockets, func(i, j int) bool {
		return bestRockets[i].Fitness < bestRockets[j].Fitness
	})

	counterMedian := 0
	sumMedians := 0.0

	for _, median := range medians {
		counterMedian++
		sumMedians += median
	}

	if counterMedian == 0 {
		return 0.0, nil, fmt.Errorf("divide by zero - invalid function: %v", counterMedian)
	}
	MeanMedians := sumMedians / float64(counterMedian)

	eliteLimit := max(2, populationSize/10)
	if len(bestRockets) > eliteLimit {
		bestRockets = bestRockets[:eliteLimit]
	}

	return MeanMedians, bestRockets, nil
}

func startPartCalculation(tools core.ConnectionTools, targetX, targetY, targetZ, populationSize int, rocketPopulation []core.Rocket) (float64, []core.Rocket, error) {
	_, err := fmt.Fprintln(tools.Writer, "COMMAND1")
	if err != nil {
		return 0.0, []core.Rocket{}, err
	}
	err = core.GlobalFlush(tools)
	if err != nil {
		return 0.0, []core.Rocket{}, err
	}

	_, err = fmt.Fprintf(tools.Writer, "%v|%v|%v|%v|%v\n", targetX, targetY, targetZ, populationSize, len(rocketPopulation))
	if err != nil {
		return 0.0, []core.Rocket{}, err
	}
	err = core.GlobalFlush(tools)
	if err != nil {
		return 0.0, []core.Rocket{}, err
	}

	for i := 0; i < len(rocketPopulation); i++ {
		_, err = fmt.Fprintf(tools.Writer, "%v|%v|%v|%v|%v|%v|%v|%v|%v\n", rocketPopulation[i].PitchDegree, rocketPopulation[i].YawDegree, rocketPopulation[i].FirstFuel, rocketPopulation[i].SecondFuel, rocketPopulation[i].FirstBurnRate, rocketPopulation[i].SecondBurnRate, rocketPopulation[i].BodyMass, rocketPopulation[i].EngineEfficiency, rocketPopulation[i].GravityLimit)
		if err != nil {
			return 0.0, []core.Rocket{}, err
		}
	}
	err = core.GlobalFlush(tools)
	if err != nil {
		return 0.0, []core.Rocket{}, err
	}

	length, median, err := parseMedianAndLength(tools.Reader)
	if err != nil {
		return 0.0, []core.Rocket{}, err
	}

	bestRockets, err := parseNAdvancedRocket(length, tools.Reader)
	if err != nil {
		return 0.0, []core.Rocket{}, err
	}

	return median, bestRockets, nil
}

func startFirstAlgorithm(workers []core.ConnectionTools, firstRocket core.Rocket, populationSize, generations int, distance, maximumBurnRate, gravity float64) ([]core.Rocket, error) {
	populationSizeOneWorker := int(populationSize / len(workers))
	var Population []core.Rocket
	for index, worker := range workers {
		if index == len(workers)-1 && populationSize%len(workers) != 0 {
			partPopulation, err := startPartFirstAlgorithm(worker, firstRocket, populationSizeOneWorker+populationSize%len(workers), generations, distance, maximumBurnRate, gravity)
			if err != nil {
				return []core.Rocket{}, err
			}

			Population = append(Population, partPopulation...)
			continue
		}

		partPopulation, err := startPartFirstAlgorithm(worker, firstRocket, populationSizeOneWorker, generations, distance, maximumBurnRate, gravity)
		if err != nil {
			return []core.Rocket{}, err
		}

		Population = append(Population, partPopulation...)
	}

	return Population, nil
}

func startPartFirstAlgorithm(tools core.ConnectionTools, firstRocket core.Rocket, populationSize, generations int, distance, maximumBurnRate, gravity float64) ([]core.Rocket, error) {
	_, err := fmt.Fprintln(tools.Writer, "COMMAND1")
	if err != nil {
		return []core.Rocket{}, err
	}
	err = core.GlobalFlush(tools)
	if err != nil {
		return []core.Rocket{}, err
	}

	_, err = fmt.Fprintf(tools.Writer, "%v|%v|%v|%v|%v\n", populationSize, generations, distance, maximumBurnRate, gravity)
	if err != nil {
		return []core.Rocket{}, err
	}
	err = core.GlobalFlush(tools)
	if err != nil {
		return []core.Rocket{}, err
	}

	_, err = fmt.Fprintf(tools.Writer, "%v|%v|%v|%v|%v|%v|%v|%v|%v\n", firstRocket.PitchDegree, firstRocket.YawDegree, firstRocket.FirstFuel, firstRocket.SecondFuel, firstRocket.FirstBurnRate, firstRocket.SecondBurnRate, firstRocket.BodyMass, firstRocket.EngineEfficiency, firstRocket.GravityLimit)
	if err != nil {
		return []core.Rocket{}, err
	}
	err = core.GlobalFlush(tools)
	if err != nil {
		return []core.Rocket{}, err
	}

	rocketPopulation, err := core.ParseNRocket(populationSize, tools.Reader)
	if err != nil {
		return []core.Rocket{}, err
	}

	return rocketPopulation, err
}

func startAlgorithm(workers []core.ConnectionTools, bestRockets []core.Rocket, populationSize, countGenerations int, median float64) ([]core.Rocket, error) {
	if len(workers) == 0 || len(bestRockets) == 0 {
		return nil, fmt.Errorf("empty workers (%d) or bestRockets (%d)", len(workers), len(bestRockets))
	}

	populationSizeOneWorker := populationSize / len(workers)
	remainderPop := populationSize % len(workers)

	var population []core.Rocket

	for index, worker := range workers {
		workerPopSize := populationSizeOneWorker
		if index == len(workers)-1 {
			workerPopSize += remainderPop
		}

		var bestWorker []core.Rocket
		if len(workers) >= len(bestRockets) {
			bestWorker = []core.Rocket{bestRockets[index%len(bestRockets)]}
		} else {
			chunkSize := len(bestRockets) / len(workers)
			start := index * chunkSize
			end := start + chunkSize
			if index == len(workers)-1 {
				end = len(bestRockets)
			}
			bestWorker = bestRockets[start:end]
		}

		partPopulation, err := startPartAlgorithm(worker, bestWorker, workerPopSize, countGenerations, median)
		if err != nil {
			return []core.Rocket{}, err
		}

		population = append(population, partPopulation...)
	}

	return population, nil
}

func startPartAlgorithm(tools core.ConnectionTools, bestRockets []core.Rocket, populationSize, countGenerations int, median float64) ([]core.Rocket, error) {
	_, err := fmt.Fprintln(tools.Writer, "COMMAND2")
	if err != nil {
		return []core.Rocket{}, err
	}
	err = core.GlobalFlush(tools)
	if err != nil {
		return []core.Rocket{}, err
	}

	_, err = fmt.Fprintf(tools.Writer, "%v|%v|%v\n", countGenerations, len(bestRockets), median)
	if err != nil {
		return []core.Rocket{}, err
	}
	err = core.GlobalFlush(tools)
	if err != nil {
		return []core.Rocket{}, err
	}

	for i := 0; i < len(bestRockets); i++ {
		_, err = fmt.Fprintf(tools.Writer, "%v|%v|%v|%v|%v|%v|%v|%v|%v\n", bestRockets[i].PitchDegree, bestRockets[i].YawDegree, bestRockets[i].FirstFuel, bestRockets[i].SecondFuel, bestRockets[i].FirstBurnRate, bestRockets[i].SecondBurnRate, bestRockets[i].BodyMass, bestRockets[i].EngineEfficiency, bestRockets[i].GravityLimit)
		if err != nil {
			return []core.Rocket{}, err
		}
	}
	err = core.GlobalFlush(tools)
	if err != nil {
		return []core.Rocket{}, err
	}

	rocketPopulation, err := core.ParseNRocket(populationSize, tools.Reader)
	if err != nil {
		return []core.Rocket{}, err
	}

	return rocketPopulation, err
}

func runOneSimulation(geneticWorkers, simulationWorkers *[]core.ConnectionTools, listener net.Listener) {
	var inputTools core.ConnectionTools
	var visualizationTools core.ConnectionTools
	var printerTools core.ConnectionTools

	connectionModules := make(map[string]bool)
	var totalWorkers int

	for len(connectionModules) < totalProgramPython {
		connection, err := listener.Accept()
		if err != nil {
			fmt.Printf("😭 %s[HANDSHAKE ABORTED]%s A module tried to link up but crashed down: %v\n", red, reset, err)
			continue
		}

		err = connection.SetReadDeadline(time.Now().Add(5 * time.Second))
		if err != nil {
			fmt.Printf("⏳💢 %s[TIMER BROKEN]%s Couldn't set the 5-second fuse on this socket: %v\n", red, reset, err)
			connection.Close()
			continue
		}
		connectionReader := bufio.NewReader(connection)

		obtainedData, err := connectionReader.ReadString('\n')
		if err != nil {
			fmt.Printf("🧐 %s[WHAT'S THAT NOISE?]%s Received totally unreadable garbage bytes: %v\n", yellow, reset, err)
			connection.Close()
			continue
		}

		obtainedData = strings.TrimSpace(obtainedData)
		err = connection.SetReadDeadline(time.Time{})
		if err != nil {
			fmt.Printf("⏰💢 %s[FUSE STUCK]%s Failed to disarm the read timeout. Cutting the wire: %v\n", red, reset, err)
			connection.Close()
			continue
		}

		if connectionModules[obtainedData] {
			fmt.Printf("🙄 %s[CLONE DETECTED]%s %s is already in the lobby. Kicking out the impostor!\n", yellow, reset, obtainedData)
			connection.Close()
			continue
		}

		switch obtainedData {
		case "I|AM|PARSER":
			inputTools, err = core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("📥💢 %s[PARSER TUNNEL DEAD]%s Seriously?! The input parser walked in and instantly tripped over its own wires: %v\n", red, bold, err)
				connection.Close()
				continue
			}
			connectionModules[obtainedData] = true
			fmt.Printf("📥 %s[HELLO, PARSER!]%s Input module has entered the lobby. Config specs received!\n", blue, reset)
		case "I|AM|ALGORITHM":
			geneticTools, err := core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("🧬💢 %s[DNA LAB EXPLODED]%s Oh great, the genetic algorithm couldn't even open its own toolbox: %v\n", red, bold, err)
				connection.Close()
				continue
			}
			*geneticWorkers = append(*geneticWorkers, geneticTools)
			fmt.Printf("🧬 %s[EVOLUTION IS HERE]%s Genetic algorithm hooked up. Ready to mutate some DNA!\n", purple, reset)
		case "I|AM|PHYSICS":
			simulationTools, err := core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("🚀💢 %s[GRAVITY BROKE]%s Newton is rolling in his grave! Physics tools failed to spin up: %v\n", red, bold, err)
				connection.Close()
				continue
			}
			*simulationWorkers = append(*simulationWorkers, simulationTools)
			fmt.Printf("🚀 %s[PHYSICS ALIGNED]%s Trajectory processing unit online. Gravity enabled!\n", cyan, reset)
		case "I|AM|VISUALIZATION":
			visualizationTools, err = core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("🎨💢 %s[BLIND PILOT MODE]%s Python rendering engine faceplanted right at the door: %v\n", red, bold, err)
				connection.Close()
				continue
			}
			connectionModules[obtainedData] = true
			fmt.Printf("🎨 %s[PYTHON APU ONLINE]%s Visual rendering engine attached. Let's make it look clean!\n", colorGreen, reset)
		case "I|AM|PRINTER":
			printerTools, err = core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("🖨️💢 %s[PAPER JAM ON START]%s The printer jammed before we even printed a single byte: %v\n", red, bold, err)
				connection.Close()
				continue
			}
			connectionModules[obtainedData] = true
			fmt.Printf("🖨️ %s[PRINTER READY]%s Logging node linked up. Prepare your papers, we are shifting into print mode!\n", bold, reset)
		default:
			fmt.Printf("⚠️ %s[UNKNOWN MODULE]%s Unknown handshake signature: %q\n", yellow, reset, obtainedData)
			connection.Close()
			continue
		}

		fmt.Printf("🥳 %s[CONNECTED]%s %s joined %d\n", colorGreen, reset, obtainedData, totalWorkers+1)
		totalWorkers++
	}

	defer closePythonConn(visualizationTools, printerTools, inputTools)

	fmt.Println("\n🤩 " + colorGreen + "════════ NET ORCHESTRA ASSEMBLED! Let's start the show! ════════" + reset)
	planetCode, targetX, targetY, targetZ, populationSize, generations, firstRocket, err := readAllInput(inputTools.Reader)
	if err != nil {
		fmt.Printf("😤 %s[DATA CORRUPTION]%s The parser sent completely broken metrics instead of numbers: %v\n", red, reset, err)
		return
	}

	activeGeneticWorkers, activeSimulationWorkers, err := activeWorkers(populationSize, *geneticWorkers, *simulationWorkers)
	if err != nil {
		fmt.Printf("🚨 %s[NO WORKERS ON DECK]%s Are you kidding me?! We can't launch a rocket with zero brains or physics: %v\n", red, bold, err)
		return
	}

	planet, err := ValidatePlanet(planetCode)
	if err != nil {
		fmt.Printf("👽 %s[UNKNOWN SPACE]%s Wait, what?! '%v' is not on our star map! Did we discover a new planet? Reset to earth!\n", red, bold, planetCode)
	}

	distance := math.Sqrt(float64(targetX)*float64(targetX) + float64(targetY)*float64(targetY) + float64(targetZ)*float64(targetZ))
	totalMass := firstRocket.BodyMass + firstRocket.FirstFuel + firstRocket.SecondFuel
	minBurnToLift := (totalMass * planet.Gravity) / 1500.0
	distanceBonus := math.Log(distance/100.0+1) * 8.0
	maximumBurnRate := minBurnToLift + distanceBonus

	if maximumBurnRate > 150.0 {
		maximumBurnRate = 150.0
	}

	err = transferPlanetCharacteristics(planet, activeSimulationWorkers)
	if err != nil {
		fmt.Printf("🤯🌍 %s[PLANET LOST IN SPACE]%s Seriously?! We couldn't even upload the planetary gravity specs to the physics engine: %v\n", red, bold, err)
		return
	}

	_, err = fmt.Fprintf(printerTools.Writer, "CHARACTERISTICS|%v|%v|%v|%v\n", generations, targetX, targetY, targetZ)
	if err != nil {
		fmt.Printf("😠 %s[PRINTER FAULT]%s Failed to pipe initial simulation specs to the printer unit: %v\n", red, reset, err)
	}

	err = core.GlobalFlush(printerTools)
	if err != nil {
		fmt.Printf("😒 %s[PRINTER NAPPING]%s Hello?! Wake up! Initial specs are stuck in the printer buffer: %v\n", yellow, reset, err)
	}

	_, err = fmt.Fprintf(visualizationTools.Writer, "TARGET|%v|%v|%v\n", targetX, targetY, targetZ)
	if err != nil {
		fmt.Printf("😡 %s[NETWORK DISASTER]%s Couldn't stream target locked coordinates to Python engine: %v\n", red, reset, err)
		return
	}

	err = core.GlobalFlush(visualizationTools)
	if err != nil {
		fmt.Printf("🤦 %s[PYTHON DAYDREAMING]%s Target coordinates are sitting in the buffer because Python refuses to flush: %v\n", yellow, reset, err)
		return
	}

	rocketPopulation, err := startFirstAlgorithm(activeGeneticWorkers, firstRocket, populationSize, generations, distance, maximumBurnRate, planet.Gravity)
	if err != nil {
		fmt.Printf("😰 %s[ALGORITHM FAILURE]%s Core engine broke on initial DNA sequence generation: %v\n", red, reset, err)
		return
	}

	adaptiveThreshold := 0.0

	for countGenerations := 0; countGenerations < generations; countGenerations++ {
		fmt.Printf("\n⏳ %s[PROCESSING]%s Running natural selection loops: Gen %s%d/%d%s...\n",
			cyan, reset, purple, countGenerations+1, generations, reset)

		medianNextFitness, bestRockets, err := startCalculation(activeSimulationWorkers, targetX, targetY, targetZ, populationSize, rocketPopulation)
		if err != nil {
			fmt.Printf("😱 %s[MID-FLIGHT DISASTER]%s Mayday! Mayday! The physics engine blew up on Gen %d: %v\n", red, bold, countGenerations+1, err)
			return
		}
		if countGenerations == 0 {
			initialMedian := medianNextFitness
			adaptiveThreshold = math.Max(80.0, initialMedian*0.001)
		}

		_, err = fmt.Fprintf(printerTools.Writer, "MEDIAN|%v\n", medianNextFitness)
		if err != nil {
			fmt.Printf("🤷 %s[METRIC LOSS]%s Eh... the median values just slipped out of my hands on the way to the printer: %v\n", yellow, reset, err)
			return
		}
		err = core.GlobalFlush(printerTools)
		if err != nil {
			fmt.Printf("🙄 %s[PRINTER SLACKING]%s Whatever, the median score got clogged in the printer pipe: %v\n", yellow, reset, err)
			return
		}

		var bestRocket core.Rocket
		for id, rocket := range bestRockets {
			if id == 0 || rocket.Fitness < bestRocket.Fitness {
				bestRocket = rocket
			}
			if rocket.TrajectoryCSV == "" {
				rocket.TrajectoryCSV = "0.00,0.00,0.00"
			}

			_, err = fmt.Fprintf(visualizationTools.Writer, "ROCKET_ID|%v|%v\n", id+1, rocket.TrajectoryCSV)
			if err != nil {
				fmt.Printf("🤬 %s[TRANSMISSION CRASH]%s Severe payload drop while routing flight charts: %v\n", red, bold, err)
				return
			}
			err = core.GlobalFlush(visualizationTools)
			if err != nil {
				fmt.Printf("😤 %s[CHART TRAFFIC JAM]%s Ugh, Python is choking on trajectory points again! Flush failed: %v\n", yellow, reset, err)
				return
			}

			if rocket.Fitness <= adaptiveThreshold && rocket.Y > 5 {
				_, err = fmt.Fprintf(printerTools.Writer, "CHAMPION|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v\n", rocket.PitchDegree, rocket.YawDegree, rocket.FirstFuel, rocket.SecondFuel, rocket.FirstBurnRate, rocket.SecondBurnRate, rocket.BodyMass, rocket.GravityLimit, rocket.X, rocket.Y, rocket.Z, rocket.Fitness)
				if err != nil {
					fmt.Printf("🤦 %s[VICTORY BLUNDER]%s You won't believe it! We literally hit the target, but the printer died on the final applause: %v\n", red, bold, err)
					return
				}
				err = core.GlobalFlush(printerTools)
				if err != nil {
					fmt.Printf("😭 %s[HEARTBREAK]%s We literally won the game, and the printer choked on the champion's trophy: %v\n", red, bold, err)
					return
				}

				fmt.Println("\n🎉🎉🎉 " + colorGreen + "══════════════════ OOOOH YEAH! WE HIT THE TARGET! ══════════════════" + reset + " 🎉🎉🎉")
				fmt.Printf("🏆 %s[EUREKA!]%s Perfect trajectory optimized at Generation %s#%d%s!\n", colorGreen, reset, purple, countGenerations+1, reset)
				fmt.Printf("📊 Champion Specs:\n")
				fmt.Printf("   • Launch Pitch   :  %s%.2f°%s\n", cyan, rocket.PitchDegree, reset)
				fmt.Printf("   • Launch Yaw     :  %s%.2f°%s\n", cyan, rocket.YawDegree, reset)
				fmt.Printf("   • Stage 1 Fuel   :  %s%.2f kg%s\n", cyan, rocket.FirstFuel, reset)
				fmt.Printf("   • Stage 1 Burn   :  %s%.2f kg/s%s\n", cyan, rocket.FirstBurnRate, reset)
				fmt.Printf("   • Stage 2 Fuel   :  %s%.2f kg%s\n", cyan, rocket.SecondFuel, reset)
				fmt.Printf("   • Stage 2 Burn   :  %s%.2f kg/s%s\n", cyan, rocket.SecondBurnRate, reset)
				fmt.Printf("--------------------------------------------------\n")
				fmt.Printf("📈 Flight Summary Matrix:\n")
				fmt.Printf("   • Final X Pos    :  %s%.2f meters%s\n", colorGreen, rocket.X, reset)
				fmt.Printf("   • Max Altitude Y :  %s%.2f meters%s\n", purple, rocket.Y, reset)
				fmt.Printf("   • Final Z Pos    :  %s%.2f meters%s\n", colorGreen, rocket.Z, reset)
				fmt.Printf("   • Target Miss    :  %s%.2f meters%s (Threshold Limit: %.2f)\n", yellow, rocket.Fitness, reset, adaptiveThreshold)
				fmt.Println(colorGreen + "══════════════════════════════════════════════════════════" + reset)

				fmt.Println("\n👋 [SYSTEM] Mission completed successfully. Initializing orderly power-down sequence...")
				time.Sleep(1 * time.Second)
				return
			}
		}

		_, err = fmt.Fprintln(visualizationTools.Writer, "END_OF_GENERATION")
		if err != nil {
			fmt.Printf("🤬 %s[GHOSTED BY PYTHON]%s Unbelievable! Python hung up right when we tried to wrap up the generation: %v\n", red, reset, err)
			return
		}
		err = core.GlobalFlush(visualizationTools)
		if err != nil {
			fmt.Printf("😬 %s[AWKWARD SILENCE]%s The end-of-generation signal is awkwardly stuck in Python's buffer: %v\n", yellow, reset, err)
			return
		}

		_, err = fmt.Fprintf(printerTools.Writer, "GENERATION_CHAMPION|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v\n", bestRocket.PitchDegree, bestRocket.YawDegree, bestRocket.FirstFuel, bestRocket.SecondFuel, bestRocket.FirstBurnRate, bestRocket.SecondBurnRate, bestRocket.BodyMass, bestRocket.GravityLimit, bestRocket.X, bestRocket.Y, bestRocket.Z, bestRocket.Fitness)
		if err != nil {
			fmt.Printf("🙄 %s[PRINTER SLACKING]%s The generation leader specs didn't go through. Whatever, Python will survive without it: %v\n", yellow, reset, err)
			return
		}
		err = core.GlobalFlush(printerTools)
		if err != nil {
			fmt.Printf("🤷 %s[LOST IN TRANSLATION]%s Welp, the generation leader specs never made it out of the printer buffer: %v\n", yellow, reset, err)
			return
		}

		err = waitSlowPython(visualizationTools.Reader)
		if err != nil {
			fmt.Printf("❌ %s[CRITICAL PIPELINE SYNC]%s Python framework locked up on Gen %d: %v\n", red, reset, countGenerations+1, err)
			return
		}

		rocketPopulation, err = startAlgorithm(activeGeneticWorkers, bestRockets, populationSize, countGenerations, medianNextFitness)
		if err != nil {
			fmt.Printf("😰 %s[ALGORITHM FAILURE]%s DNA crossover error occurred on Gen %d: %v\n", red, reset, countGenerations+1, err)
			return
		}
	}

	fmt.Printf("\n😮 %s[BOUNDARIES MET]%s Generation limits exhausted, target threshold not hit. Well, at least we tried our best!\n", yellow, reset)

}

func main() {
	var geneticWorkers []core.ConnectionTools
	var simulationWorkers []core.ConnectionTools

	listener, err := net.Listen("tcp", ":"+portConnection)
	if err != nil {
		fmt.Printf("🤬 %s[LAUNCH CRASH]%s Can't bind port %v! Did someone steal it?! Error: %v\n", red, bold, portConnection, err)
		return
	}

	fmt.Printf("📡 %s[I AM ALIVE!]%s TCP Server successfully bound to port %s%v%s. Awaiting guests...\n", cyan, reset, purple, portConnection, reset)
	defer listener.Close()

	defer finishWorking(&geneticWorkers, &simulationWorkers)
	for {
		runOneSimulation(&geneticWorkers, &simulationWorkers, listener)
	}
}
