package main

import (
	"bufio"
	"fmt"
	"net"
	"time"

	core "github.com/DavidGo-coder/rocket-trajecory-calc"
)

const (
	hostConnection string = "127.0.0.1"
	portConnection string = "8800"
)

func readPopCharacteristics(message []string) (int, int, int, int, error) {
	if len(message) != 5 {
		return 0, 0, 0, 0, fmt.Errorf("index out of slice")
	}

	generations, err := core.ParseInt(message, 1)
	if err != nil {
		return 0, 0, 0, 0, err
	}

	targetX, err := core.ParseInt(message, 2)
	if err != nil {
		return 0, 0, 0, 0, err
	}

	targetY, err := core.ParseInt(message, 3)
	if err != nil {
		return 0, 0, 0, 0, err
	}

	targetZ, err := core.ParseInt(message, 4)
	if err != nil {
		return 0, 0, 0, 0, err
	}

	return generations, targetX, targetY, targetZ, nil
}

func readMedian(median []string) (float64, error) {
	if len(median) != 2 {
		return 0.0, fmt.Errorf("index out of slice")
	}

	medianPop, err := core.ParseFloat(median, 1)
	if err != nil {
		return 0, err
	}

	return medianPop, nil
}

func main() {
	adress := net.JoinHostPort(hostConnection, portConnection)
	fmt.Printf("[INIT] Connecting to server at %s...\n", adress)

	connection, err := net.DialTimeout("tcp", adress, 5*time.Second)
	if err != nil {
		fmt.Printf("[ERROR] Connection failed: %v\n", err)
		return
	}

	defer connection.Close()
	reader := bufio.NewReader(connection)

	err = core.SendPacket(connection, []byte("I|AM|RESERVE|PRINTER"))
	if err != nil {
		fmt.Printf("[ERROR] Handshake failed: %v\n", err)
		return
	}

	tools, err := core.CreateTools(connection, reader)
	if err != nil {
		fmt.Printf("[ERROR] Stream initialization failed: %v\n", err)
		return
	}
	defer core.CloseWriters(tools)

	fmt.Println("[CONNECTED] Reserve printer attached. Waiting for mission parameters...")

	var medianPop float64
	var generations int
	var currentGen int

	for {
		message, err := core.ReadPacketSliced(tools.Reader)
		if err != nil {
			fmt.Printf("[ERROR] Failed to read characteristics: %v\n", err)
			return
		}

		if len(message) == 0 {
			fmt.Printf("[ERROR] Unexpected initial header: %v\n", message)
			continue
		}

		switch message[0] {
		case "SYNC":
			currentGenerations, err := core.ParseInt(message, 1)
			if err != nil {
				fmt.Printf("[ERROR] Sync was interrupted: %v", err)
			}

			currentGen = currentGenerations

			if currentGenerations > 0 {
				fmt.Println("\n==================================================")
				fmt.Printf("[PYTHON FAILURE] Primary UI / Printer disconnected!\n")
				fmt.Printf("[BACKUP ACTIVE] Reserve Go telemetry taking over at Gen %v...\n", currentGen+1)
				fmt.Println("==================================================")
			}

		case "CHARACTERISTICS":
			var generation, targetX, targetY, targetZ int

			generation, targetX, targetY, targetZ, err = readPopCharacteristics(message)
			if err != nil {
				fmt.Printf("[ERROR] Invalid characteristics format: %v\n", err)
				return
			}
			fmt.Printf("[MISSION] Generations: %d | Target: (%d, %d, %d) m\n", generation, targetX, targetY, targetZ)

			generations = generation
		case "MEDIAN":
			medianPop, err = readMedian(message)
			if err != nil {
				fmt.Printf("[ERROR] Failed to parse median: %v\n", err)
				return
			}

		case "CHAMPION":
			champion, err := core.ParseRocket(message[1:], "T")
			if err != nil {
				fmt.Printf("[ERROR] Failed to parse champion: %v\n", err)
				return
			}

			fmt.Printf("[GEN %d/%d] Median: %.2f m | Best Miss: %.2f m\n", currentGen+1, generations, medianPop, champion.Fitness)

			fmt.Println("[RESULT] WINNER FOUND! Target reached.")

			fmt.Printf("  Pitch            : %.2f deg\n", champion.PitchDegree)
			fmt.Printf("  Yaw              : %.2f deg\n", champion.YawDegree)
			fmt.Printf("  Stage 1 Fuel     : %.2f kg (Burn: %.2f kg/s)\n", champion.FirstFuel, champion.FirstBurnRate)
			fmt.Printf("  Stage 2 Fuel     : %.2f kg (Burn: %.2f kg/s)\n", champion.SecondFuel, champion.SecondBurnRate)
			fmt.Printf("  Body Mass        : %.2f kg\n", champion.BodyMass)
			fmt.Printf("  Engine Efficiency: %.2f\n", champion.EngineEfficiency)
			fmt.Printf("  Gravity Limit    : %.2f G\n", champion.GravityLimit)
			fmt.Printf("  Final Position   : X=%.2f, Y=%.2f, Z=%.2f m\n", champion.X, champion.Y, champion.Z)
			fmt.Printf("  Miss Distance    : %.2f m\n", champion.Fitness)
			fmt.Println("--------------------------------------------------")

			champion = core.Rocket{}
			currentGen = 0
			generations = 0
			continue
		case "GENERATION_CHAMPION":
			bestRocket, err := core.ParseRocket(message[1:], "T")
			if err != nil {
				fmt.Printf("[ERROR] Failed to parse generation leader: %v\n", err)
				return
			}

			fmt.Printf("[GEN %d/%d] Median: %.2f m | Leader Miss: %.2f m\n", currentGen+1, generations, medianPop, bestRocket.Fitness)

			fmt.Println("\n--------------------------------------------------")
			currentGen++
		case "FINISHWORKING":
			fmt.Printf("[THE END] Recieved command from server. ")
			return
		default:
			fmt.Printf("[ERROR] Unexpected command: %v\n", message)
			return

		}
	}
}
