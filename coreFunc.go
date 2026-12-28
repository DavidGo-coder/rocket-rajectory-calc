package core

import (
	"bufio"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"strconv"
	"strings"
)

func SendMessage(tools ConnectionTools, core string, arguments ...any) error {
	message := fmt.Sprintf(core, arguments...)

	if err := SendPacket(tools.Writer, []byte(message)); err != nil {
		return err
	}

	return nil
}

func SendPacket(writer io.Writer, data []byte) error {
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], uint32(len(data)))
	if _, err := writer.Write(header[:]); err != nil {
		return err
	}

	if _, err := writer.Write(data); err != nil {
		return err
	}

	return nil
}

func ReadPacket(reader io.Reader) (string, error) {
	var header [4]byte
	_, err := io.ReadFull(reader, header[:])
	if err != nil {
		return "", err
	}

	length := binary.BigEndian.Uint32(header[:])
	if length > 4*1024*1024 {
		return "", fmt.Errorf("packet too large for 4 bytes")
	}

	data := make([]byte, length)
	_, err = io.ReadFull(reader, data)
	if err != nil {
		return "", err
	}

	message := string(data)
	message = strings.TrimSpace(message)

	return message, nil
}

func ReadPacketSliced(reader io.Reader) ([]string, error) {
	message, err := ReadPacket(reader)
	if err != nil {
		return nil, err
	}
	message = strings.TrimSpace(message)
	splittedMessage := strings.Split(message, "|")

	return splittedMessage, nil
}

func RocketProtocol(tools ConnectionTools, rocket Rocket, command string) error {
	if len(command) < 1 || (command[:1] == "T" && len(command) < 3) {
		return fmt.Errorf("too short command")
	}

	switch command {
	case "A":
		err := SendMessage(tools, "%v|%v|%v|%v|%v|%v|%v|%v|%v\n", rocket.PitchDegree, rocket.YawDegree, rocket.FirstFuel, rocket.SecondFuel, rocket.FirstBurnRate, rocket.SecondBurnRate, rocket.BodyMass, rocket.EngineEfficiency, rocket.GravityLimit)
		if err != nil {
			return err
		}
	case "S":
		err := SendMessage(tools, "%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v\n", rocket.PitchDegree, rocket.YawDegree, rocket.FirstFuel, rocket.SecondFuel, rocket.FirstBurnRate, rocket.SecondBurnRate, rocket.BodyMass, rocket.EngineEfficiency, rocket.GravityLimit, rocket.X, rocket.Y, rocket.Z, rocket.Fitness, rocket.TrajectoryCSV)
		if err != nil {
			return err
		}
	default:
		if command[:1] == "T" && len(command) > 1 {
			err := SendMessage(tools, "%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v|%v\n", command[2:], rocket.PitchDegree, rocket.YawDegree, rocket.FirstFuel, rocket.SecondFuel, rocket.FirstBurnRate, rocket.SecondBurnRate, rocket.BodyMass, rocket.EngineEfficiency, rocket.GravityLimit, rocket.X, rocket.Y, rocket.Z, rocket.Fitness)
			if err != nil {
				return err
			}
		} else {
			return fmt.Errorf("incorrect command: %v", command)
		}
	}

	err := GlobalFlush(tools)
	if err != nil {
		return err
	}

	return nil
}

func NRocketProtocol(tools ConnectionTools, rockets []Rocket, command string) error {
	var err error
	for i := 0; i < len(rockets); i++ {
		err = RocketProtocol(tools, rockets[i], command)
		if err != nil {
			return err
		}
	}

	return nil
}

func SearchMaterialByLimit(glavityLimit float64) (Material, error) {
	for _, currentMaterial := range AvailableMaterials {
		if math.Abs(currentMaterial.MaxGravity-glavityLimit) < 0.01 {
			return currentMaterial, nil
		}
	}

	return Material{}, fmt.Errorf("material was not found: %v", glavityLimit)
}

func SearchMaterialByCode(code string) (Material, error) {
	for _, currentMaterial := range AvailableMaterials {
		if currentMaterial.Code == code {
			return currentMaterial, nil
		}
	}

	return Material{}, fmt.Errorf("material was not found: %v", code)
}

func GlobalFlush(tools ConnectionTools) error {
	if tools.Writer != nil {
		err := tools.Writer.Flush()
		if err != nil {
			return err
		}
	}

	if tools.Compressor != nil {
		err := tools.Compressor.Flush()
		if err != nil {
			return err
		}
	}

	return nil
}

func CloseWriters(tools ConnectionTools) error {
	var errs []error
	if tools.Conn != nil {
		if tools.Writer != nil {
			err := GlobalFlush(tools)
			if err != nil {
				errs = append(errs, err)
			}
		}

		if tools.Decompressor != nil {
			err := tools.Decompressor.Close()
			if err != nil {
				errs = append(errs, err)
			}
		}

		if tools.Compressor != nil {
			err := tools.Compressor.Close()
			if err != nil {
				errs = append(errs, err)
			}
		}

		err := tools.Conn.Close()
		if err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func CreateTools(connection net.Conn, reader *bufio.Reader) (connectionTools ConnectionTools, err error) {
	compressedWriter, err := flate.NewWriter(connection, 1)
	if err != nil {
		return connectionTools, err
	}

	bufferedWriter := bufio.NewWriter(compressedWriter)

	compressedReader := flate.NewReader(reader)
	bufferedReader := bufio.NewReader(compressedReader)

	if tcpConn, okay := connection.(*net.TCPConn); okay {
		_ = tcpConn.SetNoDelay(true)
	}

	connectionTools = ConnectionTools{Conn: connection, Reader: bufferedReader, Writer: bufferedWriter, Compressor: compressedWriter, Decompressor: compressedReader}
	return connectionTools, nil
}

func ParseFloat(slice []string, position int) (float64, error) {
	if position >= len(slice) || position < 0 {
		return 0.0, fmt.Errorf("index %v out of range", position)
	}
	result, err := strconv.ParseFloat(strings.TrimSpace(slice[position]), 64)
	if err != nil {
		return 0.0, err
	}
	return result, err
}

func ParseInt(slice []string, position int) (int, error) {
	if position >= len(slice) || position < 0 {
		return 0, fmt.Errorf("index %v out of range", position)
	}
	result, err := strconv.ParseInt(strings.TrimSpace(slice[position]), 10, 64)
	if err != nil {
		return 0, err
	}
	return int(result), err
}

func ParseRocket(rocketParameters []string, command string) (Rocket, error) {
	pitch, err := ParseFloat(rocketParameters, 0)
	if err != nil {
		return Rocket{}, err
	}

	yaw, err := ParseFloat(rocketParameters, 1)
	if err != nil {
		return Rocket{}, err
	}

	firstFuel, err := ParseFloat(rocketParameters, 2)
	if err != nil {
		return Rocket{}, err
	}

	secondFuel, err := ParseFloat(rocketParameters, 3)
	if err != nil {
		return Rocket{}, err
	}

	firstBurnRate, err := ParseFloat(rocketParameters, 4)
	if err != nil {
		return Rocket{}, err
	}

	secondBurnRate, err := ParseFloat(rocketParameters, 5)
	if err != nil {
		return Rocket{}, err
	}

	bodyMass, err := ParseFloat(rocketParameters, 6)
	if err != nil {
		return Rocket{}, err
	}

	engineEfficiency, err := ParseFloat(rocketParameters, 7)
	if err != nil {
		return Rocket{}, err
	}

	gravityLimit, err := ParseFloat(rocketParameters, 8)
	if err != nil {
		return Rocket{}, err
	}

	if command == "A" {
		rocket := Rocket{PitchDegree: pitch, YawDegree: yaw, FirstFuel: firstFuel, SecondFuel: secondFuel, FirstBurnRate: firstBurnRate, SecondBurnRate: secondBurnRate, BodyMass: bodyMass, EngineEfficiency: engineEfficiency, GravityLimit: gravityLimit}
		return rocket, err

	} else if command == "S" || command == "T" {
		x, err := ParseFloat(rocketParameters, 9)
		if err != nil {
			return Rocket{}, err
		}

		y, err := ParseFloat(rocketParameters, 10)
		if err != nil {
			return Rocket{}, err
		}

		z, err := ParseFloat(rocketParameters, 11)
		if err != nil {
			return Rocket{}, err
		}

		fitness, err := ParseFloat(rocketParameters, 12)
		if err != nil {
			return Rocket{}, err
		}

		switch command {
		case "T":
			rocket := Rocket{PitchDegree: pitch, YawDegree: yaw, FirstFuel: firstFuel, SecondFuel: secondFuel, FirstBurnRate: firstBurnRate, SecondBurnRate: secondBurnRate, BodyMass: bodyMass, EngineEfficiency: engineEfficiency, GravityLimit: gravityLimit, X: x, Y: y, Z: z, Fitness: fitness}
			return rocket, err

		case "S":
			var trajectoryCSV string

			if len(rocketParameters) != 14 {
				return Rocket{}, fmt.Errorf("index out of range")
			}

			trajectoryCSV = rocketParameters[13]

			rocket := Rocket{PitchDegree: pitch, YawDegree: yaw, FirstFuel: firstFuel, SecondFuel: secondFuel, FirstBurnRate: firstBurnRate, SecondBurnRate: secondBurnRate, BodyMass: bodyMass, EngineEfficiency: engineEfficiency, GravityLimit: gravityLimit, X: x, Y: y, Z: z, Fitness: fitness, TrajectoryCSV: trajectoryCSV}
			return rocket, err
		default:
			return Rocket{}, fmt.Errorf("🤯 an unexpected error occured: %v", command)
		}
	} else {
		return Rocket{}, fmt.Errorf("unknown command: %v", command)
	}
}

func ParseNRocket(totalRocket int, connectionReader *bufio.Reader, command string) ([]Rocket, error) {
	if totalRocket < 0 {
		return []Rocket{}, fmt.Errorf("negative value of total Rocket: %v", totalRocket)
	}
	rockets := make([]Rocket, totalRocket)

	for countRocket := 0; countRocket < totalRocket; countRocket++ {

		rocketParameters, err := ReadPacketSliced(connectionReader)
		if err != nil {
			return rockets, err
		}
		rocket, err := ParseRocket(rocketParameters, command)
		if err != nil {
			return rockets, err
		}
		rockets[countRocket] = rocket
	}

	return rockets, nil
}

func ValidationRocket(rocket Rocket, distance, gravity float64) Rocket {
	if rocket.GravityLimit <= 0 {
		ApplyRandomMaterial(&rocket)
	}

	if rocket.BodyMass < 0.1 {
		rocket.BodyMass = 0.1
	}

	rocket.PitchDegree = math.Mod(rocket.PitchDegree, 360.0)
	if rocket.PitchDegree < 0 {
		rocket.PitchDegree += 360.0
	}
	rocket.YawDegree = math.Mod(rocket.YawDegree, 360.0)
	if rocket.YawDegree < 0 {
		rocket.YawDegree += 360.0
	}

	if rocket.FirstFuel < 1.0 {
		rocket.FirstFuel = 1.0
	}
	if rocket.SecondFuel < 1.0 {
		rocket.SecondFuel = 1.0
	}

	distScale := math.Log10(math.Max(1.0, distance)/1000.0 + 1.0)
	maxFuelMultiplier := 16.0 + distScale*8.0
	maxFuel := rocket.BodyMass * maxFuelMultiplier

	sumFuel := rocket.FirstFuel + rocket.SecondFuel
	if sumFuel > maxFuel {
		scale := maxFuel / sumFuel
		rocket.FirstFuel *= scale
		rocket.SecondFuel *= scale
	}

	if rocket.EngineEfficiency < 500.0 {
		rocket.EngineEfficiency = 500.0
	}

	gravityCondition := math.Max(1.0, gravity/SurfaceGravityEarth)
	maxEfficiency := (2500.0 + distScale*1200.0) * gravityCondition
	if rocket.EngineEfficiency > maxEfficiency {
		rocket.EngineEfficiency = maxEfficiency
	}

	totalMass := rocket.BodyMass + rocket.FirstFuel + rocket.SecondFuel
	maxAllowedAccel := (rocket.GravityLimit * SurfaceGravityEarth) * 0.95      //+ gravity
	maxSafeBurnRate := (totalMass * maxAllowedAccel / rocket.EngineEfficiency) //* 1.5

	if maxSafeBurnRate > rocket.FirstFuel*2.0 {
		maxSafeBurnRate = math.Max(1.0, rocket.FirstFuel*2.0)
	}

	if rocket.FirstBurnRate < 0.05 {
		rocket.FirstBurnRate = 0.05
	}
	if rocket.FirstBurnRate > maxSafeBurnRate {
		rocket.FirstBurnRate = maxSafeBurnRate
	}

	secondStageMass := (rocket.BodyMass * 0.4) + rocket.SecondFuel
	maxSecondBurnRate := (secondStageMass * maxAllowedAccel / rocket.EngineEfficiency) // * 1.5
	if maxSecondBurnRate > rocket.SecondFuel*2.0 {
		maxSecondBurnRate = math.Max(1.0, rocket.SecondFuel*2.0)
	}

	if rocket.SecondBurnRate < 0.05 {
		rocket.SecondBurnRate = 0.05
	}
	if rocket.SecondBurnRate > maxSecondBurnRate {
		rocket.SecondBurnRate = maxSecondBurnRate
	}

	if gravity > 0 && rocket.EngineEfficiency*rocket.FirstBurnRate <= totalMass*gravity {
		neededBurn := (totalMass * gravity * 1.1) / rocket.EngineEfficiency
		rocket.FirstBurnRate = math.Min(maxSafeBurnRate, neededBurn)
	}

	return rocket
}

func ApplyRandomMaterial(rocket *Rocket) {
	material := AvailableMaterials[rand.IntN(len(AvailableMaterials))]
	rocket.BodyMass = rocket.BodyMass * material.MassMultiplier
	rocket.GravityLimit = material.MaxGravity
}

func LocalPlanetCoordinates(originCode string) []Planet {
	listPlanetCoordinates := make(map[string][3]float64, len(AvailablePlanets))
	for _, currentPlanet := range AvailablePlanets {
		if currentPlanet.Planet == sun || currentPlanet.Planet == moon {
			continue
		}
		radius := currentPlanet.OrbitRadius * AUMeters
		orbitPosition := currentPlanet.PositionPlanet * math.Pi / 180.0
		orbitAngle := currentPlanet.OrbitAngle * math.Pi / 180.0
		listPlanetCoordinates[currentPlanet.Planet] = [3]float64{
			radius * math.Cos(orbitPosition) * math.Cos(orbitAngle),
			radius * math.Sin(orbitAngle),
			radius * math.Sin(orbitPosition) * math.Cos(orbitAngle),
		}
	}
	earth := listPlanetCoordinates[planetEarth]
	listPlanetCoordinates[moon] = [3]float64{earth[0] + 220_000_000.0, earth[1] + 140_000_000.0, earth[2] + 280_000_000.0}

	originPosition := listPlanetCoordinates[originCode]
	var originRadius float64
	if originCode != space {
		for _, currentPlanet := range AvailablePlanets {
			if currentPlanet.Planet == originCode {
				originRadius = currentPlanet.Radius
				break
			}
		}
	}

	result := make([]Planet, 0, len(AvailablePlanets))
	for _, currentPlanet := range AvailablePlanets {
		if currentPlanet.Planet == space {
			continue
		}
		position := listPlanetCoordinates[currentPlanet.Planet]
		currentPlanet.CoordinateX = position[0] - originPosition[0]
		currentPlanet.CoordinateY = position[1] - originPosition[1]

		currentPlanet.CoordinateY -= originRadius
		currentPlanet.CoordinateZ = position[2] - originPosition[2]
		result = append(result, currentPlanet)
	}
	return result
}
