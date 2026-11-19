package main

import (
	"bufio"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"time"

	core "github.com/DavidGo-coder/rocket-trajecory-calc"
)

const (
	reset  = "\x1b[0m"
	red    = "\x1b[31m"
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	blue   = "\x1b[34m"
	purple = "\x1b[35m"
	cyan   = "\x1b[36m"
	bold   = "\x1b[1m"

	portConnection string = "8800"
	hostConnection string = "127.0.0.1"
)

func parseMedians(bufferedReader *bufio.Reader, currentGeneration int) ([]float64, float64, error) {
	rawMedianHistory, err := core.ReadInputSliced(bufferedReader)
	if err != nil {
		return nil, 0.0, err
	}

	var medianHistory []float64
	var currentMedian float64

	for i := 0; i < len(rawMedianHistory); i++ {
		median, err := core.ParseFloat(rawMedianHistory, i)
		if err != nil {
			return medianHistory, currentMedian, err
		}

		medianHistory = append(medianHistory, median)
	}

	if len(medianHistory) > 0 {
		currentMedian = medianHistory[currentGeneration%len(medianHistory)]
	}

	return medianHistory, currentMedian, nil
}

func parseCharaceristics(bufferedReader *bufio.Reader) (int, int, error) {
	characteristics, err := core.ReadInputSliced(bufferedReader)
	if err != nil {
		return 0, 0, err
	}

	count, err := core.ParseInt(characteristics, 0)
	if err != nil {
		return 0, 0, err
	}

	length, err := core.ParseInt(characteristics, 1)
	if err != nil {
		return 0, 0, err
	}

	return count, length, nil
}

func parseFirstCharacterisics(bufferedReader *bufio.Reader) (int, float64, float64, float64, core.Rocket, error) {
	rawFirstCharacteristics, err := core.ReadInputSliced(bufferedReader)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	populationSize, err := core.ParseInt(rawFirstCharacteristics, 0)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	distance, err := core.ParseFloat(rawFirstCharacteristics, 2)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	maximumBurnRate, err := core.ParseFloat(rawFirstCharacteristics, 3)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	generation, err := core.ParseFloat(rawFirstCharacteristics, 4)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	rocket, err := core.ReadInputSliced(bufferedReader)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	firstRocket, err := core.ParseRocket(rocket)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}
	return populationSize, distance, maximumBurnRate, generation, firstRocket, nil
}

func firstChild(firstRocket core.Rocket, distance, gravity float64) core.Rocket {
	pitch := firstRocket.PitchDegree + (((rand.Float64() * 20.0) - 10.0) * 50.0)
	yaw := firstRocket.YawDegree + (((rand.Float64() * 40.0) - 20.0) * 100.0)
	firstFuel := firstRocket.FirstFuel + (((rand.Float64() * 20.0) - 10.0) * (firstRocket.FirstFuel * 0.1))
	secondFuel := firstRocket.SecondFuel + (((rand.Float64() * 20.0) - 10.0) * (firstRocket.SecondFuel * 0.1))
	firstBurnRate := firstRocket.FirstBurnRate + (((rand.Float64() * 20.0) - 10.0) * 5)
	secondBurnRate := firstRocket.SecondBurnRate + (((rand.Float64() * 20.0) - 10.0) * 5)
	engineEfficiency := firstRocket.EngineEfficiency + ((rand.Float64()*100.0 - 50.0) * 4000.0)

	rocket := core.Rocket{
		PitchDegree:      pitch,
		YawDegree:        yaw,
		FirstFuel:        firstFuel,
		SecondFuel:       secondFuel,
		FirstBurnRate:    firstBurnRate,
		SecondBurnRate:   secondBurnRate,
		EngineEfficiency: engineEfficiency,
		BodyMass:         firstRocket.BodyMass,
	}

	rocket = core.ValidationRocket(rocket, distance, gravity)
	return rocket
}

func firstGeneticCalculation(firstRocket core.Rocket, populationSize int, distance, gravity float64) []core.Rocket {
	population := make([]core.Rocket, 0, populationSize)

	firstRocket = core.ValidationRocket(firstRocket, distance, gravity)

	population = append(population, firstRocket)

	if populationSize > 6 {

		population = append(population, core.Rocket{PitchDegree: 45.0, YawDegree: 1.0, FirstFuel: 30.0, SecondFuel: 15.0, FirstBurnRate: 5.0, SecondBurnRate: 3.5, BodyMass: firstRocket.BodyMass, EngineEfficiency: 2000.0})
		population = append(population, core.Rocket{PitchDegree: 45.0, YawDegree: 91.0, FirstFuel: 30.0, SecondFuel: 15.0, FirstBurnRate: 5.0, SecondBurnRate: 3.5, BodyMass: firstRocket.BodyMass, EngineEfficiency: 2000.0})
		population = append(population, core.Rocket{PitchDegree: 45.0, YawDegree: 181.0, FirstFuel: 30.0, SecondFuel: 15.0, FirstBurnRate: 5.0, SecondBurnRate: 3.5, BodyMass: firstRocket.BodyMass, EngineEfficiency: 2000.0})
		population = append(population, core.Rocket{PitchDegree: 45.0, YawDegree: 271.0, FirstFuel: 30.0, SecondFuel: 15.0, FirstBurnRate: 5.0, SecondBurnRate: 3.5, BodyMass: firstRocket.BodyMass, EngineEfficiency: 2000.0})
	}

	for i := len(population); i < populationSize; i++ {
		rocket := firstChild(firstRocket, distance, gravity)
		population = append(population, rocket)
	}
	return population
}

func createChild(firstParent, secondParent core.Rocket, bodyMass, distance, medianCoefficient, coefficient, gravity float64) core.Rocket {
	childPitchRand := rand.Float64()
	childYawRand := rand.Float64()
	childFuelRand := rand.Float64()
	childBurnRateRand := rand.Float64()
	childEngineEfficiencyRand := rand.Float64()

	childPitch := (firstParent.PitchDegree*childPitchRand + secondParent.PitchDegree*(1.0-childPitchRand)) + rand.Float64()*6.0*float64(coefficient) - 3.0*float64(coefficient)
	childYaw := (firstParent.YawDegree*childYawRand + secondParent.YawDegree*(1.0-childYawRand)) + rand.Float64()*12.0*float64(coefficient) - 6.0*float64(coefficient)
	childFirstFuel := (firstParent.FirstFuel*childFuelRand+secondParent.FirstFuel*(1.0-childFuelRand))*medianCoefficient + rand.Float64()*4.0*float64(coefficient) - 2.0*float64(coefficient)
	childSecondFuel := (firstParent.SecondFuel*childFuelRand+secondParent.SecondFuel*(1.0-childFuelRand))*medianCoefficient + rand.Float64()*4.0*float64(coefficient) - 2.0*float64(coefficient)
	childFirstBurnRate := math.Max(0.5, (firstParent.FirstBurnRate*childBurnRateRand+secondParent.FirstBurnRate*(1.0-childBurnRateRand))*medianCoefficient+rand.Float64()*0.4*float64(coefficient)-0.2*float64(coefficient))
	childSecondBurnRate := math.Max(0.5, (firstParent.SecondBurnRate*childBurnRateRand+secondParent.SecondBurnRate*(1.0-childBurnRateRand))*medianCoefficient+rand.Float64()*0.4*float64(coefficient)-0.2*float64(coefficient))
	childEngineEfficiency := (firstParent.EngineEfficiency*childEngineEfficiencyRand+secondParent.EngineEfficiency*(1.0-childEngineEfficiencyRand))*medianCoefficient + rand.Float64()*10.0*float64(coefficient) - 5.0*float64(coefficient)

	child := core.Rocket{
		PitchDegree:      childPitch,
		YawDegree:        childYaw,
		FirstFuel:        childFirstFuel,
		SecondFuel:       childSecondFuel,
		FirstBurnRate:    childFirstBurnRate,
		SecondBurnRate:   childSecondBurnRate,
		EngineEfficiency: childEngineEfficiency,
		BodyMass:         bodyMass,
	}

	child = core.ValidationRocket(child, distance, gravity)

	return child
}

func createEmergencyChild(bodyMass, distance, maximumBurnRate, gravity float64) core.Rocket {
	childPitch := rand.Float64() * 179
	childYaw := rand.Float64() * 359
	childFirstFuel := rand.Float64() * (bodyMass * 10)
	childSecondFuel := rand.Float64() * (bodyMass * 10)
	childFirstBurnRate := rand.Float64() * maximumBurnRate
	childSecondBurnRate := rand.Float64() * maximumBurnRate
	childEngineEfficiency := rand.Float64()*2000 + 500

	child := core.Rocket{
		PitchDegree:      childPitch,
		YawDegree:        childYaw,
		FirstFuel:        childFirstFuel,
		SecondFuel:       childSecondFuel,
		FirstBurnRate:    childFirstBurnRate,
		SecondBurnRate:   childSecondBurnRate,
		EngineEfficiency: childEngineEfficiency,
		BodyMass:         bodyMass,
	}
	child = core.ValidationRocket(child, distance, gravity)
	return child
}

func geneticCalculation(bestRockets []core.Rocket, medianHistory []float64, currentMedianFitness, bodyMass, distance, maximumBurnRate, gravity float64, populationSize int) []core.Rocket {
	length := len(bestRockets)
	if length == 0 {
		return make([]core.Rocket, populationSize)
	}

	nextRocketPopulation := make([]core.Rocket, length, populationSize)
	copy(nextRocketPopulation, bestRockets)

	sliceTenBestShuffledRocket := make([]core.Rocket, length)
	copy(sliceTenBestShuffledRocket, bestRockets)

	rand.Shuffle(length, func(i, j int) {
		sliceTenBestShuffledRocket[i], sliceTenBestShuffledRocket[j] = sliceTenBestShuffledRocket[j], sliceTenBestShuffledRocket[i]
	})

	medianCoefficient := currentMedianFitness/500 + 1.0
	minimumMedian, maximumMedian := medianHistory[0], medianHistory[0]
	for _, m := range medianHistory {
		if minimumMedian > m {
			minimumMedian = m
		}
		if maximumMedian < m {
			maximumMedian = m
		}
	}

	coefficient := min(1.0, currentMedianFitness/distance)
	parentIndex := 0
	for len(nextRocketPopulation) < populationSize {
		firstParent := sliceTenBestShuffledRocket[parentIndex%length]
		secondParent := sliceTenBestShuffledRocket[(parentIndex+1)%length]
		parentIndex++

		if maximumMedian-minimumMedian < currentMedianFitness*0.001 && len(nextRocketPopulation)%7 == 0 {
			emergencyChild := createEmergencyChild(bodyMass, distance, maximumBurnRate, gravity)

			nextRocketPopulation = append(nextRocketPopulation, emergencyChild)
			continue
		}

		if len(nextRocketPopulation)%10 == 0 {
			boostedChild := createChild(firstParent, secondParent, bodyMass, distance, medianCoefficient, coefficient, gravity)
			nextRocketPopulation = append(nextRocketPopulation, boostedChild)

			if len(nextRocketPopulation) == populationSize {
				break
			}

			continue
		}

		if rand.IntN(100) < 5 {
			mutatedChild := createChild(firstParent, secondParent, bodyMass, distance, 1, coefficient*10.0, gravity)
			nextRocketPopulation = append(nextRocketPopulation, mutatedChild)
			if len(nextRocketPopulation) == populationSize {
				break
			}

			continue
		}
		child := createChild(firstParent, secondParent, bodyMass, distance, 1, coefficient, gravity)
		nextRocketPopulation = append(nextRocketPopulation, child)
	}

	return nextRocketPopulation
}

func main() {
	address := net.JoinHostPort(hostConnection, portConnection)

	fmt.Printf("🌐 %s[NETWORK]%s Attempting to reach server at %s...\n", cyan, reset, address)
	connection, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		fmt.Printf("❌ %s%s[CONNECTION FAILED]%s Could not connect to remote host: %v\n",
			red, bold, reset, err)
		return
	}
	defer connection.Close()
	fmt.Printf("✅ %s[CONNECTED]%s Established network connection to server.\n", green, reset)

	reader := bufio.NewReader(connection)

	_, err = fmt.Fprintln(connection, "I|AM|ALGORITHM")
	if err != nil {
		fmt.Printf("❌ %s[HANDSHAKE FAILED]%s Could not send identity packet: %v\n", red, reset, err)
		return
	}

	tools, err := core.CreateTools(connection, reader)
	if err != nil {
		fmt.Printf("❌ %s[TOOLS ERROR]%s Failed to initialize connection tools: %v\n", red, reset, err)
		return
	}

	defer func() {
		err := core.GlobalFlush(tools)
		if err != nil {
			fmt.Printf("⚠️  %s[IO WARNING]%s Failed to flush data buffer on exit: %v\n", yellow, reset, err)
		} else {
			fmt.Printf("✨ %s[CLEAN EXIT]%s All pending network data flushed successfully.\n", green, reset)
		}
	}()

	err = core.GlobalFlush(tools)
	if err != nil {
		fmt.Printf("⚠️  %s[IO WARNING]%s Failed to flush handshake buffer: %v\n", yellow, reset, err)
		return
	}

	fmt.Printf("🤝 %s[HANDSHAKE]%s Identification sent successfully: %sI|AM|ALGORITHM%s\n", blue, reset, purple, reset)

	maximumBurnRate := 0.0
	bodyMass := 0.0
	populationSize := 0
	surfaceGravity := 0.0
	distance := 0.0

	fmt.Printf("📡 %s[LISTENING]%s Waiting for commands from server...\n", cyan, reset)
	for {
		readedCommand, err := core.ReadInput(tools.Reader)
		if err != nil {
			fmt.Printf("\n❌ %s[NETWORK ERROR]%s Connection lost with the server: %v\n", red, reset, err)
			return
		}

		switch readedCommand {
		case "COMMAND1":
			fmt.Printf("\n⚡ %s[INITIALIZATION]%s Generating starting population...\n", blue, reset)

			PopSize, targetDistance, MaxBurnRate, gravity, firstRocket, err := parseFirstCharacterisics(tools.Reader)
			if err != nil {
				fmt.Printf("💥 %s[PARSING ERROR]%s Failed to parse initial characteristics: %v\n", red, reset, err)
				continue
			}

			bodyMass = firstRocket.BodyMass
			maximumBurnRate = MaxBurnRate
			populationSize = PopSize
			surfaceGravity = gravity
			distance = targetDistance

			population := firstGeneticCalculation(firstRocket, populationSize, distance, surfaceGravity)

			for i := 0; i < populationSize; i++ {
				_, err = fmt.Fprintf(tools.Writer, "%v|%v|%v|%v|%v|%v|%v|%v\n", population[i].PitchDegree, population[i].YawDegree, population[i].FirstFuel, population[i].SecondFuel, population[i].FirstBurnRate, population[i].SecondBurnRate, population[i].BodyMass, population[i].EngineEfficiency)
				if err != nil {
					fmt.Printf("❌ %s[TRANSMISSION ERROR]%s Failed sending specimen %d: %v\n", red, reset, i, err)
					return
				}
			}
			err = core.GlobalFlush(tools)
			if err != nil {
				fmt.Printf("⚠️  %s[IO WARNING]%s Failed to flush initial population buffer: %v\n", yellow, reset, err)
				return
			}

			fmt.Printf("🚀 %s[SUCCESS]%s Initial population of size %s%d%s successfully transmitted.\n",
				green, reset, purple, populationSize, reset)

		case "COMMAND2":
			countGenerations, lengthRocket, err := parseCharaceristics(tools.Reader)
			if err != nil {
				fmt.Printf("\n💥 %s[PARSING ERROR]%s Failed to parse generation characteristics: %v\n", red, reset, err)
				continue
			}

			medianHistory, currentMedian, err := parseMedians(tools.Reader, countGenerations)
			if err != nil {
				fmt.Printf("\n💥 %s[PARSING ERROR]%s Failed to parse median history: %v\n", red, reset, err)
				continue
			}
			bestRockets, err := core.ParseNRocket(lengthRocket, tools.Reader)
			if err != nil {
				fmt.Printf("\n💥 %s[PARSING ERROR]%s Failed parsing best rockets from server: %v\n", red, reset, err)
				continue
			}

			if populationSize == 0 || bodyMass == 0 {
				fmt.Printf("\n⚠️  %s[STATE ERROR]%s COMMAND2 received before data initialization. Skipping.\n", yellow, reset)
				continue
			}

			fmt.Printf("\n🔄 %s[EVOLUTION]%s Processing %sGeneration #%d%s | Best Parent Miss: %s%.2f m%s\n",
				cyan, reset, purple, countGenerations, reset, yellow, currentMedian, reset)

			population := geneticCalculation(bestRockets, medianHistory, currentMedian, bodyMass, distance, maximumBurnRate, surfaceGravity, populationSize)

			for i := 0; i < populationSize; i++ {
				_, err = fmt.Fprintf(tools.Writer, "%v|%v|%v|%v|%v|%v|%v|%v\n", population[i].PitchDegree, population[i].YawDegree, population[i].FirstFuel, population[i].SecondFuel, population[i].FirstBurnRate, population[i].SecondBurnRate, population[i].BodyMass, population[i].EngineEfficiency)
				if err != nil {
					fmt.Printf("❌ %s[TRANSMISSION ERROR]%s Failed sending generation specimen %d: %v\n", red, reset, i, err)
					return
				}
			}
			err = core.GlobalFlush(tools)
			if err != nil {
				fmt.Printf("⚠️  %s[IO WARNING]%s Failed to flush evolved population buffer: %v\n", yellow, reset, err)
				return
			}

			fmt.Printf("🧬 %s[SUCCESS]%s Generation %s%d%s evolved. New DNA payload sent back.\n",
				green, reset, purple, countGenerations, reset)

		case "FINISHWORKING":
			fmt.Printf("\n🛑 %s[SHUTDOWN]%s Received termination command from server. Exiting gracefully...\n", yellow, reset)
			return

		default:
			fmt.Printf("\n⚠️  %s[UNKNOWN COMMAND]%s Received unexpected instruction from server: %q\n", yellow, reset, readedCommand)
		}
	}
}
