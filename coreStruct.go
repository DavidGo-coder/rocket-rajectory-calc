package core

import (
	"bufio"
	"compress/flate"
	"net"
)

type Rocket struct {
	PitchDegree      float64
	YawDegree        float64
	FirstFuel        float64
	SecondFuel       float64
	FirstBurnRate    float64
	SecondBurnRate   float64
	BodyMass         float64
	EngineEfficiency float64
	Fitness          float64
	X, Y, Z          float64
	TrajectoryCSV    string
}

type ConnectionTools struct {
	Conn       net.Conn
	Reader     *bufio.Reader
	Writer     *bufio.Writer
	Compressor *flate.Writer
}

const (
	RadiusPlanetMercury = 2439700.0
	RadiusPlanetVenus   = 6051800.0
	RadiusPlanetEarth   = 6371000.0
	RadiusPlanetMoon    = 1737400.0
	RadiusPlanetMars    = 3389500.0
	RadiusPlanetJupiter = 69911000.0
	RadiusPlanetSaturn  = 58232000.0
	RadiusPlanetUranus  = 25362000.0
	RadiusPlanetNeptune = 24622000
	RadiusSpace         = 1e18
)

const (
	AirResistanceMercury = 0.0
	AirResistanceVenus   = 1.08
	AirResistanceEarth   = 0.02
	AirResistanceMoon    = 0.0
	AirResistanceMars    = 0.00033
	AirResistanceJupiter = 0.0026
	AirResistanceSaturn  = 0.0031
	AirResistanceUranus  = 0.007
	AirResistanceNeptune = 0.0075
	AirResistanceSpace   = 0.0
)

const (
	SurfaceGravityMercury = 3.70
	SurfaceGravityVenus   = 8.87
	SurfaceGravityEarth   = 9.81
	SurfaceGravityMoon    = 1.62
	SurfaceGravityMars    = 3.71
	SurfaceGravityJupiter = 24.79
	SurfaceGravitySaturn  = 10.44
	SurfaceGravityUranus  = 8.87
	SurfaceGravityNeptune = 11.15
	SurfaceGravitySpace   = 0.0
)

const (
	ScaleHeightMercury = 1.0
	ScaleHeightVenus   = 15900.0
	ScaleHeightEarth   = 8500.0
	ScaleHeightMoon    = 1.0
	ScaleHeightMars    = 11100.0
	ScaleHeightJupiter = 27000.0
	ScaleHeightSaturn  = 59500.0
	ScaleHeightUranus  = 27700.0
	ScaleHeightNeptune = 19100.0
	ScaleHeightSpace   = 1.0
)

const (
	FailedLaunchPenalty = 50000.0
	TimeSimulation      = 300.0
	OneMomentSimulation = 0.01
)
