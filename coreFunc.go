package core

import (
	"bufio"
	"io"
	"math"
	"net"
	"strconv"
	"strings"
)

func CreateTools(connection net.Conn, reader *bufio.Reader) ConnectionTools {
	writer := bufio.NewWriter(connection)
	connectionTools := ConnectionTools{Conn: connection, Reader: reader, Writer: writer}
	return connectionTools
}

func ParseFloat(slice []string, position int) (float64, error) {
	result, err := strconv.ParseFloat(strings.TrimSpace(slice[position]), 64)
	if err != nil {
		return 0.0, err
	}
	return result, err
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

func ParseInt(slice []string, position int) (int, error) {
	result, err := strconv.ParseInt(strings.TrimSpace(slice[position]), 10, 64)
	if err != nil {
		return 0, err
	}
	return int(result), err
}

func ValidationRocket(rocket Rocket, distance, gravity float64) Rocket {
	baseMaxEfficiency := 2500.0

	gravityRatio := gravity / 9.81
	efficiencyBonus := math.Log(distance/50.0+1) * 500.0 * gravityRatio

	maxEfficiency := baseMaxEfficiency + efficiencyBonus

	totalMass := rocket.BodyMass + rocket.Fuel
	baseEfficiency := 1500.0
	minBurnToStart := (totalMass * gravity) / baseEfficiency

	flyAbilityCoefficient := 1.5
	distanceBonus := math.Log(distance/100.0+1) * 8.0

	maximumBurnRate := (minBurnToStart * flyAbilityCoefficient) + distanceBonus

	if gravity == 0.0 {
		maximumBurnRate = rocket.Fuel
		if maximumBurnRate < distanceBonus {
			maximumBurnRate = distanceBonus
		}

		if rocket.PitchDegree <= 1 {
			rocket.PitchDegree = 1
		}
		if rocket.PitchDegree >= 359 {
			rocket.PitchDegree = math.Mod(rocket.PitchDegree, 360)
		}
		if rocket.YawDegree <= 1 {
			rocket.YawDegree = 1
		}
		if rocket.YawDegree >= 359 {
			rocket.YawDegree = math.Mod(rocket.YawDegree, 360)
		}
	} else {
		if rocket.PitchDegree <= 1 {
			rocket.PitchDegree = 1
		}
		if rocket.PitchDegree >= 179 {
			rocket.PitchDegree = 179
		}
		if rocket.YawDegree <= 1 {
			rocket.YawDegree = 1
		}
		if rocket.YawDegree >= 179 {
			rocket.YawDegree = 179
		}
	}

	if rocket.Fuel < 5.0 {
		rocket.Fuel = 5.0
	}
	if rocket.Fuel > rocket.BodyMass*10.0 {
		rocket.Fuel = rocket.BodyMass * 10.0
	}
	if rocket.EngineEfficiency < 500.0 {
		rocket.EngineEfficiency = 500.0
	}
	if rocket.EngineEfficiency > maxEfficiency {
		rocket.EngineEfficiency = maxEfficiency
	}
	if gravity > 0 && rocket.EngineEfficiency*rocket.BurnRate < (rocket.BodyMass+rocket.Fuel)*gravity {
		rocket.BurnRate = (rocket.BodyMass + rocket.Fuel) * gravity * 1.3 / rocket.EngineEfficiency
	}
	if rocket.BurnRate > maximumBurnRate {
		rocket.BurnRate = maximumBurnRate
	}

	rocket = Rocket{PitchDegree: rocket.PitchDegree, YawDegree: rocket.YawDegree, Fuel: rocket.Fuel, BurnRate: rocket.BurnRate, BodyMass: rocket.BodyMass, EngineEfficiency: rocket.EngineEfficiency}
	return rocket
}

func ParseRocketCharacteristics(rocketParameters []string) (Rocket, error) {
	pitch, err := ParseFloat(rocketParameters, 0)
	if err != nil {
		return Rocket{}, err
	}

	yaw, err := ParseFloat(rocketParameters, 1)
	if err != nil {
		return Rocket{}, err
	}

	fuel, err := ParseFloat(rocketParameters, 2)
	if err != nil {
		return Rocket{}, err
	}

	burnRate, err := ParseFloat(rocketParameters, 3)
	if err != nil {
		return Rocket{}, err
	}

	bodyMass, err := ParseFloat(rocketParameters, 4)
	if err != nil {
		return Rocket{}, err
	}

	engineEfficiency, err := ParseFloat(rocketParameters, 5)
	if err != nil {
		return Rocket{}, err
	}

	rocket := Rocket{PitchDegree: pitch, YawDegree: yaw, Fuel: fuel, BurnRate: burnRate, BodyMass: bodyMass, EngineEfficiency: engineEfficiency}
	return rocket, err
}

func ParseRocket(rocketParameters []string, distance, maximumBurnRate, gravity float64) (Rocket, error) {
	rocket, err := ParseRocketCharacteristics(rocketParameters)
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
		rocket, err := ParseRocketCharacteristics(rocketParameters)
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
		rocket, err := ParseRocket(rocketParameters, distance, maximumBurnRate, gravity)
		if err != nil {
			return rockets, err
		}
		rockets[countRocket] = rocket
	}

	return rockets, nil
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
