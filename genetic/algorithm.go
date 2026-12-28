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

func parseCharaceristics(bufferedReader *bufio.Reader) (int, int, float64, int, float64, float64, float64, error) {
	characteristics, err := core.ReadPacketSliced(bufferedReader)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}

	count, err := core.ParseInt(characteristics, 0)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}

	length, err := core.ParseInt(characteristics, 1)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}

	median, err := core.ParseFloat(characteristics, 2)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}

	chunk, err := core.ParseInt(characteristics, 3)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}

	maximumBurnRate, err := core.ParseFloat(characteristics, 4)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}

	gravity, err := core.ParseFloat(characteristics, 5)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}

	distance, err := core.ParseFloat(characteristics, 6)
	if err != nil {
		return 0, 0, 0, 0, 0, 0, 0, err
	}

	return count, length, median, chunk, maximumBurnRate, gravity, distance, nil
}

func parseFirstCharacterisics(bufferedReader *bufio.Reader) (int, float64, float64, float64, core.Rocket, error) {
	rawFirstCharacteristics, err := core.ReadPacketSliced(bufferedReader)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	populationSize, err := core.ParseInt(rawFirstCharacteristics, 0)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	distance, err := core.ParseFloat(rawFirstCharacteristics, 1)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	maximumBurnRate, err := core.ParseFloat(rawFirstCharacteristics, 2)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	gravity, err := core.ParseFloat(rawFirstCharacteristics, 3)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	rocket, err := core.ReadPacketSliced(bufferedReader)
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}

	firstRocket, err := core.ParseRocket(rocket, "A")
	if err != nil {
		return 0, 0.0, 0.0, 0.0, core.Rocket{}, err
	}
	return populationSize, distance, maximumBurnRate, gravity, firstRocket, nil
}

func firstGeneticCalculation(firstRocket core.Rocket, populationSize int, distance, gravity float64) []core.Rocket {
	population := make([]core.Rocket, 0, populationSize)

	firstRocket = core.ValidationRocket(firstRocket, distance, gravity)

	population = append(population, firstRocket)

	if populationSize > 6 {

		population = append(population, core.ValidationRocket(core.Rocket{PitchDegree: 45.0, YawDegree: 1.0, FirstFuel: 30.0, SecondFuel: 15.0, FirstBurnRate: 5.0, SecondBurnRate: 3.5, BodyMass: firstRocket.BodyMass, EngineEfficiency: 2000.0}, distance, gravity))
		population = append(population, core.ValidationRocket(core.Rocket{PitchDegree: 45.0, YawDegree: 91.0, FirstFuel: 30.0, SecondFuel: 15.0, FirstBurnRate: 5.0, SecondBurnRate: 3.5, BodyMass: firstRocket.BodyMass, EngineEfficiency: 2000.0}, distance, gravity))
		population = append(population, core.ValidationRocket(core.Rocket{PitchDegree: 45.0, YawDegree: 181.0, FirstFuel: 30.0, SecondFuel: 15.0, FirstBurnRate: 5.0, SecondBurnRate: 3.5, BodyMass: firstRocket.BodyMass, EngineEfficiency: 2000.0}, distance, gravity))
		population = append(population, core.ValidationRocket(core.Rocket{PitchDegree: 45.0, YawDegree: 271.0, FirstFuel: 30.0, SecondFuel: 15.0, FirstBurnRate: 5.0, SecondBurnRate: 3.5, BodyMass: firstRocket.BodyMass, EngineEfficiency: 2000.0}, distance, gravity))
	}

	for i := len(population); i < populationSize; i++ {
		rocket := firstChild(firstRocket, distance, gravity)
		population = append(population, rocket)
	}
	return population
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

	core.ApplyRandomMaterial(&rocket)
	rocket = core.ValidationRocket(rocket, distance, gravity)
	return rocket
}

func geneticCalculation(bestRockets []core.Rocket, currentMedianFitness, bodyMass, distance, maximumBurnRate, gravity float64, populationSize int) []core.Rocket {
	if len(bestRockets) > populationSize {
		bestRockets = bestRockets[:populationSize]
	}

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
	coefficient := min(1.0, currentMedianFitness/distance)
	parentIndex := 0
	for len(nextRocketPopulation) < populationSize {
		firstParent := sliceTenBestShuffledRocket[parentIndex%length]
		secondParent := sliceTenBestShuffledRocket[(parentIndex+1)%length]
		parentIndex++

		if rand.IntN(100) < 8 {
			freshChild := createFreshChild(bodyMass, distance, maximumBurnRate, gravity)

			nextRocketPopulation = append(nextRocketPopulation, freshChild)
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

		if rand.IntN(100) < 15 {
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

	if rand.IntN(100) < 9 {
		childPitch += rand.Float64()*60.0 - 30.0
		childYaw += rand.Float64()*60.0 - 30.0
	}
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

	if rand.IntN(100) < 9 {
		core.ApplyRandomMaterial(&child)
	} else {
		if rand.IntN(2) == 0 {
			child.BodyMass = firstParent.BodyMass
			child.GravityLimit = firstParent.GravityLimit
		} else {
			child.BodyMass = secondParent.BodyMass
			child.GravityLimit = secondParent.GravityLimit
		}
	}

	child = core.ValidationRocket(child, distance, gravity)

	return child
}

func createFreshChild(bodyMass, distance, maximumBurnRate, gravity float64) core.Rocket {
	childPitch := rand.Float64() * 360
	childYaw := rand.Float64() * 360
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

	core.ApplyRandomMaterial(&child)
	child = core.ValidationRocket(child, distance, gravity)
	return child
}

func main() {
	address := net.JoinHostPort(hostConnection, portConnection)

	fmt.Printf("🌐 %s[NETWORK]%s Attempting to reach server at %s...\n", cyan, reset, address)
	connection, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		fmt.Printf("❌ %s%s[CONNECTION FAILED]%s Could not connect to remote host: %v\n", red, bold, reset, err)
		return
	}
	defer connection.Close()
	fmt.Printf("✅ %s[CONNECTED]%s Established network connection to server.\n", green, reset)

	reader := bufio.NewReader(connection)

	err = core.SendPacket(connection, []byte("I|AM|ALGORITHM"))
	if err != nil {
		fmt.Printf("❌ %s[HANDSHAKE FAILED]%s Could not send identity packet: %v\n", red, reset, err)
		return
	}

	tools, err := core.CreateTools(connection, reader)
	if err != nil {
		fmt.Printf("❌ %s[TOOLS ERROR]%s Failed to initialize connection tools: %v\n", red, reset, err)
		return
	}

	err = core.GlobalFlush(tools)
	if err != nil {
		fmt.Printf("⚠️  %s[IO WARNING]%s Failed to flush handshake buffer: %v\n", yellow, reset, err)
		return
	}

	fmt.Printf("🤝 %s[HANDSHAKE]%s Identification sent successfully: %sI|AM|ALGORITHM%s\n", blue, reset, purple, reset)

	maximumBurnRate := 0.0
	bodyMass := 0.0
	surfaceGravity := 0.0
	distance := 0.0

	fmt.Printf("📡 %s[LISTENING]%s Waiting for commands from server...\n", cyan, reset)
	for {
		readedCommand, err := core.ReadPacket(tools.Reader)
		if err != nil {
			fmt.Printf("\n❌ %s[NETWORK ERROR]%s Connection lost with the server: %v\n", red, reset, err)
			return
		}

		switch readedCommand {
		case "COMMAND1":
			fmt.Printf("\n⚡ %s[INITIALIZATION]%s Generating starting population...\n", blue, reset)

			chunk, targetDistance, MaxBurnRate, gravity, firstRocket, err := parseFirstCharacterisics(tools.Reader)
			if err != nil {
				fmt.Printf("💥 %s[PARSING ERROR]%s Failed to parse initial characteristics: %v\n", red, reset, err)
				return
			}

			material, err := core.SearchMaterialByLimit(firstRocket.GravityLimit)
			if err != nil {
				//write a comment
				return
			}

			bodyMass = firstRocket.BodyMass / material.MassMultiplier
			maximumBurnRate = MaxBurnRate
			surfaceGravity = gravity
			distance = targetDistance

			population := firstGeneticCalculation(firstRocket, chunk, distance, surfaceGravity)

			err = core.NRocketProtocol(tools, population, "A")
			if err != nil {
				fmt.Printf("❌ %s[TRANSMISSION ERROR]%s Failed sending first population: %v\n", red, reset, err)
			}

			err = core.GlobalFlush(tools)
			if err != nil {
				fmt.Printf("⚠️  %s[IO WARNING]%s Failed to flush initial chunk of rocket buffer: %v\n", yellow, reset, err)
				return
			}

			fmt.Printf("🚀 %s[SUCCESS]%s Initial list of rockets of size %s%d%s successfully transmitted.\n",
				green, reset, purple, chunk, reset)

		case "COMMAND2":
			generations, lengthRocket, currentMedian, chunk, maxBurnRate, gravity, distanceToTarget, err := parseCharaceristics(tools.Reader)
			if err != nil {
				fmt.Printf("\n💥 %s[PARSING ERROR]%s Failed to parse generation characteristics: %v\n", red, reset, err)
				return
			}

			maximumBurnRate = maxBurnRate
			surfaceGravity = gravity
			distance = distanceToTarget

			bestRockets, err := core.ParseNRocket(lengthRocket, tools.Reader, "A")
			if err != nil {
				fmt.Printf("\n💥 %s[PARSING ERROR]%s Failed parsing best rockets from server: %v\n", red, reset, err)
				return
			}

			material, err := core.SearchMaterialByLimit(bestRockets[0].GravityLimit)
			if err != nil {
				//write a comment
				return
			}

			bodyMass = bestRockets[0].BodyMass / material.MassMultiplier

			if chunk == 0 || bodyMass == 0 {
				fmt.Printf("\n⚠️  %s[STATE ERROR]%s COMMAND2 received before data initialization. Skipping.\n", yellow, reset)
				continue
			}

			fmt.Printf("\n🔄 %s[EVOLUTION]%s Processing %sGeneration #%d%s | Best Parent Miss: %s%.2f m%s\n",
				cyan, reset, purple, generations, reset, yellow, currentMedian, reset)

			population := geneticCalculation(bestRockets, currentMedian, bodyMass, distance, maximumBurnRate, surfaceGravity, chunk)

			err = core.NRocketProtocol(tools, population, "A")
			if err != nil {
				fmt.Printf("❌ %s[TRANSMISSION ERROR]%s Failed sending %v generation: %v\n", red, reset, generations, err)
			}

			err = core.GlobalFlush(tools)
			if err != nil {
				fmt.Printf("⚠️  %s[IO WARNING]%s Failed to flush evolved population buffer: %v\n", yellow, reset, err)
				return
			}

			fmt.Printf("🧬 %s[SUCCESS]%s Generation %s%d%s evolved. New DNA payload sent back.\n",
				green, reset, purple, generations, reset)

		case "FINISHWORKING":
			fmt.Printf("\n🛑 %s[SHUTDOWN]%s Received termination command from server. Exiting gracefully...\n", yellow, reset)
			return

		default:
			fmt.Printf("\n⚠️  %s[UNKNOWN COMMAND]%s Received unexpected instruction from server: %q\n", yellow, reset, readedCommand)
			continue
		}
	}
}
