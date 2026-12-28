package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"time"

	core "github.com/DavidGo-coder/rocket-trajecory-calc"
)

const (
	portConnection string = "8800"
	hostConnection string = "127.0.0.1"
)

func sendParameters(tools core.ConnectionTools, mode, planet string, x, y, z, popSize, gens int, rocket core.Rocket) error {
	err := core.SendMessage(tools, "%v|%v|%v|%v\n", planet, x, y, z)
	if err != nil {
		return err
	}

	err = core.RocketProtocol(tools, rocket, "A")
	if err != nil {
		return err
	}

	err = core.SendMessage(tools, "%v|%v|%v\n", popSize, gens, mode)
	if err != nil {
		return err
	}

	err = core.GlobalFlush(tools)
	if err != nil {
		return err
	}

	return nil
}

func main() {
	mode := flag.String("mode", "Algorithm", "mode of simulation: algorithm or flight")
	planet := flag.String("planet", "Ea", "enter planet for starting flight: Me, Ve, Ea, Mo, Ma, Ju, Sa, Ur, Ne, Sp")

	targetX := flag.Int("x", 500000, "target coordinate x")
	targetY := flag.Int("y", 500000, "target coordinate y")
	targetZ := flag.Int("z", 500000, "target coordinate Z")

	pitch := flag.Float64("pitch", 55, "first rocket pitch degree")
	yaw := flag.Float64("yaw", 35, "first rocket yaw degree")

	fuel1 := flag.Float64("fuel1", 75.0, "first fuel of the first rocket")
	fuel2 := flag.Float64("fuel2", 45.0, "second fuel of the first rocket")

	burn1 := flag.Float64("burn1", 7.0, "first burn rate of the first rocket")
	burn2 := flag.Float64("burn2", 3.0, "second burn rate of the first rocket")

	mass := flag.Float64("mass", 15.0, "body mass of the first rocket")
	efficiency := flag.Float64("efficiency", 2000.0, "engine efficiency of the first rocket")
	code := flag.String("material", "ALU", "bosy material of the first rocket: PPR, WOD, ICE, PLS, FBR, CFR, CER, ALU, TTN, STL, CPR, LED, TNG")

	popSize := flag.Int("popSize", 100, "population Size")
	gens := flag.Int("gens", 500, "generations")
	flag.Parse()

	address := net.JoinHostPort(hostConnection, portConnection)
	fmt.Printf("[INIT] Connecting CLI input node to %s...\n", address)
	connection, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		fmt.Printf("[ERROR] connection failed on port %v: %v", portConnection, err)
		return
	}
	defer connection.Close()

	reader := bufio.NewReader(connection)

	err = core.SendPacket(connection, []byte("I|AM|RESERVE|PARSER"))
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

	fmt.Println("[CONNECTED] Reserve CLI parser attached. Injecting mission parameters...")

	material, err := core.SearchMaterialByCode(*code)
	if err != nil {
		fmt.Printf("[WARNING] Unknown material code %v: %v. shifting to Aluminum (ALU).\n", *code, err)
		material = core.AvailableMaterials[8]
	}

	*mass = *mass * material.MassMultiplier
	gravityLimit := material.MaxGravity

	firstRocket := core.Rocket{PitchDegree: *pitch, YawDegree: *yaw, FirstFuel: *fuel1, SecondFuel: *fuel2, FirstBurnRate: *burn1, SecondBurnRate: *burn2, BodyMass: *mass, GravityLimit: gravityLimit, EngineEfficiency: *efficiency}

	err = sendParameters(tools, *mode, *planet, *targetX, *targetY, *targetZ, *popSize, *gens, firstRocket)
	if err != nil {
		fmt.Printf("[ERROR] Failed to transmit mission payload: %v\n", err)
		return
	}

	fmt.Println("--------------------------------------------------")
	fmt.Printf("[INJECTED] Mission payload accepted by orchestrator.\n")
	fmt.Printf("  Mode / Origin : %s | Planet: %s\n", *mode, *planet)
	fmt.Printf("  Target Vector : (%d, %d, %d) m\n", *targetX, *targetY, *targetZ)
	fmt.Printf("  Evolution     : PopSize=%d | MaxGens=%d\n", *popSize, *gens)
	fmt.Printf("  Rocket Specs  : Mass=%.2f kg | Material=%s (%.1fG) | Eff=%.1f\n", *mass, material.Code, gravityLimit, *efficiency)
	fmt.Println("--------------------------------------------------")
}
