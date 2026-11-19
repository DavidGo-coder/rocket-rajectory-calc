package core

import (
	"bufio"
	"compress/flate"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"strconv"
	"strings"
)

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
	if tools.Conn != nil {
		if tools.Writer != nil {
			err := GlobalFlush(tools)
			if err != nil {
				return err
			}
		}

		if tools.Compressor != nil {
			err := tools.Compressor.Close()
			if err != nil {
				return err
			}
		}

		tools.Conn.Close()
	}

	return nil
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

	connectionTools = ConnectionTools{Conn: connection, Reader: bufferedReader, Writer: bufferedWriter, Compressor: compressedWriter}
	return connectionTools, nil
}

func ParseFloat(slice []string, position int) (float64, error) {
	if position >= len(slice) {
		return 0.0, fmt.Errorf("Index %v of range", position)
	}
	result, err := strconv.ParseFloat(strings.TrimSpace(slice[position]), 64)
	if err != nil {
		return 0.0, err
	}
	return result, err
}

func ParseInt(slice []string, position int) (int, error) {
	if position >= len(slice) {
		return 0, fmt.Errorf("index %v out of range", position)
	}
	result, err := strconv.ParseInt(strings.TrimSpace(slice[position]), 10, 64)
	if err != nil {
		return 0, err
	}
	return int(result), err
}

func ReadInput(bufferedReader *bufio.Reader) (string, error) {
	readedData, err := bufferedReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	readedData = strings.TrimSpace(readedData)
	return readedData, err
}

func ReadInputSliced(bufferedReader *bufio.Reader) ([]string, error) {
	readedData, err := bufferedReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return nil, err
	}
	splitedData := strings.Split(readedData, "|")
	if err == io.EOF && splitedData[0] != "" {
		err = nil
	}
	return splitedData, err
}

func ReadInputCommaSliced(bufferedReader *bufio.Reader) ([]string, error) {
	readedData, err := bufferedReader.ReadString('\n')
	if err != nil && err != io.EOF {
		return nil, err
	}
	splitedData := strings.Split(readedData, ",")
	if err == io.EOF && splitedData[0] != "" {
		err = nil
	}
	return splitedData, err
}

func ValidationRocket(rocket Rocket, distance, gravity float64) Rocket {
	baseMaxEfficiency := 2500.0

	gravityRatio := gravity / 9.81
	efficiencyBonus := math.Log(distance/50.0+1) * 500.0 * gravityRatio

	maxEfficiency := baseMaxEfficiency + efficiencyBonus

	baseEfficiency := 1500.0
	flyAbilityCoefficient := 1.5
	distanceBonus := math.Log(distance/100.0+1) * 8.0

	totalMass := rocket.BodyMass + rocket.FirstFuel + rocket.SecondFuel

	firstMinBurnToStart := (totalMass * gravity) / baseEfficiency

	firstMaximumBurnRate := (firstMinBurnToStart * flyAbilityCoefficient) + distanceBonus

	secondMinBurnToStart := (totalMass * gravity) / baseEfficiency

	secondMaximumBurnRate := (secondMinBurnToStart * flyAbilityCoefficient) + distanceBonus

	if gravity == 0.0 {
		firstMaximumBurnRate = rocket.FirstFuel
		if firstMaximumBurnRate < distanceBonus {
			firstMaximumBurnRate = distanceBonus
		}

		secondMaximumBurnRate = rocket.SecondFuel
		if secondMaximumBurnRate < distanceBonus {
			secondMaximumBurnRate = distanceBonus
		}

		rocket.PitchDegree = math.Mod(rocket.PitchDegree, 360)
		if rocket.PitchDegree < 0 {
			rocket.PitchDegree += 360
		}

		rocket.YawDegree = math.Mod(rocket.YawDegree, 360)
		if rocket.YawDegree < 0 {
			rocket.YawDegree += 180
		}
	} else {
		rocket.PitchDegree = math.Mod(rocket.PitchDegree, 180)
		if rocket.PitchDegree < 0 {
			rocket.PitchDegree += 360
		}

		rocket.YawDegree = math.Mod(rocket.YawDegree, 360)
		if rocket.YawDegree < 0 {
			rocket.YawDegree += 360
		}
	}

	if rocket.FirstFuel < 5.0 {
		rocket.FirstFuel = 5.0
	}
	if rocket.SecondFuel < 5.0 {
		rocket.SecondFuel = 5.0
	}
	if rocket.FirstFuel+rocket.SecondFuel > rocket.BodyMass*16.0 {
		coefficientRotation := rand.Float64()
		rocket.FirstFuel = coefficientRotation * rocket.BodyMass * 16.0
		rocket.SecondFuel = (1 - coefficientRotation) * rocket.BodyMass * 16.0
	}
	if rocket.EngineEfficiency < 500.0 {
		rocket.EngineEfficiency = 500.0
	}
	if rocket.EngineEfficiency > maxEfficiency {
		rocket.EngineEfficiency = maxEfficiency
	}
	if gravity > 0 && rocket.EngineEfficiency*rocket.FirstBurnRate < (rocket.BodyMass+rocket.FirstFuel)*gravity {
		rocket.FirstBurnRate = (rocket.BodyMass + rocket.FirstFuel) * gravity * 1.3 / rocket.EngineEfficiency
	}
	if gravity > 0 && rocket.EngineEfficiency*rocket.SecondBurnRate < (rocket.BodyMass+rocket.SecondFuel)*gravity {
		rocket.SecondBurnRate = (rocket.BodyMass + rocket.SecondFuel) * gravity * 1.3 / rocket.EngineEfficiency
	}
	if rocket.FirstBurnRate > firstMaximumBurnRate {
		rocket.FirstBurnRate = firstMaximumBurnRate
	}
	if rocket.SecondBurnRate > secondMaximumBurnRate {
		rocket.SecondBurnRate = secondMaximumBurnRate
	}

	rocket = Rocket{PitchDegree: rocket.PitchDegree, YawDegree: rocket.YawDegree, FirstFuel: rocket.FirstFuel, SecondFuel: rocket.SecondFuel, FirstBurnRate: rocket.FirstBurnRate, SecondBurnRate: rocket.SecondBurnRate, BodyMass: rocket.BodyMass, EngineEfficiency: rocket.EngineEfficiency}
	return rocket
}

func ParseRocket(rocketParameters []string) (Rocket, error) {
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

	rocket := Rocket{PitchDegree: pitch, YawDegree: yaw, FirstFuel: firstFuel, SecondFuel: secondFuel, FirstBurnRate: firstBurnRate, SecondBurnRate: secondBurnRate, BodyMass: bodyMass, EngineEfficiency: engineEfficiency}
	return rocket, err
}

func ParseAndValidateRocket(rocketParameters []string, distance, maximumBurnRate, gravity float64) (Rocket, error) {
	rocket, err := ParseRocket(rocketParameters)
	if err != nil {
		return Rocket{}, err
	}

	rocket = ValidationRocket(rocket, distance, gravity)
	return rocket, nil
}

func ParseNRocket(totalRocket int, connectionReader *bufio.Reader) ([]Rocket, error) {
	rockets := make([]Rocket, totalRocket)

	for countRocket := 0; countRocket < totalRocket; countRocket++ {

		rocketParameters, err := ReadInputSliced(connectionReader)
		if err != nil {
			return rockets, err
		}
		rocket, err := ParseRocket(rocketParameters)
		if err != nil {
			return rockets, err
		}
		rockets[countRocket] = rocket
	}

	return rockets, nil
}

func ParseNRocketValidated(totalRocket int, connectionReader *bufio.Reader, distance, maximumBurnRate, gravity float64) ([]Rocket, error) {
	rockets := make([]Rocket, totalRocket)

	for countRocket := 0; countRocket < totalRocket; countRocket++ {

		rocketParameters, err := ReadInputSliced(connectionReader)
		if err != nil {
			return rockets, err
		}
		rocket, err := ParseAndValidateRocket(rocketParameters, distance, maximumBurnRate, gravity)
		if err != nil {
			return rockets, err
		}
		rockets[countRocket] = rocket
	}

	return rockets, nil
}
