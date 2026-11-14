# 🪐 Rocket Distributed Genetic Optimization Cluster (v3.1.0)

A high-performance, concurrent, distributed evolutionary simulation complex designed to optimize **two-stage rocket** launch parameters in 3D space. Built on a multi-threaded Go orchestration cluster and an asynchronous Python (`Pygame` + `Rich`) mission control client, communicating over real-time TCP sockets via port `8800`.

---

## ✨ What's New in v3.1.0

* **🚀 Two-Stage Rocket Architecture:** Replaced single-tank propulsion with independent Stage 1 & Stage 2 fuel reservoirs (`FirstFuel`, `SecondFuel`) and burn rates (`FirstBurnRate`, `SecondBurnRate`).
* **💥 Dynamic Stage Separation:** Once Stage 1 fuel is depleted, the simulation dynamically sheds the dry mass of the first stage booster (`60%` of body mass weighted by fuel ratio) mid-flight.
* **🌌 Full Solar System & Deep Space Registry:** Expanded from 4 bodies to **10 celestial environments** (`Me`, `Ve`, `Ea`, `Mo`, `Ma`, `Ju`, `Sa`, `Ur`, `Ne`, `Sp`) using individual surface gravity, planetary radius, base air resistance, and atmospheric scale height constants.
* **📡 Upgraded 13-Parameter Telemetry Protocol:** Expanded network serialization packets to stream full two-stage specs alongside 3D coordinates and compressed trajectory paths.
* **🎛️ Revamped Mission Control GUI:** Added live configuration fields for both stages and real-time leader/champion telemetry cards.

---

## 🏗️ Distributed Cluster Topology

The ecosystem enforces strict separation of concerns across **4 independent processes**. The Python client masquerades as **3 distinctive network identities** by spawning concurrent daemon threads:

```text
     [  visualize.py  ] (Python Client: 3D Radar, Fitness Chart, Config Injector)
        ├── Thread 1 (PARSER) ───> [   master   ] <───> [ genetic ] (Evolutionary GA Server)
        ├── Thread 2 (PRINTER) ──> (Orchestrator)
        └── Thread 3 (VISUAL) ───>       │
                                         └───> [ simulation ] (Concurrent Physics Engine)
```

### 🛰️ Core Network Nodes:

1. **`master` (Go):** Central hub and cluster router. Manages frame-rate synchronization (`waitSlowPython`), routes generation payloads, maps planetary constants, and broadcasts `FINISHWORKING` shutdown signals.
2. **`simulation` (Go):** Parallel physics engine. Spawns isolated goroutines for every specimen (`sync.WaitGroup`), integrating 3D trajectories at `dt = 0.01s` over a `300s` flight window.
3. **`genetic` (Go):** Evolutionary calculation core. Performs weighted parent crossovers, adaptive mutations, parameter boundary validation (`ValidationRocket`), and emergency population diversification when median fitness stagnates.
4. **`visualize.py` (Python):** Interactive mission control dashboard connecting under 3 handshakes:
   * **`I|AM|PARSER`** — Extracts GUI config inputs, calculates initial engine efficiency, and injects the configuration matrix into `master`.
   * **`I|AM|PRINTER`** — Streams generation medians to the terminal (`Rich` progress bars) and updates the live Leader/Champion telemetry card.
   * **`I|AM|VISUALIZATION`** — Renders the interactive 3D trajectory radar (drag to rotate Pitch/Yaw, `+`/`-` to zoom) alongside the real-time median convergence graph.

---

## 🚀 Two-Stage Physics & Celestial Framework

### 🌌 Celestial Object Registry
Planetary physics are defined via dedicated constants in `core` and selected in the GUI using 2-letter codes:

| Code | Celestial Body | Surface Gravity (\(g_0\)) | Radius (\(R\)) | Air Resistance | Scale Height (\(H\)) |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **`Me`** | Mercury | `3.70 m/s²` | `2,439,700 m` | `0.0` | `1.0 m` (Vacuum) |
| **`Ve`** | Venus | `8.87 m/s²` | `6,051,800 m` | `1.08` | `15,900 m` |
| **`Ea`** | **Earth** *(Default)* | `9.81 m/s²` | `6,371,000 m` | `0.02` | `8,500 m` |
| **`Mo`** | Moon | `1.62 m/s²` | `1,737,400 m` | `0.0` | `1.0 m` (Vacuum) |
| **`Ma`** | Mars | `3.71 m/s²` | `3,389,500 m` | `0.00033` | `11,100 m` |
| **`Ju`** | Jupiter | `24.79 m/s²` | `69,911,000 m` | `0.0026` | `27,000 m` |
| **`Sa`** | Saturn | `10.44 m/s²` | `58,232,000 m` | `0.0031` | `59,500 m` |
| **`Ur`** | Uranus | `8.87 m/s²` | `25,362,000 m` | `0.007` | `27,700 m` |
| **`Ne`** | Neptune | `11.15 m/s²` | `24,622,000 m` | `0.0075` | `19,100 m` |
| **`Sp`** | Deep Space | `0.00 m/s²` | `1e18 m` | `0.0` | `1.0 m` (Zero-G) |

### 📈 Flight Dynamics & Staging Mechanics
* **Two-Stage Propulsion & Jettison:** Stage 1 burns first (`FirstBurnRate * EngineEfficiency`). When `FirstFuel <= 0`, the booster separates, dropping `massFirstStage = (BodyMass * 0.6) * (FirstFuel / TotalFuel)`, and Stage 2 ignites immediately.
* **Inverse-Square Gravity Decay:**
  \[g(y) = g_0 \cdot \left(\frac{R}{R + y}\right)^2\]

* **Exponential Atmospheric Drag:**
  \[F_{\text{drag}} = C_{\text{air}} \cdot e^{-\frac{y}{H}} \cdot v^2\]

* **Fitness & Fuel Efficiency Scoring:**
  * Base score equals the minimum 3D Euclidean distance (`minDistToTarget`) achieved during flight.
  * **Failed Launch Penalty:** Rockets failing to clear `5.0 m` altitude receive a `+50,000.0` penalty.
  * **Fuel Conservation Bonus:** Rockets approaching the target receive a score reduction proportional to remaining unburned fuel (`remainingFuel * 2.0 * exp(-minDist / 500)`).

---

## 🏎️ Telemetry Data Layout (13-Parameter Packet)

Data streaming between `simulation` and `master` uses pipe-delimited (`|`) ASCII packets:

```text
Index:  [0]   [1]  [2]    [3]     [4]    [5]    [6]      [7]        [8]  [9]  [10] [11]    [12]
Fields: Pitch|Yaw |Fuel1 |Fuel2  |Burn1 |Burn2 |BodyMass|Efficiency|XPos|YPos|ZPos|Fitness|TrajectoryCSV
```

* `TrajectoryCSV` contains sampled 3D coordinates (`x1,y1,z1;x2,y2,z2;...`) recorded every 50 simulation steps (`0.5s`) for rendering on the Pygame 3D radar.

---

## 🏁 Cluster Bootstrapping Sequence

To ensure all 5 TCP handshakes complete cleanly without socket timeouts, launch the modules in separate terminals in this exact order:

### 1. Start the Network Orchestrator
```bash
cd master
go run .
```

### 2. Start the Parallel Physics Engine
```bash
cd simulation
go run .
```

### 3. Start the Genetic Algorithm Server
```bash
cd genetic
go run .
```

### 4. Launch the Python Mission Control GUI
```bash
python visualize.py
```

### 🎮 Controls & Execution
1. Enter your target 3D coordinates (`Target X/Y/Z`), planet code (e.g., `Ea`, `Ma`, `Sp`), population size, generations, and initial two-stage rocket parameters in the bottom-left panel.
2. Click **🔥 INJECT CONFIG & IGNITE ENGINE** to start evolution.
3. **3D Radar Controls:** Click and drag inside the top-left radar viewport to orbit the 3D camera; press `+` or `-` (when no text field is active) to zoom.
