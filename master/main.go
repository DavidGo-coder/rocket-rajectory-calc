package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	core "github.com/DavidGo-coder/rocket-trajecory-calc"
)

const (
	portConnection string = "8800"

	reset      = "\x1b[0m"
	red        = "\x1b[31m"
	colorGreen = "\x1b[32m"
	yellow     = "\x1b[33m"
	blue       = "\x1b[34m"
	purple     = "\x1b[35m"
	cyan       = "\x1b[36m"
	bold       = "\x1b[1m"
)

func parseLength(bufferedReader *bufio.Reader) (int, error) {
	parameters, err := core.ReadPacketSliced(bufferedReader)
	if err != nil {
		return 0, err
	}

	length, err := core.ParseInt(parameters, 0)
	if err != nil {
		return 0, err
	}

	return length, nil
}

func finishWorkOneConn(tools core.ConnectionTools) error {
	err := core.SendMessage(tools, "FINISHWORKING")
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

func finishWorking(workers1, workers2, workers3, workers4 *[]core.ConnectionTools) error {
	var errs []error
	var err error
	for _, tools := range *workers1 {
		err = finishWorkOneConn(tools)
		if err != nil {
			errs = append(errs, err)
		}
	}

	for _, tools := range *workers2 {
		err = finishWorkOneConn(tools)
		if err != nil {
			errs = append(errs, err)
		}
	}

	for _, tools := range *workers3 {
		err = finishWorkOneConn(tools)
		if err != nil {
			errs = append(errs, err)
		}
	}

	for _, tools := range *workers4 {
		err = finishWorkOneConn(tools)
		if err != nil {
			errs = append(errs, err)
		}
	}

	fmt.Println("\n🛌 ────────────── SERVER IS GOING TO SLEEP ──────────────")
	fmt.Printf("😴 %s[DISCONNECTING TUNNELS]%s All cluster nodes freed. Session cleared safely.\n", colorGreen, reset)
	fmt.Println("💤 Simulation destroyed. Going offline... See you next launch! zZz...")
	fmt.Println("───────────────────────────────────────────────────")

	return errors.Join(errs...)
}

func closePythonConn(tools1, tools2, tools3 core.ConnectionTools) error {
	var errs []error
	var err error

	if tools1.Conn != nil {
		err = finishWorkOneConn(tools1)
		if err != nil {
			errs = append(errs, err)
		}
	}

	if tools2.Conn != nil {
		err = finishWorkOneConn(tools2)
		if err != nil {
			errs = append(errs, err)
		}
	}

	if tools3.Conn != nil {
		err = core.CloseWriters(tools3)
		if err != nil {
			errs = append(errs, err)
		}
	}

	fmt.Println("\n🛌 ────────────── PYTHON SESSION ENDED ──────────────")
	fmt.Printf("😴 %s[TUNNELS CLOSED]%s UI disconnected. Go workers stay online for next launch!\n", colorGreen, reset)
	fmt.Println("─────────────────────────────────────────────────────")
	return errors.Join(errs...)
}

func removeWorker(workers []core.ConnectionTools, position int) []core.ConnectionTools {
	_ = core.CloseWriters(workers[position])

	copy(workers[position:], workers[position+1:])
	workers[len(workers)-1] = core.ConnectionTools{}
	workers = workers[:len(workers)-1]

	return workers
}

func transferPlanetCharacteristics(planet core.Planet, workers []core.ConnectionTools) ([]core.ConnectionTools, error) {
	for index := 0; index < len(workers); {
		err := core.SendMessage(workers[index], "COMMAND2")
		if err != nil {
			workers = removeWorker(workers, index)
			continue
		}

		err = core.SendMessage(workers[index], "%v|%v|%v\n", planet.Planet, planet.Gravity, planet.Height)
		if err != nil {
			workers = removeWorker(workers, index)
			continue
		}

		err = core.GlobalFlush(workers[index])
		if err != nil {
			workers = removeWorker(workers, index)
			continue
		}

		index++
	}

	if len(workers) == 0 {
		return []core.ConnectionTools{}, fmt.Errorf("all workers unavailable: %v", workers)
	}

	return workers, nil
}

func waitSlowPython(chanErr chan error, wg *sync.WaitGroup, bufferedReader *bufio.Reader) {
	defer wg.Done()
	currentTime := time.Now()
	var err error

	for {
		var message string
		message, err = core.ReadPacket(bufferedReader)
		if err != nil {
			fmt.Printf("🤬 %s[PYTHON CRASHED]%s Oh come on! The visualization client just walked out on us: %v\n", red+bold, reset, err)
			chanErr <- err
			return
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

	chanErr <- err
}

func tryReadInput(tools *core.ConnectionTools) (planet string, targetX, targetY, targetZ, populationSize, generations int, mode string, firstRocket core.Rocket, err error) {
	targetCoordinatesAndPlanet, err := core.ReadPacketSliced(tools.Reader)
	if err != nil {
		return "", 0, 0, 0, 0, 0, "", core.Rocket{}, err
	}

	targetX, err = core.ParseInt(targetCoordinatesAndPlanet, 1)
	if err != nil {
		return "", 0, 0, 0, 0, 0, "", core.Rocket{}, err
	}

	targetY, err = core.ParseInt(targetCoordinatesAndPlanet, 2)
	if err != nil {
		return "", 0, 0, 0, 0, 0, "", core.Rocket{}, err
	}

	targetZ, err = core.ParseInt(targetCoordinatesAndPlanet, 3)
	if err != nil {
		return "", 0, 0, 0, 0, 0, "", core.Rocket{}, err
	}

	rocketParameters, err := core.ReadPacketSliced(tools.Reader)
	if err != nil {
		return "", 0, 0, 0, 0, 0, "", core.Rocket{}, err
	}

	firstRocket, err = core.ParseRocket(rocketParameters, "A")
	if err != nil {
		return "", 0, 0, 0, 0, 0, "", core.Rocket{}, err
	}

	generalParameters, err := core.ReadPacketSliced(tools.Reader)
	if err != nil {
		return "", 0, 0, 0, 0, 0, "", core.Rocket{}, err
	}

	populationSize, err = core.ParseInt(generalParameters, 0)
	if err != nil {
		return "", 0, 0, 0, 0, 0, "", core.Rocket{}, err
	}

	generations, err = core.ParseInt(generalParameters, 1)
	if err != nil {
		return "", 0, 0, 0, 0, 0, "", core.Rocket{}, err
	}

	if len(generalParameters) >= 3 {
		mode = generalParameters[2]
	}

	planet = targetCoordinatesAndPlanet[0]

	return planet, targetX, targetY, targetZ, populationSize, generations, mode, firstRocket, nil
}

func readAllInput(tools core.ConnectionTools, workers *[]core.ConnectionTools) (planet string, targetX, targetY, targetZ, populationSize, generations int, mode string, firstRocket core.Rocket, err error) {
	for {
		planet, targetX, targetY, targetZ, populationSize, generations, mode, firstRocket, err = tryReadInput(&tools)
		if err == nil {
			break
		}

		if len(*workers) == 0 {
			return "", 0, 0, 0, 0, 0, "", core.Rocket{}, fmt.Errorf("all parsers crushed")
		}

		core.CloseWriters(tools)
		tools = (*workers)[0]
		*workers = (*workers)[1:]
	}

	return planet, targetX, targetY, targetZ, populationSize, generations, mode, firstRocket, nil
}

func checkLaunchCharacteristics(popSize, generation, targetX, targetY, targetZ int, rocket core.Rocket) (core.Rocket, error) {
	if popSize <= 0 || generation <= 0 {
		return core.Rocket{}, fmt.Errorf("population size and generation must be an integer and not zero")
	}

	if targetX == 0 && targetY == 0 && targetZ == 0 {
		return core.Rocket{}, fmt.Errorf("at least one target coordinate must be non-zero")
	}

	if rocket.BodyMass <= 0 || rocket.EngineEfficiency <= 0 || rocket.YawDegree > 360 || rocket.YawDegree < 0 || rocket.PitchDegree < 0 || rocket.PitchDegree > 360 || rocket.FirstFuel <= 0 || rocket.FirstBurnRate <= 0 || rocket.SecondFuel <= 0 || rocket.SecondBurnRate <= 0 {
		return core.Rocket{}, fmt.Errorf("incorrect rocket recieved")
	}

	if rocket.GravityLimit <= 0 {
		core.ApplyRandomMaterial(&rocket)
	}
	return rocket, nil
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

func validatePlanet(code string) (core.Planet, error) {
	for _, currentPlanet := range core.AvailablePlanets {
		if currentPlanet.Planet == code {
			return currentPlanet, nil
		}
	}

	if code == "Sun" {
		return core.AvailablePlanets[3], fmt.Errorf("cannot launch from the Sun, planet shifted to Earth")
	}

	return core.AvailablePlanets[3], fmt.Errorf("error of reading: %v, plannet shifted to Earth", code)
}

func startCalculation(workers []core.ConnectionTools, targetX, targetY, targetZ, populationSize int, rocketPopulation []core.Rocket) (float64, []core.Rocket, []core.ConnectionTools, error) {
	if len(workers) == 0 {
		return 0.0, nil, nil, fmt.Errorf("all simulation workers are died")
	}

	var rockets []core.Rocket

	type workerResult struct {
		index         int
		rocketsWorker []core.Rocket
		errorCalc     error
		worker        core.ConnectionTools
		chunk         []core.Rocket
	}

	var activeWorkers []core.ConnectionTools
	failedRockets := rocketPopulation

	for len(failedRockets) > 0 {
		if len(workers) == 0 {
			return 0.0, nil, nil, fmt.Errorf("all simulation workers died")
		}

		minWorkers := min(len(workers), len(failedRockets))

		activeWorkers = append([]core.ConnectionTools{}, workers[minWorkers:]...)
		rocketsOneWorker := len(failedRockets) / minWorkers

		chanWorkerResult := make(chan workerResult, minWorkers)
		var wg sync.WaitGroup
		wg.Add(minWorkers)

		for index := 0; index < minWorkers; index++ {
			go func(index int) {
				defer wg.Done()

				startCalculating := index * rocketsOneWorker
				endCalculating := startCalculating + rocketsOneWorker
				if index == minWorkers-1 {
					endCalculating = len(failedRockets)
				}
				chunk := failedRockets[startCalculating:endCalculating]

				partCalcPopulation, err := startPartCalculation(workers[index], targetX, targetY, targetZ, len(chunk), chunk)
				chanWorkerResult <- workerResult{
					index:         index,
					rocketsWorker: partCalcPopulation,
					errorCalc:     err,
					worker:        workers[index],
					chunk:         chunk}
			}(index)
		}

		wg.Wait()
		close(chanWorkerResult)
		failedRockets = nil

		for workerResult := range chanWorkerResult {
			if workerResult.errorCalc == nil {
				activeWorkers = append(activeWorkers, workerResult.worker)
				rockets = append(rockets, workerResult.rocketsWorker...)
			} else {
				_ = core.CloseWriters(workerResult.worker)
				failedRockets = append(failedRockets, workerResult.chunk...)
			}
		}
		workers = activeWorkers
	}

	sort.Slice(rockets, func(i, j int) bool {
		return rockets[i].Fitness < rockets[j].Fitness
	})

	median := rockets[len(rockets)/2].Fitness
	eliteLimit := max(1, populationSize/10)
	bestRockets := rockets[:eliteLimit]

	return median, bestRockets, activeWorkers, nil
}

func startPartCalculation(tools core.ConnectionTools, targetX, targetY, targetZ, populationSize int, rocketPopulation []core.Rocket) ([]core.Rocket, error) {
	if tools.Conn == nil {
		return []core.Rocket{}, fmt.Errorf("cannot work with nil conn")
	}

	timeOut := time.Duration(max(15, populationSize/10))
	err := tools.Conn.SetDeadline(time.Now().Add(timeOut * time.Second))
	if err != nil {
		return []core.Rocket{}, err
	}

	err = core.SendMessage(tools, "COMMAND1")
	if err != nil {
		return []core.Rocket{}, err
	}

	err = core.SendMessage(tools, "%v|%v|%v|%v|%v\n", targetX, targetY, targetZ, populationSize, len(rocketPopulation))
	if err != nil {
		return []core.Rocket{}, err
	}

	err = core.NRocketProtocol(tools, rocketPopulation, "S")
	if err != nil {
		return []core.Rocket{}, err
	}

	length, err := parseLength(tools.Reader)
	if err != nil {
		return []core.Rocket{}, err
	}

	calculatedRocketPopulation, err := core.ParseNRocket(length, tools.Reader, "S")
	if err != nil {
		return []core.Rocket{}, err
	}

	err = tools.Conn.SetDeadline(time.Time{})
	if err != nil {
		return []core.Rocket{}, err
	}

	return calculatedRocketPopulation, nil
}

func startFirstAlgorithm(workers []core.ConnectionTools, firstRocket core.Rocket, populationSize int, distance, maximumBurnRate, gravity float64) ([]core.Rocket, []core.ConnectionTools, error) {
	if len(workers) == 0 {
		return []core.Rocket{}, []core.ConnectionTools{}, fmt.Errorf("workers is absent")
	}

	var population []core.Rocket
	var activeWorkers []core.ConnectionTools = workers
	var countFailedRockets int = populationSize

	type resultFirstAlgorithm struct {
		index          int
		worker         core.ConnectionTools
		geneticErr     error
		partPopulation []core.Rocket
		chunkWork      int
	}

	for countFailedRockets != 0 {
		minWorkers := min(len(activeWorkers), countFailedRockets)
		populationSizeOneWorker := int(countFailedRockets / minWorkers)
		nextWorkers := append([]core.ConnectionTools{}, activeWorkers[minWorkers:]...)

		chanResult := make(chan resultFirstAlgorithm, minWorkers)
		var wg sync.WaitGroup
		wg.Add(minWorkers)

		for index := 0; index < minWorkers; index++ {
			go func(index int) {
				defer wg.Done()

				var err error
				var partPopulation []core.Rocket
				var chunk int

				if index == minWorkers-1 && countFailedRockets%minWorkers != 0 {
					chunk = populationSizeOneWorker + countFailedRockets%minWorkers
					partPopulation, err = startPartFirstAlgorithm(activeWorkers[index], firstRocket, chunk, distance, maximumBurnRate, gravity)
				} else {
					chunk = populationSizeOneWorker
					partPopulation, err = startPartFirstAlgorithm(activeWorkers[index], firstRocket, chunk, distance, maximumBurnRate, gravity)
				}

				chanResult <- resultFirstAlgorithm{index: index,
					worker:         activeWorkers[index],
					partPopulation: partPopulation,
					chunkWork:      chunk, geneticErr: err,
				}
			}(index)
		}

		wg.Wait()
		close(chanResult)
		countFailedRockets = 0
		activeWorkers = nextWorkers

		for resultAlgorithm := range chanResult {
			if resultAlgorithm.geneticErr != nil {
				countFailedRockets += resultAlgorithm.chunkWork
				_ = core.CloseWriters(resultAlgorithm.worker)
				continue
			}
			population = append(population, resultAlgorithm.partPopulation...)
			activeWorkers = append(activeWorkers, resultAlgorithm.worker)
		}

		if len(activeWorkers) == 0 {
			return []core.Rocket{}, []core.ConnectionTools{}, fmt.Errorf("all genetic workers left... aborting")
		}
	}

	return population, activeWorkers, nil
}

func startPartFirstAlgorithm(tools core.ConnectionTools, firstRocket core.Rocket, populationSize int, distance, maximumBurnRate, gravity float64) ([]core.Rocket, error) {
	if tools.Conn == nil {
		return []core.Rocket{}, fmt.Errorf("cannot work with nil conn")
	}

	timeOut := time.Duration(max(15, populationSize))
	err := tools.Conn.SetDeadline(time.Now().Add(timeOut * time.Second))
	if err != nil {
		return []core.Rocket{}, err
	}

	err = core.SendMessage(tools, "COMMAND1")
	if err != nil {
		return []core.Rocket{}, err
	}

	err = core.SendMessage(tools, "%v|%v|%v|%v\n", populationSize, distance, maximumBurnRate, gravity)
	if err != nil {
		return []core.Rocket{}, err
	}

	err = core.RocketProtocol(tools, firstRocket, "S")
	if err != nil {
		return []core.Rocket{}, err
	}

	rocketPopulation, err := core.ParseNRocket(populationSize, tools.Reader, "A")
	if err != nil {
		return []core.Rocket{}, err
	}

	err = tools.Conn.SetDeadline(time.Time{})
	if err != nil {
		return []core.Rocket{}, err
	}

	return rocketPopulation, err
}

func startAlgorithm(workers []core.ConnectionTools, bestRockets []core.Rocket, populationSize, countGenerations int, median, distance, maximumBurnRate, gravity float64) ([]core.Rocket, []core.ConnectionTools, error) {
	if len(workers) == 0 || len(bestRockets) == 0 {
		return nil, workers, fmt.Errorf("empty workers (%d) or bestRockets (%d)", len(workers), len(bestRockets))
	}

	var population []core.Rocket
	countFailedRockets := populationSize

	type resultAlgorithm struct {
		resultRockets []core.Rocket
		worker        core.ConnectionTools
		chunk         int
		geneticErr    error
	}

	for countFailedRockets > 0 {
		minWorkers := min(len(workers), countFailedRockets)
		populationSizeOneWorker := countFailedRockets / minWorkers
		nextWorkers := append([]core.ConnectionTools{}, workers[minWorkers:]...)

		chanResult := make(chan resultAlgorithm, minWorkers)
		var wg sync.WaitGroup
		wg.Add(minWorkers)

		for index := 0; index < minWorkers; index++ {
			go func(index int) {
				defer wg.Done()

				chunk := populationSizeOneWorker
				if index == minWorkers-1 {
					chunk += countFailedRockets % minWorkers
				}

				var bestWorker []core.Rocket
				if minWorkers >= len(bestRockets) {
					bestWorker = []core.Rocket{bestRockets[index%len(bestRockets)]}
				} else {
					chunkSize := len(bestRockets) / minWorkers
					start := index * chunkSize
					end := start + chunkSize
					if index == minWorkers-1 {
						end = len(bestRockets)
					}
					bestWorker = bestRockets[start:end]
				}

				partPopulation, err := startPartAlgorithm(workers[index], bestWorker, chunk, countGenerations, median, distance, maximumBurnRate, gravity)
				chanResult <- resultAlgorithm{
					resultRockets: partPopulation,
					worker:        workers[index],
					chunk:         chunk,
					geneticErr:    err,
				}
			}(index)
		}

		wg.Wait()
		close(chanResult)
		countFailedRockets = 0

		for workerResult := range chanResult {
			if workerResult.geneticErr != nil {
				countFailedRockets += workerResult.chunk
				_ = core.CloseWriters(workerResult.worker)
				continue
			}
			population = append(population, workerResult.resultRockets...)
			nextWorkers = append(nextWorkers, workerResult.worker)
		}

		if len(nextWorkers) == 0 {
			return nil, nil, fmt.Errorf("all genetic workers died during generation %v", countGenerations)
		}
		workers = nextWorkers
	}

	return population, workers, nil
}

func startPartAlgorithm(tools core.ConnectionTools, bestRockets []core.Rocket, chunk, countGenerations int, median, distance, maximumBurnRate, gravity float64) ([]core.Rocket, error) {
	if tools.Conn == nil {
		return []core.Rocket{}, fmt.Errorf("cannot work with nil conn")
	}

	timeOut := time.Duration(max(15, chunk/10))
	err := tools.Conn.SetDeadline(time.Now().Add(timeOut * time.Second))
	if err != nil {
		return []core.Rocket{}, err
	}

	err = core.SendMessage(tools, "COMMAND2")
	if err != nil {
		return []core.Rocket{}, err
	}

	err = core.SendMessage(tools, "%v|%v|%v|%v|%v|%v|%v\n", countGenerations, len(bestRockets), median, chunk, maximumBurnRate, gravity, distance)
	if err != nil {
		return []core.Rocket{}, err
	}

	err = core.NRocketProtocol(tools, bestRockets, "S")
	if err != nil {
		return []core.Rocket{}, err
	}

	rocketPopulation, err := core.ParseNRocket(chunk, tools.Reader, "A")
	if err != nil {
		return []core.Rocket{}, err
	}

	err = tools.Conn.SetDeadline(time.Time{})
	if err != nil {
		return []core.Rocket{}, err
	}

	return rocketPopulation, err
}

func removePrinter(printerWorkers *[]core.ConnectionTools, brokenTools core.ConnectionTools, currentGen int) (core.ConnectionTools, error) {
	if len(*printerWorkers) <= 0 {
		return core.ConnectionTools{}, fmt.Errorf("all printers crushed")
	}

	var nextPrinter core.ConnectionTools

	for len(*printerWorkers) != 0 {
		nextPrinter = (*printerWorkers)[0]
		*printerWorkers = (*printerWorkers)[1:]

		err := core.SendMessage(nextPrinter, "SYNC|%v\n", currentGen)
		if err != nil {
			core.CloseWriters(brokenTools)
			brokenTools = nextPrinter
			continue
		}

		err = core.GlobalFlush(nextPrinter)
		if err != nil {
			core.CloseWriters(brokenTools)
			brokenTools = nextPrinter
			continue
		}

		core.CloseWriters(brokenTools)
		break
	}

	if len(*printerWorkers) == 0 && nextPrinter.Conn == nil {
		return nextPrinter, fmt.Errorf("all printers unable to print")
	}

	return nextPrinter, nil
}

func connectWorkers(geneticWorkers, simulationWorkers, printerWorkers, inputWorkers *[]core.ConnectionTools, listener net.Listener) (core.ConnectionTools, core.ConnectionTools, core.ConnectionTools, bool) {
	var inputTools core.ConnectionTools
	var visualizationTools core.ConnectionTools
	var printerTools core.ConnectionTools

	connectionModules := make(map[string]bool)
	var totalWorkers int

	isPython := false
	for (inputTools.Conn == nil && len(*inputWorkers) == 0) || (printerTools.Conn == nil && len(*printerWorkers) == 0) || (isPython && (printerTools.Conn == nil || visualizationTools.Conn == nil)) || len(*geneticWorkers) == 0 || len(*simulationWorkers) == 0 {
		connection, err := listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return inputTools, visualizationTools, printerTools, true
			}
			fmt.Printf("😭 %s[HANDSHAKE ABORTED]%s A module tried to link up but crashed down: %v\n", red, reset, err)
			continue
		}

		err = connection.SetReadDeadline(time.Now().Add(5 * time.Second))
		if err != nil {
			fmt.Printf("⏳💢 %s[TIMER BROKEN]%s Couldn't set the 5-second fuse on this socket: %v\n", red, reset, err)
			connection.Close()
			continue
		}

		obtainedData, err := core.ReadPacket(connection)
		if err != nil {
			fmt.Printf("🧐 %s[WHAT'S THAT NOISE?]%s Received totally unreadable garbage bytes: %v\n", yellow, reset, err)
			connection.Close()
			continue
		}

		connectionReader := bufio.NewReader(connection)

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
		case "I|AM|PRINTER":
			printerTools, err = core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("🖨️💢 %s[PAPER JAM ON START]%s The backup printer jammed before we even printed a single byte: %v\n", red+bold, reset, err)
				connection.Close()
				continue
			}

			connectionModules[obtainedData] = true
			isPython = true
			fmt.Printf("🖨️ %s[PRINTER READY]%s Logging node linked up. Prepare your papers, we are shifting into print mode!\n", bold, reset)
		case "I|AM|RESERVE|PRINTER":
			reservePrinterTools, err := core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("🖨️💢 %s[PAPER JAM ON START]%s The printer jammed before we even printed a single byte: %v\n", red+bold, reset, err)
				connection.Close()
				continue
			}

			*printerWorkers = append(*printerWorkers, reservePrinterTools)
			fmt.Printf("🖨️ %s[PRINTER READY]%s Logging node linked up. Prepare your papers, we are shifting into print mode!\n", bold, reset)
		case "I|AM|PARSER":
			inputTools, err = core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("📥💢 %s[PARSER TUNNEL DEAD]%s Seriously?! The input parser walked in and instantly tripped over its own wires: %v\n", red+bold, reset, err)
				connection.Close()
				continue
			}

			connectionModules[obtainedData] = true
			isPython = true
			fmt.Printf("📥 %s[HELLO, PARSER!]%s Input module has entered the lobby. Config specs received!\n", blue, reset)
		case "I|AM|RESERVE|PARSER":
			reserveInputTools, err := core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("📥💢 %s[PARSER TUNNEL DEAD]%s Seriously?! The input parser walked in and instantly tripped over its own wires: %v\n", red+bold, reset, err)
				connection.Close()
				continue
			}

			*inputWorkers = append(*inputWorkers, reserveInputTools)
			fmt.Printf("📥 %s[HELLO, PARSER!]%s Input module has entered the lobby. Config specs received!\n", blue, reset)
		case "I|AM|ALGORITHM":
			geneticTools, err := core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("🧬💢 %s[DNA LAB EXPLODED]%s Oh great, the genetic algorithm couldn't even open its own toolbox: %v\n", red+bold, reset, err)
				connection.Close()
				continue
			}

			*geneticWorkers = append(*geneticWorkers, geneticTools)
			fmt.Printf("🧬 %s[EVOLUTION IS HERE]%s Genetic algorithm hooked up. Ready to mutate some DNA!\n", purple, reset)
		case "I|AM|PHYSICS":
			simulationTools, err := core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("🚀💢 %s[GRAVITY BROKE]%s Newton is rolling in his grave! Physics tools failed to spin up: %v\n", red+bold, reset, err)
				connection.Close()
				continue
			}

			*simulationWorkers = append(*simulationWorkers, simulationTools)
			fmt.Printf("🚀 %s[PHYSICS ALIGNED]%s Trajectory processing unit online. Gravity enabled!\n", cyan, reset)
		case "I|AM|VISUALIZATION":
			visualizationTools, err = core.CreateTools(connection, connectionReader)
			if err != nil {
				fmt.Printf("🎨💢 %s[BLIND PILOT MODE]%s Python rendering engine faceplanted right at the door: %v\n", red+bold, reset, err)
				connection.Close()
				continue
			}

			connectionModules[obtainedData] = true
			isPython = true
			fmt.Printf("🎨 %s[PYTHON APU ONLINE]%s Visual rendering engine attached. Let's make it look clean!\n", colorGreen, reset)

		default:
			fmt.Printf("⚠️ %s[UNKNOWN MODULE]%s Unknown handshake signature: %q\n", yellow, reset, obtainedData)
			connection.Close()
			continue
		}

		fmt.Printf("🥳 %s[CONNECTED]%s %s joined %d\n", colorGreen, reset, obtainedData, totalWorkers+1)
		totalWorkers++
	}

	if printerTools.Conn == nil && len(*printerWorkers) > 0 {
		printerTools = (*printerWorkers)[0]
		*printerWorkers = (*printerWorkers)[1:]
	}

	if inputTools.Conn == nil && len(*inputWorkers) > 0 {
		inputTools = (*inputWorkers)[0]
		*inputWorkers = (*inputWorkers)[1:]
	}

	return inputTools, visualizationTools, printerTools, false
}

func sendCharacteristics(printerTools *core.ConnectionTools, printerWorkers *[]core.ConnectionTools, generations, targetX, targetY, targetZ int) error {
	var err error

	for {
		err = core.SendMessage(*printerTools, "CHARACTERISTICS|%v|%v|%v|%v\n", generations, targetX, targetY, targetZ)
		if err != nil {
			*printerTools, err = removePrinter(printerWorkers, *printerTools, 0)
			if err != nil {
				return err
			}

			continue
		}

		err = core.GlobalFlush(*printerTools)
		if err != nil {
			*printerTools, err = removePrinter(printerWorkers, *printerTools, 0)
			if err != nil {
				return err
			}

			continue
		}

		break
	}

	for index := 0; index < len(*printerWorkers); {
		err = core.SendMessage((*printerWorkers)[index], "CHARACTERISTICS|%v|%v|%v|%v\n", generations, targetX, targetY, targetZ)
		if err != nil {
			*printerWorkers = removeWorker(*printerWorkers, index)
			continue
		}

		err = core.GlobalFlush((*printerWorkers)[index])
		if err != nil {
			*printerWorkers = removeWorker(*printerWorkers, index)
			continue
		}

		index++
	}

	if len(*printerWorkers) == 0 && printerTools.Conn == nil {
		return fmt.Errorf("printers are over")
	}

	return nil
}

func runOneSimulation(geneticWorkers, simulationWorkers, printerWorkers, inputWorkers *[]core.ConnectionTools, listener net.Listener) bool {
	inputTools, visualizationTools, printerTools, stopSignal := connectWorkers(geneticWorkers, simulationWorkers, printerWorkers, inputWorkers, listener)
	if stopSignal {
		return true
	}

	fmt.Println("\n🤩 " + colorGreen + "════════ NET ORCHESTRA ASSEMBLED! Let's start the show! ════════" + reset)
	planetCode, targetX, targetY, targetZ, populationSize, generations, mode, firstRocket, err := readAllInput(inputTools, inputWorkers)
	if err != nil {
		fmt.Printf("😤 %s[DATA CORRUPTION]%s The parser sent completely broken metrics instead of numbers: %v\n", red, reset, err)
		return false
	}

	if mode == "Flight" {
		populationSize = 1
		generations = 1
	}

	planet, err := validatePlanet(planetCode)
	if err != nil {
		fmt.Printf("👽 %s[UNKNOWN SPACE]%s Wait, what?! '%v' is not on our star map! Did we discover a new planet? Reset to earth!\n", red+bold, reset, planetCode)
	}

	*simulationWorkers, err = transferPlanetCharacteristics(planet, *simulationWorkers)
	if err != nil {
		fmt.Printf("🤯🌍 %s[PLANET LOST IN SPACE]%s Seriously?! We couldn't even upload the planetary gravity specs to the physics engine: %v\n", red+bold, reset, err)
		return true
	}

	isVisualizationAlive := true
	if visualizationTools.Conn == nil {
		isVisualizationAlive = false
		core.CloseWriters(visualizationTools)
	}

	defer func() {
		if isVisualizationAlive {
			closePythonConn(visualizationTools, printerTools, inputTools)
		} else {
			closePythonConn(core.ConnectionTools{}, printerTools, inputTools)
		}
	}()

	activeGeneticWorkers, activeSimulationWorkers, err := activeWorkers(populationSize, *geneticWorkers, *simulationWorkers)
	if err != nil {
		fmt.Printf("🚨 %s[NO WORKERS ON DECK]%s Are you kidding me?! We can't launch a rocket with zero brains or physics: %v\n", red+bold, reset, err)
		return true
	}

	reserveGenetic := append([]core.ConnectionTools{}, (*geneticWorkers)[len(activeGeneticWorkers):]...)
	reserveSimulation := append([]core.ConnectionTools{}, (*simulationWorkers)[len(activeSimulationWorkers):]...)

	defer func() {
		*geneticWorkers = append(activeGeneticWorkers, reserveGenetic...)
		*simulationWorkers = append(activeSimulationWorkers, reserveSimulation...)
	}()

	firstRocket, err = checkLaunchCharacteristics(populationSize, generations, targetX, targetY, targetZ, firstRocket)
	if err != nil {
		fmt.Printf("🙄 %s[LAUNCH REJECTED]%s Nice try, chief, but these launch specs make zero sense: %v\n", red+bold, reset, err)
		return false
	}

	distance := math.Sqrt(float64(targetX)*float64(targetX) + float64(targetY)*float64(targetY) + float64(targetZ)*float64(targetZ))
	totalMass := firstRocket.BodyMass + firstRocket.FirstFuel + firstRocket.SecondFuel
	effectiveGravity := math.Max(planet.Gravity, 0.5)
	minBurnToLift := (totalMass * effectiveGravity) / firstRocket.EngineEfficiency

	gLimit := firstRocket.GravityLimit
	if gLimit <= 0 {
		gLimit = core.StructuralGThreshold
	}

	maxAllowedAcceleration := (gLimit * core.SurfaceGravityEarth) + planet.Gravity
	maxThrust := totalMass * maxAllowedAcceleration
	structuralBurnLimit := maxThrust / firstRocket.EngineEfficiency
	distanceScale := math.Log10(distance/1000.0 + 1.0)
	targetTWR := 1.2 + distanceScale*0.8
	desiredBurnRate := minBurnToLift * targetTWR

	minSafeBurn := minBurnToLift * 1.1
	maxSafeBurn := structuralBurnLimit * 1.25

	maximumBurnRate := math.Max(minSafeBurn, math.Min(desiredBurnRate, maxSafeBurn))

	err = sendCharacteristics(&printerTools, printerWorkers, generations, targetX, targetY, targetZ)
	if err != nil {
		fmt.Printf("😠 %s[PRINTER FAULT]%s Failed to pipe initial simulation specs to the printer unit: %v\n", red, reset, err)
		return false
	}

	if isVisualizationAlive {
		err = core.SendMessage(visualizationTools, "TARGET|%v|%v|%v\n", targetX, targetY, targetZ)
		if err != nil {
			fmt.Printf("😡 %s[NETWORK DISASTER]%s Couldn't stream target locked coordinates to Python engine: %v\n", red, reset, err)
			core.CloseWriters(visualizationTools)
			isVisualizationAlive = false
		}

		err = core.GlobalFlush(visualizationTools)
		if err != nil {
			fmt.Printf("🤦 %s[PYTHON DAYDREAMING]%s Target coordinates are sitting in the buffer because Python refuses to flush: %v\n", yellow, reset, err)
			core.CloseWriters(visualizationTools)
			isVisualizationAlive = false
		}
	}

	switch mode {
	case "Flight":
		var fitness float64
		var firstRocketSimulated []core.Rocket
		fitness, firstRocketSimulated, activeSimulationWorkers, err = startCalculation(activeSimulationWorkers, targetX, targetY, targetZ, populationSize, []core.Rocket{firstRocket})
		if err != nil {
			//write emotional comment
			return false
		}

		err = core.SendMessage(printerTools, "MEDIAN|%v\n", fitness)
		if err != nil {
			fmt.Printf("🤷 %s[METRIC LOSS]%s Eh... the median values just slipped out of my hands on the way to the printer: %v\n", yellow, reset, err)
			printerTools, err = removePrinter(printerWorkers, printerTools, 0)
			if err != nil {
				return false
			}
		}

		if firstRocketSimulated[0].TrajectoryCSV == "" {
			firstRocketSimulated[0].TrajectoryCSV = "0.00;0.00;0.00"
		}

		if isVisualizationAlive {
			err = core.SendMessage(visualizationTools, "ROCKET_ID|1|%v\n", firstRocketSimulated[0].TrajectoryCSV)
			if err != nil {
				fmt.Printf("🤬 %s[TRANSMISSION CRASH]%s Severe payload drop while routing flight charts: %v\n", red+bold, reset, err)
				isVisualizationAlive = false
			}

			err = core.SendMessage(visualizationTools, "END_OF_GENERATION")
			if err != nil {
				fmt.Printf("😱 %s[FINALE RUINED]%s Are you kidding me?! We hit the target, and Python bailed right before the grand finale: %v\n", red+bold, reset, err)
				core.CloseWriters(visualizationTools)
				isVisualizationAlive = false
			}

			err = core.GlobalFlush(visualizationTools)
			if err != nil {
				fmt.Printf("😩 %s[BUFFER BETRAYAL]%s So close! The victory signal got stuck in Python's buffer on the winning shot: %v\n", yellow, reset, err)
				core.CloseWriters(visualizationTools)
				isVisualizationAlive = false
			}
		}

		err = core.RocketProtocol(printerTools, firstRocketSimulated[0], "T|CHAMPION")
		if err != nil {
			fmt.Printf("😭 %s[HEARTBREAK]%s You won't believe it! We literally hit the target, but the printer died on the final applause: %v\n", red+bold, reset, err)
			printerTools, err = removePrinter(printerWorkers, printerTools, 0)
			if err != nil {
				return false
			}
		}

		if isVisualizationAlive {
			var wgPython sync.WaitGroup
			wgPython.Add(1)
			chanErr := make(chan error, 1)

			go waitSlowPython(chanErr, &wgPython, visualizationTools.Reader)

			wgPython.Wait()
			close(chanErr)

			err := <-chanErr
			if err != nil {
				isVisualizationAlive = false
				core.CloseWriters(visualizationTools)
			}
		}

		return false
	case "Algorithm":
		rocketPopulation, activeGeneticWorkers, err := startFirstAlgorithm(activeGeneticWorkers, firstRocket, populationSize, distance, maximumBurnRate, planet.Gravity)
		if err != nil {
			fmt.Printf("😰 %s[ALGORITHM FAILURE]%s Core engine broke on initial DNA sequence generation: %v\n", red, reset, err)
			return true
		}

		adaptiveThreshold := 0.0

		for countGenerations := 0; countGenerations < generations; countGenerations++ {
			fmt.Printf("\n⏳ %s[PROCESSING]%s Running natural selection loops: Gen %s%d/%d%s...\n", cyan, reset, purple, countGenerations+1, generations, reset)

			var medianNextFitness float64
			var bestRockets []core.Rocket

			medianNextFitness, bestRockets, activeSimulationWorkers, err = startCalculation(activeSimulationWorkers, targetX, targetY, targetZ, populationSize, rocketPopulation)
			if err != nil {
				fmt.Printf("😱 %s[MID-FLIGHT DISASTER]%s Mayday! Mayday! The physics engine blew up on Gen %d: %v\n", red+bold, reset, countGenerations+1, err)
				return true
			}

			if countGenerations == 0 {
				initialMedian := medianNextFitness
				adaptiveThreshold = math.Min(1000000.0, math.Max(80.0, initialMedian*0.001))
				//adaptiveThreshold = math.Max(80.0, 0.005*math.Pow(distance, 0.65))
			}

			err = core.SendMessage(printerTools, "MEDIAN|%v\n", medianNextFitness)
			if err != nil {
				fmt.Printf("🤷 %s[METRIC LOSS]%s Eh... the median values just slipped out of my hands on the way to the printer: %v\n", yellow, reset, err)
				printerTools, err = removePrinter(printerWorkers, printerTools, countGenerations)
				if err != nil {
					return false
				}
			}

			err = core.GlobalFlush(printerTools)
			if err != nil {
				fmt.Printf("🙄 %s[PRINTER SLACKING]%s Whatever, the median score got clogged in the printer pipe: %v\n", yellow, reset, err)
				printerTools, err = removePrinter(printerWorkers, printerTools, countGenerations)
				if err != nil {
					return false
				}
			}

			var bestRocket core.Rocket
			targetAltitude := math.Sqrt(float64(targetX)*float64(targetX)+math.Pow(float64(targetY)+planet.Radius, 2)+float64(targetZ)*float64(targetZ)) - planet.Radius

			for id, rocket := range bestRockets {
				if id == 0 || rocket.Fitness < bestRocket.Fitness {
					bestRocket = rocket
				}
				if rocket.TrajectoryCSV == "" {
					rocket.TrajectoryCSV = "0.00,0.00,0.00"
				}

				if isVisualizationAlive {
					err = core.SendMessage(visualizationTools, "ROCKET_ID|%v|%v\n", id+1, rocket.TrajectoryCSV)
					if err != nil {
						fmt.Printf("🤬 %s[TRANSMISSION CRASH]%s Severe payload drop while routing flight charts: %v\n", red+bold, reset, err)
						core.CloseWriters(visualizationTools)
						isVisualizationAlive = false
					}
				}

				rocketAltitude := math.Sqrt(rocket.X*rocket.X+math.Pow(rocket.Y+planet.Radius, 2)+rocket.Z*rocket.Z) - planet.Radius

				if rocket.Fitness <= adaptiveThreshold && (planet.Planet == "Sp" || rocketAltitude > 5 || targetAltitude <= 5) {
					if isVisualizationAlive {
						err = core.SendMessage(visualizationTools, "END_OF_GENERATION")
						if err != nil {
							fmt.Printf("😱 %s[FINALE RUINED]%s Are you kidding me?! We hit the target, and Python bailed right before the grand finale: %v\n", red+bold, reset, err)
							core.CloseWriters(visualizationTools)
							isVisualizationAlive = false
						}

						err = core.GlobalFlush(visualizationTools)
						if err != nil {
							fmt.Printf("😩 %s[BUFFER BETRAYAL]%s So close! The victory signal got stuck in Python's buffer on the winning shot: %v\n", yellow, reset, err)
							core.CloseWriters(visualizationTools)
							isVisualizationAlive = false
						}
					}

					err = core.RocketProtocol(printerTools, rocket, "T|CHAMPION")
					if err != nil {
						fmt.Printf("😭 %s[HEARTBREAK]%s We literally won the game, and the printer choked on the champion's trophy: %v\n", red+bold, reset, err)
						printerTools, err = removePrinter(printerWorkers, printerTools, countGenerations)
						if err != nil {
							return false
						}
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
					fmt.Printf("   • Final Y Pos    :  %s%.2f meters%s (Alt: %.2f m)\n", purple, rocket.Y, reset, rocketAltitude)
					fmt.Printf("   • Final Z Pos    :  %s%.2f meters%s\n", colorGreen, rocket.Z, reset)
					fmt.Printf("   • Target Miss    :  %s%.2f meters%s (Threshold Limit: %.2f)\n", yellow, rocket.Fitness, reset, adaptiveThreshold)
					fmt.Println(colorGreen + "══════════════════════════════════════════════════════════" + reset)

					fmt.Println("\n👋 [SYSTEM] Mission completed successfully. Initializing orderly power-down sequence...")
					time.Sleep(1 * time.Second)
					return false
				}
			}

			if isVisualizationAlive {
				err = core.SendMessage(visualizationTools, "END_OF_GENERATION")
				if err != nil {
					fmt.Printf("🤬 %s[GHOSTED BY PYTHON]%s Unbelievable! Python hung up right when we tried to wrap up the generation: %v\n", red, reset, err)
					core.CloseWriters(visualizationTools)
					isVisualizationAlive = false
				}

				err = core.GlobalFlush(visualizationTools)
				if err != nil {
					fmt.Printf("😬 %s[AWKWARD SILENCE]%s The end-of-generation signal is awkwardly stuck in Python's buffer: %v\n", yellow, reset, err)
					core.CloseWriters(visualizationTools)
					isVisualizationAlive = false
				}
			}

			err = core.RocketProtocol(printerTools, bestRocket, "T|GENERATION_CHAMPION")
			if err != nil {
				fmt.Printf("🙄 %s[PRINTER SLACKING]%s The generation leader specs didn't go through. Whatever, Python will survive without it: %v\n", yellow, reset, err)
				printerTools, err = removePrinter(printerWorkers, printerTools, countGenerations)
				if err != nil {
					return false
				}
			}

			var wgPython sync.WaitGroup
			chanErr := make(chan error, 1)

			if isVisualizationAlive {
				wgPython.Add(1)
				go waitSlowPython(chanErr, &wgPython, visualizationTools.Reader)
			}

			rocketPopulation, activeGeneticWorkers, err = startAlgorithm(activeGeneticWorkers, bestRockets, populationSize, countGenerations, medianNextFitness, distance, maximumBurnRate, planet.Gravity)
			if err != nil {
				fmt.Printf("😰 %s[ALGORITHM FAILURE]%s DNA crossover error occurred on Gen %d: %v\n", red, reset, countGenerations+1, err)
				wgPython.Wait()
				return true
			}

			if isVisualizationAlive {
				wgPython.Wait()
				close(chanErr)

				err = <-chanErr
				if err != nil {
					fmt.Printf("❌ %s[CRITICAL PIPELINE SYNC]%s Python framework locked up on Gen %d: %v\n", red, reset, countGenerations+1, err)
					isVisualizationAlive = false
					core.CloseWriters(visualizationTools)
				}

				fmt.Printf("✨ %s[SYNC SUCCESS]%s Python finally caught up! Generation data rendered beautifully! 🎉\n", colorGreen, reset)
			}
		}

		fmt.Printf("\n😮 %s[BOUNDARIES MET]%s Generation limits exhausted, target threshold not hit. Well, at least we tried our best!\n", yellow, reset)
		return false
	default:
		//write an emotional comment
		return false
	}
}

func main() {
	var geneticWorkers []core.ConnectionTools
	var simulationWorkers []core.ConnectionTools
	var printerWorkers []core.ConnectionTools
	var inputWorkers []core.ConnectionTools

	listener, err := net.Listen("tcp", ":"+portConnection)
	if err != nil {
		fmt.Printf("🤬 %s[LAUNCH CRASH]%s Can't bind port %v! Did someone steal it?! Error: %v\n", red+bold, reset, portConnection, err)
		return
	}

	fmt.Printf("📡 %s[I AM ALIVE!]%s TCP Server successfully bound to port %s%v%s. Awaiting guests...\n", cyan, reset, purple, portConnection, reset)

	defer listener.Close()
	defer finishWorking(&geneticWorkers, &simulationWorkers, &printerWorkers, &inputWorkers)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)

	go func() {
		<-stop
		fmt.Println("\n🛑 Shutdown signal received...")
		listener.Close()
	}()

	for {
		stopSignal := runOneSimulation(&geneticWorkers, &simulationWorkers, &printerWorkers, &inputWorkers, listener)
		if stopSignal {
			break
		}
	}
}
