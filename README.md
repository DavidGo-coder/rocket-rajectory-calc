# 🪐 Rocket Distributed Genetic Optimization Cluster (v4.0.0)

A high-performance, fault-tolerant, **horizontally scalable** evolutionary simulation complex designed to optimize **two-stage rocket** launch parameters and structural material limits in 3D space. Powered by a multi-node Go orchestration cluster and an upgraded asynchronous Python (`Pygame` + `Rich`) mission control client over real-time TCP sockets (`port 8800`).

---

## 🎉 What's New in v4.0.0 — Major Architecture Milestone

v4.0.0 marks a massive leap from a fixed 4-process setup to a **true multi-node distributed compute cluster**:

* **🌐 Multi-Node Horizontal Scaling (Smart Load Balancer):** `master` no longer limits you to one physics engine and one genetic server. Spin up **as many `simulation` and `genetic` workers as your hardware allows** — the orchestrator automatically shards populations and elite gene pools across all active cluster nodes.
* **♻️ Persistent Compute Cluster (Zero-Downtime Relaunches):** Go physics and genetic workers now stay warm and connected across consecutive runs. Close or restart `visualize.py` anytime — the cluster cleanly resets Python tunnels and awaits your next mission without rebooting worker nodes.
* **🛡️ Hull Materials & Structural G-Load Limits (`GravityLimit`):** Added rocket material durability constraints (`GravityLimit`) into the genome and physics solver. Rockets exceeding structural G-force tolerances during high-thrust burns suffer structural failure, forcing evolution to balance raw thrust against material stress.
* **🧠 Physics-Aware Burn Ceiling & Adaptive Precision:** `master` now dynamically computes `maximumBurnRate` from rocket wet mass, local gravity, and 3D target distance, while calibrating `adaptiveThreshold` (`max(80.0, initialMedian * 0.001)`) to guarantee surgical landings.
* **🎨 Overhauled Python Mission Control & Hardened Networking:** Upgraded `visualize.py` UI/UX alongside 5-second handshake read deadlines, duplicate-module protection, and expressive cluster telemetry logs.

---

## 🏗️ Distributed Cluster Topology

The v4.0.0 ecosystem decouples orchestration, UI, and horizontal compute pools. The Python client connects via **3 concurrent daemon threads**, while Go compute workers scale dynamically:

```text
     [  visualize.py  ] (Upgraded Python Client: 3D Radar, Fitness Chart, Material & Stage Config)
        ├── Thread 1 (PARSER) ───> ┌───────────────────┐ <───> [ genetic #1 ... #N ] (Scalable GA Pool)
        ├── Thread 2 (PRINTER) ──> │      master       │
        └── Thread 3 (VISUAL) ───> │  (Cluster Hub)    │ <───> [ simulation #1 ... #M ] (Scalable Physics Pool)
                                   └───────────────────┘
```

### 🛰️ Core Network Nodes:

1. **`master` (Go Orchestrator):** Central cluster router and smart load balancer. Distributes population slices, aggregates worker medians, enforces `35ms` frame-paced sync (`waitSlowPython`), and manages session lifecycles.
2. **`simulation` (Go Physics Pool — `1..M` nodes):** Parallel trajectory solvers. Each node spawns isolated goroutines per specimen (`sync.WaitGroup`), integrating 3D flight dynamics (`dt = 0.01s`, `300s` window) and validating material G-load survival.
3. **`genetic` (Go Evolution Pool — `1..N` nodes):** Distributed evolutionary cores. Receive elite subsets from `master`, perform weighted parent crossovers, adaptive mutations, and stagnation diversification.
4. **`visualize.py` (Python Mission Control):** Interactive command center connecting under 3 handshakes:
   * **`I|AM|PARSER`** — Extracts GUI mission specs, material limits, and two-stage parameters, injecting the configuration matrix into `master`.
   * **`I|AM|PRINTER`** — Streams generation medians (`Rich` live progress bars) and updates the Leader/Champion telemetry cards.
   * **`I|AM|VISUALIZATION`** — Renders the interactive 3D trajectory radar (drag to rotate Pitch/Yaw, `+`/`-` to zoom) and live median fitness convergence graph.

---

## 🚀 Materials, Two-Stage Physics & Celestial Framework

### 🛡️ Hull Materials & Structural Limits
* **Material Tolerance (`GravityLimit`):** Each rocket carries a structural G-force threshold dictated by its hull material properties.
* **Dynamic Stress Evaluation:** High-thrust acceleration or extreme atmospheric entry forces are checked against `GravityLimit` at every simulation step — penalizing fragile builds that tear apart mid-flight.

### 🌌 Celestial Object Registry
Planetary physics are defined via dedicated constants in `core` and selected in the GUI using 2-letter codes:

| Code | Celestial Body | Surface Gravity (g₀) | Radius (R) | Air Resistance | Scale Height (H) |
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
* **Two-Stage Propulsion & Jettison:** Stage 1 burns first (`FirstBurnRate * EngineEfficiency`). When `FirstFuel <= 0`, the booster separates, shedding `massFirstStage = (BodyMass * 0.6) * (FirstFuel / TotalFuel)`, and Stage 2 ignites immediately.
* **Inverse-Square Gravity Decay:**
  \[g(y) = g_0 \cdot \left(\frac{R}{R + y}\right)^2\]

* **Exponential Atmospheric Drag:**
  \[F_{\text{drag}} = C_{\text{air}} \cdot e^{-\frac{y}{H}} \cdot v^2\]

* **Fitness & Fuel Efficiency Scoring:**
  * Base score equals the minimum 3D Euclidean distance (`minDistToTarget`) achieved during flight.
  * **Failed Launch / Structural Failure Penalty:** Rockets failing to clear `5.0 m` altitude or exceeding material `GravityLimit` receive severe fitness penalties.
  * **Fuel Conservation Bonus:** Rockets approaching the target receive a score reduction proportional to remaining unburned fuel (`remainingFuel * 2.0 * exp(-minDist / 500)`).

---

## 🏎️ Telemetry Data Layout (14-Parameter Packet)

Data streaming between `simulation` workers and `master` uses pipe-delimited (`|`) ASCII packets upgraded to carry material limits:

```text
Index:  [0]   [1]  [2]    [3]     [4]    [5]    [6]      [7]        [8]          [9]  [10] [11] [12]    [13]
Fields: Pitch|Yaw |Fuel1 |Fuel2  |Burn1 |Burn2 |BodyMass|Efficiency|GravityLimit|XPos|YPos|ZPos|Fitness|TrajectoryCSV
```

* `TrajectoryCSV` contains sampled 3D coordinates (`x1,y1,z1;x2,y2,z2;...`) recorded during flight for rendering on the Pygame 3D radar.

---

## 🏁 Cluster Bootstrapping Sequence

Launch the orchestrator first, spin up as many compute workers as you want, and then connect the Python Mission Control client:

### 1. Start the Cluster Orchestrator
```bash
cd master
go run .
```

### 2. Spin Up Parallel Physics Workers (`1..M` instances)
```bash
cd simulation
go run .
# Open additional terminals and run `go run .` again to scale physics throughput!
```

### 3. Spin Up Genetic Algorithm Workers (`1..N` instances)
```bash
cd genetic
go run .
# Open additional terminals and run `go run .` again to scale evolutionary breeding!
```

### 4. Launch the Python Mission Control GUI
```bash
python visualize.py
```

### 🎮 Controls & Execution
1. Enter your target 3D coordinates (`Target X/Y/Z`), planet code (`Ea`, `Ma`, `Ju`, `Sp`, etc.), population size, generations, material G-limit, and two-stage rocket parameters.
2. Click **🔥 INJECT CONFIG & IGNITE ENGINE** to start distributed evolution.
3. **3D Radar Controls:** Click and drag inside the radar viewport to orbit the 3D camera; press `+` or `-` (when no text field is active) to zoom.
4. **Back-to-Back Launches:** After a mission finishes (or if you close `visualize.py`), your Go workers stay connected — simply launch `python visualize.py` again for the next run!
