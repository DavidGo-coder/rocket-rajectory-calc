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
	GravityLimit     float64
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

type Material struct {
	Code           string
	MassMultiplier float64
	MaxGravity     float64
}

type Planet struct {
	Planet        string
	Radius        float64
	AirResistance float64
	Gravity       float64
	Height        float64
}

var AvaliablePlanets = []Planet{
	{planetMercury, radiusPlanetMercury, airResistanceMercury, surfaceGravityMercury, scaleHeightMercury},
	{planetVenus, radiusPlanetVenus, airResistanceVenus, surfaceGravityVenus, scaleHeightVenus},
	{planetEarth, radiusPlanetEarth, airResistanceEarth, SurfaceGravityEarth, scaleHeightEarth},
	{moon, radiusMoon, airResistanceMoon, surfaceGravityMoon, scaleHeightMoon},
	{planetMars, radiusPlanetMars, airResistanceMars, surfaceGravityMars, scaleHeightMars},
	{planetJupiter, radiusPlanetJupiter, airResistanceJupiter, surfaceGravityJupiter, scaleHeightJupiter},
	{planetSaturn, radiusPlanetSaturn, airResistanceSaturn, surfaceGravitySaturn, scaleHeightSaturn},
	{planetUranus, radiusPlanetUranus, airResistanceUranus, surfaceGravityUranus, scaleHeightUranus},
	{planetNeptune, radiusPlanetNeptune, airResistanceNeptune, surfaceGravityNeptune, scaleHeightNeptune},
	{space, radiusSpace, airResistanceSpace, surfaceGravitySpace, scaleHeightSpace},
}

var AvailableMaterials = []Material{
	{matPaper, massPaper, maxGPaper},
	{matWood, massWood, maxGWood},
	{matIce, massIce, maxGIce},
	{matPlastic, massPlastic, maxGPlastic},
	{matFiberglass, massFiberglass, maxGFiberglass},
	{matCarbon, massCarbon, maxGCarbon},
	{matCeramic, massCeramic, maxGCeramic},
	{matBeryllium, massBeryllium, maxGBeryllium},
	{matAluminum, massAluminum, maxGAluminum},
	{matTitanium, massTitanium, maxGTitanium},
	{matSteel, massSteel, maxGSteel},
	{matCopper, massCopper, maxGCopper},
	{matLead, massLead, maxGLead},
	{matTungsten, massTungsten, maxGTungsten},
}

const (
	planetMercury = "Me"
	planetVenus   = "Ve"
	planetEarth   = "Ea"
	moon          = "Mo"
	planetMars    = "Ma"
	planetJupiter = "Ju"
	planetSaturn  = "Sa"
	planetUranus  = "Ur"
	planetNeptune = "Ne"
	space         = "Sp"
)

const (
	matPaper      = "PPR"
	matWood       = "WOD"
	matIce        = "ICE"
	matPlastic    = "PLS"
	matFiberglass = "FBR"
	matCarbon     = "CFR"
	matCeramic    = "CER"
	matBeryllium  = "BER"
	matAluminum   = "ALU"
	matTitanium   = "TTN"
	matSteel      = "STL"
	matCopper     = "CPR"
	matLead       = "LED"
	matTungsten   = "TNG"
)

const (
	massPaper      = 0.30
	massWood       = 0.20
	massIce        = 0.34
	massPlastic    = 0.40
	massFiberglass = 0.70
	massCarbon     = 0.59
	massCeramic    = 0.85
	massBeryllium  = 0.68
	massAluminum   = 1.00
	massTitanium   = 1.64
	massSteel      = 2.93
	massCopper     = 3.30
	massLead       = 4.20
	massTungsten   = 7.15
)

const (
	maxGPaper      = 4.5
	maxGWood       = 12.5
	maxGIce        = 2.7
	maxGPlastic    = 5.2
	maxGFiberglass = 33.3
	maxGCarbon     = 84.3
	maxGCeramic    = 4.2
	maxGBeryllium  = 24.8
	maxGAluminum   = 15.0
	maxGTitanium   = 19.4
	maxGSteel      = 13.7
	maxGCopper     = 3.6
	maxGLead       = 0.5
	maxGTungsten   = 4.7
)

const (
	radiusPlanetMercury = 2439700.0
	radiusPlanetVenus   = 6051800.0
	radiusPlanetEarth   = 6371000.0
	radiusMoon          = 1737400.0
	radiusPlanetMars    = 3389500.0
	radiusPlanetJupiter = 69911000.0
	radiusPlanetSaturn  = 58232000.0
	radiusPlanetUranus  = 25362000.0
	radiusPlanetNeptune = 24622000
	radiusSpace         = 1e18
)

const (
	airResistanceMercury = 0.0
	airResistanceVenus   = 1.08
	airResistanceEarth   = 0.02
	airResistanceMoon    = 0.0
	airResistanceMars    = 0.00033
	airResistanceJupiter = 0.0026
	airResistanceSaturn  = 0.0031
	airResistanceUranus  = 0.007
	airResistanceNeptune = 0.0075
	airResistanceSpace   = 0.0
)

const (
	surfaceGravityMercury = 3.70
	surfaceGravityVenus   = 8.87
	SurfaceGravityEarth   = 9.81
	surfaceGravityMoon    = 1.62
	surfaceGravityMars    = 3.71
	surfaceGravityJupiter = 24.79
	surfaceGravitySaturn  = 10.44
	surfaceGravityUranus  = 8.87
	surfaceGravityNeptune = 11.15
	surfaceGravitySpace   = 0.0
)

const (
	scaleHeightMercury = 1.0
	scaleHeightVenus   = 15900.0
	scaleHeightEarth   = 8500.0
	scaleHeightMoon    = 1.0
	scaleHeightMars    = 11100.0
	scaleHeightJupiter = 27000.0
	scaleHeightSaturn  = 59500.0
	scaleHeightUranus  = 27700.0
	scaleHeightNeptune = 19100.0
	scaleHeightSpace   = 1.0
)

const (
	FailedLaunchPenalty  = 50000.0
	TimeSimulation       = 300.0
	OneMomentSimulation  = 0.01
	StructuralGThreshold = 10.0
)
