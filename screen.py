from __future__ import annotations

from dataclasses import dataclass, field
import math
import random
import socket
import sys
import threading
import time
import zlib

import pygame
from rich.console import Console

console = Console()

HOST = "127.0.0.1"
PORT = 8800

FPS = 30
READ_CHUNK_SIZE = 4096
RECONNECT_DELAY = 0.25
MAX_RENDER_POINTS = 80

BG_SPACE = (8, 10, 18)
PANEL_BG = (16, 18, 26)
CARD_BG = (13, 15, 22)
CHAMPION_CARD_BG = (26, 23, 12)
TEXT_COLOR = (240, 242, 248)
MUTED_COLOR = (155, 165, 215)
LINE_COLOR = (0, 255, 155)
CHAMP_COLOR = (255, 215, 0)
ACCENT_CYAN = (0, 225, 255)
ERROR_COLOR = (255, 85, 85)

TRAJECTORY_PALETTE = [
    (255, 85, 85),
    (80, 255, 130),
    (85, 150, 255),
    (255, 220, 80),
    (225, 90, 255),
    (0, 230, 255),
]

# (code, full_name, gravity_m_s2, orbit_norm, body_color, accent_color, atmo_color, has_rings)
CELESTIAL_BODIES: list[
    tuple[
        str,
        str,
        float,
        float,
        tuple[int, int, int],
        tuple[int, int, int],
        tuple[int, int, int] | None,
        bool,
    ]
] = [
    ("Me", "Mercury", 3.70, 0.20, (138, 132, 126), (98, 92, 88), None, False),
    ("Ve", "Venus", 8.87, 0.32, (218, 178, 105), (176, 132, 62), (245, 205, 130), False),
    ("Ea", "Earth", 9.81, 0.45, (30, 94, 182), (52, 156, 92), (80, 180, 255), False),
    ("Mo", "Moon", 1.62, 0.51, (166, 169, 178), (118, 121, 132), None, False),
    ("Ma", "Mars", 3.71, 0.61, (194, 84, 52), (140, 54, 32), (225, 125, 85), False),
    ("Ju", "Jupiter", 24.79, 0.74, (198, 158, 118), (154, 110, 76), (225, 190, 150), False),
    ("Sa", "Saturn", 10.44, 0.86, (214, 190, 136), (170, 146, 96), (235, 212, 162), True),
    ("Ur", "Uranus", 8.87, 0.94, (125, 205, 222), (84, 164, 184), (150, 225, 240), True),
    ("Ne", "Neptune", 11.15, 1.00, (54, 98, 212), (48, 92, 205), (90, 140, 255), False),
    ("Sp", "Space", 0.00, 0.00, (16, 20, 34), (36, 44, 68), None, False),
]

BODY_BY_CODE = {item[0]: item for item in CELESTIAL_BODIES}
BODY_BY_NAME_LOWER = {item[1].lower(): item[0] for item in CELESTIAL_BODIES}

# (code, name, mass_multiplier, max_g, swatch_color)
MATERIALS: list[tuple[str, str, float, float, tuple[int, int, int]]] = [
    ("PPR", "Paper", 0.30, 4.5, (225, 220, 205)),
    ("WOD", "Wood", 0.20, 12.5, (176, 122, 72)),
    ("ICE", "Pykrete", 0.34, 2.7, (130, 215, 245)),
    ("PLS", "Plastic", 0.40, 5.2, (95, 195, 165)),
    ("FBR", "Fiberglass", 0.70, 33.3, (235, 185, 85)),
    ("CFR", "Carbon", 0.59, 84.3, (95, 105, 125)),
    ("CER", "Ceramic", 0.85, 4.2, (215, 135, 105)),
    ("BER", "Beryllium", 0.68, 24.8, (145, 210, 145)),
    ("ALU", "Aluminum", 1.00, 15.0, (185, 198, 218)),
    ("TTN", "Titanium", 1.64, 19.4, (150, 165, 215)),
    ("STL", "Steel", 2.93, 13.7, (130, 140, 155)),
    ("CPR", "Copper", 3.30, 3.6, (215, 125, 75)),
    ("LED", "Lead", 4.20, 0.5, (95, 95, 115)),
    ("TNG", "Tungsten", 7.15, 4.7, (115, 130, 175)),
    ("RND", "Random", 1.00, -1.0, (225, 110, 225)),
]
MATERIAL_CODES: set[str] = {c for c, _, _, _, _ in MATERIALS}
MATERIAL_G_MAP: dict[str, float] = {c: g for c, _, _, g, _ in MATERIALS}
MATERIAL_BY_CODE = {c: item for c, item in zip(MATERIAL_CODES, MATERIALS)}


def _load_fonts() -> tuple[pygame.font.Font, pygame.font.Font]:
    """Загружает читаемый шрифт без 'квадратиков' вместо цифр/символов."""
    candidates = [
        "DejaVu Sans Mono",
        "Consolas",
        "Liberation Mono",
        "Menlo",
        "Monaco",
        "Courier New",
    ]
    matched = pygame.font.match_font(candidates)
    if matched:
        return pygame.font.Font(matched, 15), pygame.font.Font(matched, 12)
    return pygame.font.Font(None, 18), pygame.font.Font(None, 15)


def normalize_planet_code(raw: str) -> str | None:
    cleaned = raw.strip()
    if not cleaned:
        return None
    titled = cleaned[:1].upper() + cleaned[1:].lower()
    if titled in BODY_BY_CODE:
        return titled
    return BODY_BY_NAME_LOWER.get(cleaned.lower())


def resolve_material(g_limit: float) -> str:
    if g_limit <= 0:
        return "ALU (15.0G)"
    for code, name, _, max_g, _ in MATERIALS:
        if max_g > 0 and abs(g_limit - max_g) < 0.05:
            return f"{code} ({name}) [{g_limit:.1f}G]"
    return f"CUSTOM [{g_limit:.1f}G]"


def _safe_float(val: str, default: float = 0.0) -> float:
    try:
        parsed = float(val)
        return default if (math.isnan(parsed) or math.isinf(parsed)) else parsed
    except (ValueError, TypeError):
        return default


def _safe_int(val: str, default: int = 0) -> int:
    try:
        return int(float(val))
    except (ValueError, TypeError):
        return default


def _make_bar(value: float, width: int = 20) -> str:
    filled = max(1, min(width, int(500.0 / (max(0.0, value) + 1.0))))
    return "#" * filled + "." * (width - filled)


def _subsample_points(
    pts: list[tuple[float, float, float]], max_pts: int = MAX_RENDER_POINTS
) -> list[tuple[float, float, float]]:
    n = len(pts)
    if n <= max_pts:
        return pts
    step = n / max_pts
    sampled = [pts[int(i * step)] for i in range(max_pts - 1)]
    sampled.append(pts[-1])
    return sampled


class CompressedSocket:
    """Потоковый TCP-клиент с raw deflate (-MAX_WBITS) и TCP_NODELAY."""

    def __init__(self, sock: socket.socket) -> None:
        self.sock = sock
        self.sock.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
        self._compressor = zlib.compressobj(level=1, wbits=-zlib.MAX_WBITS)
        self._decompressor = zlib.decompressobj(wbits=-zlib.MAX_WBITS)
        self._buffer = bytearray()

    def send_line(self, text: str) -> None:
        if not text.endswith("\n"):
            text += "\n"
        payload = text.encode("utf-8")
        compressed = self._compressor.compress(payload) + self._compressor.flush(
            zlib.Z_SYNC_FLUSH
        )
        self.sock.sendall(compressed)

    def readline(self) -> str:
        while b"\n" not in self._buffer:
            chunk = self.sock.recv(READ_CHUNK_SIZE)
            if not chunk:
                if self._buffer:
                    line = bytes(self._buffer)
                    self._buffer.clear()
                    return line.decode("utf-8", errors="replace")
                return ""
            decompressed = self._decompressor.decompress(chunk)
            if decompressed:
                self._buffer.extend(decompressed)

        idx = self._buffer.index(b"\n")
        line = bytes(self._buffer[: idx + 1])
        del self._buffer[: idx + 1]
        return line.decode("utf-8", errors="replace")


@dataclass
class Star:
    x_norm: float
    y_norm: float
    size: int
    brightness: int
    tint: tuple[int, int, int]


def generate_starfield(count: int = 220, seed: int = 42) -> list[Star]:
    rng = random.Random(seed)
    tints = [
        (242, 246, 255),
        (210, 226, 255),
        (255, 244, 222),
        (190, 215, 255),
    ]
    stars: list[Star] = []
    for _ in range(count):
        size = 1 if rng.random() < 0.76 else (2 if rng.random() < 0.95 else 3)
        base = rng.randint(125, 255)
        stars.append(
            Star(
                x_norm=rng.random(),
                y_norm=rng.random(),
                size=size,
                brightness=base,
                tint=rng.choice(tints),
            )
        )
    return stars


@dataclass
class Camera3D:
    pitch: float = -0.34
    yaw: float = 0.55
    zoom: float = 1.0
    auto_fit: bool = True
    current_bound: float = 1000.0
    dragging: bool = False
    last_pos: tuple[int, int] = (0, 0)

    def reset(self) -> None:
        self.pitch = -0.34
        self.yaw = 0.55
        self.zoom = 1.0
        self.auto_fit = True

    def adjust_zoom(self, delta: float) -> None:
        self.zoom = max(0.25, min(5.0, self.zoom + delta))
        if abs(delta) > 0:
            self.auto_fit = False

    def drag_to(self, mx: int, my: int) -> None:
        if not self.dragging:
            return
        dx = mx - self.last_pos[0]
        dy = my - self.last_pos[1]
        self.yaw += dx * 0.006
        self.pitch = max(-1.25, min(0.20, self.pitch + dy * 0.006))
        self.last_pos = (mx, my)

    def update_bound(self, desired_bound: float, dt: float, is_space: bool) -> float:
        floor_bound = 2500.0 if is_space else 1000.0
        target = max(floor_bound, desired_bound * 1.18)
        if not self.auto_fit:
            return max(floor_bound, self.current_bound)
        alpha = min(1.0, dt * (3.0 if target > self.current_bound else 1.4))
        self.current_bound += (target - self.current_bound) * alpha
        return self.current_bound

    def surface_drop(self, x: float, z: float, bound: float, is_space: bool) -> float:
        if is_space or bound <= 0.0:
            return 0.0
        r_sq = (x / bound) ** 2 + (z / bound) ** 2
        return -min(bound * 0.12, r_sq * bound * 0.04)

    def project(
        self,
        x: float,
        y: float,
        z: float,
        bound: float,
        radar_w: int,
        top_h: int,
        is_space: bool,
    ) -> tuple[int, int]:
        norm = 1000.0 if (bound <= 0.0 or math.isnan(bound)) else bound
        x = _safe_float(str(x), 0.0)
        y = _safe_float(str(y), 0.0)
        z = _safe_float(str(z), 0.0)

        y_adj = y + self.surface_drop(x, z, norm, is_space)
        span = min(radar_w, top_h) * 0.34
        nx = (x / norm) * span
        nz = (z / norm) * span
        ny = (y_adj / norm) * span

        x1 = nx * math.cos(self.yaw) - nz * math.sin(self.yaw)
        z1 = nx * math.sin(self.yaw) + nz * math.cos(self.yaw)
        y2 = ny * math.cos(self.pitch) - z1 * math.sin(self.pitch)

        center_x = radar_w * 0.50
        center_y = top_h * (0.52 if is_space else 0.72)

        screen_x = int(center_x + x1 * self.zoom)
        screen_y = int(center_y - y2 * self.zoom)
        return screen_x, screen_y


def _default_champion() -> dict[str, object]:
    return {
        "Pitch": "0.00 deg",
        "Yaw": "0.00 deg",
        "Fuel1": "0.0 kg",
        "Fuel2": "0.0 kg",
        "Burn1": "0.0 kg/s",
        "Burn2": "0.0 kg/s",
        "Mass": "0.0 kg",
        "Material": "ALU (15.0G)",
        "MissDistance": "N/A",
        "IsFinal": False,
    }


@dataclass
class MissionState:
    lock: threading.RLock = field(default_factory=threading.RLock)
    running: bool = True
    sleeping: bool = False
    planet_locked: bool = False
    target_pos: tuple[float, float, float] | None = None
    trajectories: dict[int, tuple[tuple[int, int, int], list[tuple[float, float, float]]]] = field(
        default_factory=dict
    )
    incoming_generation: dict[
        int, tuple[tuple[int, int, int], list[tuple[float, float, float]]]
    ] = field(default_factory=dict)
    max_traj_extent: float = 0.0
    max_generations: int = 100
    median_history: list[float] = field(default_factory=list)
    champion: dict[str, object] = field(default_factory=_default_champion)
    status: str = "READY TO INJECT CONFIG"
    pending_payload: str | None = None

    def start_new_run(self, payload: str) -> None:
        with self.lock:
            self.sleeping = False
            self.planet_locked = True
            self.target_pos = None
            self.trajectories.clear()
            self.incoming_generation.clear()
            self.max_traj_extent = 0.0
            self.median_history.clear()
            self.champion = _default_champion()
            self.pending_payload = payload
            self.status = "ENGINE RUNNING"

    def enter_sleep(self, status_msg: str) -> None:
        """Переводит миссию в спокойный режим сна по завершении популяции."""
        with self.lock:
            self.sleeping = True
            self.planet_locked = False
            self.status = status_msg

    def pop_pending_payload(self) -> str | None:
        with self.lock:
            payload = self.pending_payload
            self.pending_payload = None
            return payload

    def set_status(self, msg: str) -> None:
        with self.lock:
            self.status = msg

    def set_target(self, x: float, y: float, z: float) -> None:
        with self.lock:
            self.target_pos = (x, y, z)

    def add_trajectory(self, rocket_id: int, points: list[tuple[float, float, float]]) -> None:
        color = TRAJECTORY_PALETTE[(rocket_id - 1) % len(TRAJECTORY_PALETTE)]
        with self.lock:
            self.incoming_generation[rocket_id] = (color, points)

    def commit_generation(self) -> None:
        with self.lock:
            self.trajectories = dict(self.incoming_generation)
            self.incoming_generation.clear()
            extent = 0.0
            for _, (_, pts) in self.trajectories.items():
                for px, py, pz in pts:
                    m = max(abs(px), abs(py), abs(pz))
                    if m > extent:
                        extent = m
            self.max_traj_extent = extent

    def set_max_generations(self, gens: int) -> None:
        if gens > 0:
            with self.lock:
                self.max_generations = gens

    def record_median(self, value: float) -> int:
        with self.lock:
            self.median_history.append(value)
            return len(self.median_history)

    def update_champion(self, parts: list[str]) -> bool:
        if len(parts) < 12:
            return False
        g_limit = _safe_float(parts[8], 15.0) if len(parts) > 12 else _safe_float(parts[7], 15.0)
        is_final = parts[0] == "CHAMPION"
        miss_raw = parts[12] if len(parts) > 12 else parts[11]
        with self.lock:
            self.champion = {
                "Pitch": f"{_safe_float(parts[1]):.2f} deg",
                "Yaw": f"{_safe_float(parts[2]):.2f} deg",
                "Fuel1": f"{_safe_float(parts[3]):.1f} kg",
                "Fuel2": f"{_safe_float(parts[4]):.1f} kg",
                "Burn1": f"{_safe_float(parts[5]):.1f} kg/s",
                "Burn2": f"{_safe_float(parts[6]):.1f} kg/s",
                "Mass": f"{_safe_float(parts[7]):.1f} kg",
                "Material": resolve_material(g_limit),
                "MissDistance": f"{_safe_float(miss_raw):.2f} m",
                "IsFinal": is_final,
            }
            if is_final:
                self.sleeping = True
                self.planet_locked = False
                self.status = "SLEEPING (CHAMPION HIT)"
        return is_final

    def snapshot(self) -> dict[str, object]:
        with self.lock:
            return {
                "running": self.running,
                "sleeping": self.sleeping,
                "planet_locked": self.planet_locked,
                "target_pos": self.target_pos,
                "trajectories": dict(self.trajectories),
                "max_traj_extent": self.max_traj_extent,
                "medians": list(self.median_history),
                "max_generations": self.max_generations,
                "champion": dict(self.champion),
                "status": self.status,
            }


def _parse_trajectory_csv(csv_str: str) -> list[tuple[float, float, float]]:
    points: list[tuple[float, float, float]] = []
    for raw_pt in csv_str.split(";"):
        if "," not in raw_pt:
            continue
        coords = raw_pt.split(",")
        try:
            x = float(coords[0])
            y = float(coords[1])
            z = float(coords[2]) if len(coords) > 2 else 0.0
            if all(math.isfinite(v) for v in (x, y, z)):
                points.append((x, y, z))
        except (ValueError, IndexError):
            continue
    return points


def _connect_and_handshake(role_header: str) -> tuple[socket.socket, CompressedSocket]:
    sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    sock.settimeout(5.0)
    sock.connect((HOST, PORT))
    sock.settimeout(None)
    sock.sendall(f"{role_header}\n".encode("utf-8"))
    return sock, CompressedSocket(sock)


def radar_worker(state: MissionState) -> None:
    while state.running:
        snap = state.snapshot()
        if bool(snap["sleeping"]):
            time.sleep(0.15)
            continue
        sock: socket.socket | None = None
        try:
            sock, cs = _connect_and_handshake("I|AM|VISUALIZATION")
            while state.running and not bool(state.snapshot()["sleeping"]):
                line = cs.readline()
                if not line:
                    break
                line = line.strip()
                if not line:
                    continue
                if line == "FINISHWORKING":
                    champ = state.snapshot()["champion"]  # type: ignore[index]
                    is_hit = bool(champ["IsFinal"])  # type: ignore[index]
                    msg = "SLEEPING (CHAMPION HIT)" if is_hit else "SLEEPING (NO HIT)"
                    state.enter_sleep(msg)
                    break
                if line.startswith("TARGET|"):
                    parts = line.split("|")
                    if len(parts) >= 3:
                        tx = _safe_float(parts[1])
                        ty = _safe_float(parts[2])
                        tz = _safe_float(parts[3]) if len(parts) > 3 else 0.0
                        state.set_target(tx, ty, tz)
                elif line.startswith("ROCKET_ID|"):
                    parts = line.split("|", 2)
                    if len(parts) == 3:
                        try:
                            rocket_id = int(parts[1])
                        except ValueError:
                            continue
                        pts = _parse_trajectory_csv(parts[2])
                        if pts:
                            state.add_trajectory(rocket_id, pts)
                elif line == "END_OF_GENERATION":
                    state.commit_generation()
                    cs.send_line("NEXT_GEN_READY")
        except OSError:
            time.sleep(RECONNECT_DELAY)
        except Exception as exc:
            console.print(f"[red][RADAR ERROR][/red] {exc}")
            time.sleep(RECONNECT_DELAY)
        finally:
            if sock is not None:
                try:
                    sock.close()
                except OSError:
                    pass


def printer_worker(state: MissionState) -> None:
    while state.running:
        snap = state.snapshot()
        if bool(snap["sleeping"]):
            time.sleep(0.15)
            continue
        sock: socket.socket | None = None
        try:
            sock, cs = _connect_and_handshake("I|AM|PRINTER")
            while state.running and not bool(state.snapshot()["sleeping"]):
                line = cs.readline()
                if not line:
                    break
                line = line.strip()
                if not line or "|" not in line:
                    continue
                parts = line.split("|")
                cmd = parts[0]
                if cmd == "CHARACTERISTICS" and len(parts) >= 2:
                    state.set_max_generations(_safe_int(parts[1], 100))
                elif cmd == "MEDIAN" and len(parts) >= 2:
                    med_val = _safe_float(parts[1])
                    gen_idx = state.record_median(med_val)
                    bar = _make_bar(med_val, 20)
                    console.print(f"Gen {gen_idx:>3}: Median {med_val:8.2f} [{bar}]")
                elif cmd in ("GENERATION_CHAMPION", "CHAMPION"):
                    state.update_champion(parts)
        except OSError:
            time.sleep(RECONNECT_DELAY)
        except Exception as exc:
            console.print(f"[red][PRINTER ERROR][/red] {exc}")
            time.sleep(RECONNECT_DELAY)
        finally:
            if sock is not None:
                try:
                    sock.close()
                except OSError:
                    pass


def parser_worker(state: MissionState) -> None:
    while state.running:
        payload = state.pop_pending_payload()
        if payload is not None:
            sock: socket.socket | None = None
            try:
                sock, cs = _connect_and_handshake("I|AM|PARSER")
                cs.send_line(payload)
                state.set_status("ENGINE RUNNING")
            except Exception as exc:
                state.enter_sleep(f"SLEEPING (ERR: {exc})")
            finally:
                if sock is not None:
                    try:
                        sock.close()
                    except OSError:
                        pass
        else:
            time.sleep(0.05)


def build_injection_payload(fields: dict[str, str]) -> tuple[str, int, int]:
    planet_code = normalize_planet_code(fields["Planet"])
    if planet_code is None:
        raise ValueError("Unknown planet! Use Mercury..Space or Me..Sp")

    mat_code = fields["Material"].strip().upper()
    if mat_code not in MATERIAL_CODES:
        raise ValueError("Unknown material! Use ICE, PPR, WOD, CFR, ALU, RND...")

    tgt_x = int(fields["Target X"])
    tgt_y = int(fields["Target Y"])
    tgt_z = int(fields["Target Z"])
    pop_size = int(fields["PopSize"])
    gens_count = int(fields["Gens"])

    if (planet_code != "Sp" and tgt_y < 0) or pop_size <= 0 or gens_count <= 0:
        raise ValueError("Height (>=0), size, and generations must be positive!")

    pitch_val = float(fields["Pitch"])
    yaw_val = float(fields["Yaw"])
    fuel1_val = float(fields["Fuel 1"])
    fuel2_val = float(fields["Fuel 2"])
    burn1_val = float(fields["Burn 1"])
    burn2_val = float(fields["Burn 2"])
    mass_val = float(fields["BodyMass"])

    if (
        fuel1_val < 0
        or fuel2_val < 0
        or burn1_val <= 0
        or burn2_val <= 0
        or mass_val <= 0
    ):
        raise ValueError("Mass, fuel, and burn rates must be positive!")

    _, _, g_current, _, _, _, _, _ = BODY_BY_CODE[planet_code]
    start_g_limit = MATERIAL_G_MAP[mat_code]
    total_mass = mass_val + fuel1_val + fuel2_val
    raw_eff = (total_mass * g_current / burn1_val) * 1.5 if g_current > 0 else 1500.0
    calc_eff = max(500.0, min(2500.0, raw_eff))

    line1 = f"{planet_code}|{tgt_x}|{tgt_y}|{tgt_z}\n"
    line2 = (
        f"{pitch_val}|{yaw_val}|{fuel1_val}|{fuel2_val}|"
        f"{burn1_val}|{burn2_val}|{mass_val:.2f}|{calc_eff:.2f}|{start_g_limit}\n"
    )
    line3 = f"{pop_size}|{gens_count}\n"

    p_idx = next(i for i, b in enumerate(CELESTIAL_BODIES) if b[0] == planet_code)
    m_idx = next(i for i, m in enumerate(MATERIALS) if m[0] == mat_code)
    return line1 + line2 + line3, p_idx, m_idx


class BackdropCache:
    """Кэширует звёзды, солнце, луну рядом с землёй, поверхность планеты и кольца."""

    def __init__(self, stars: list[Star]) -> None:
        self._stars = stars
        self._key: tuple[str, int, int] | None = None
        self._surface: pygame.Surface | None = None

    def get_surface(
        self,
        body_code: str,
        body_col: tuple[int, int, int],
        accent_col: tuple[int, int, int],
        atmo_col: tuple[int, int, int] | None,
        has_rings: bool,
        radar_w: int,
        top_h: int,
    ) -> pygame.Surface:
        key = (body_code, radar_w, top_h)
        if self._key == key and self._surface is not None:
            return self._surface

        surf = pygame.Surface((radar_w, top_h))
        surf.fill(BG_SPACE)
        is_space = body_code == "Sp"

        max_star_y = top_h if is_space else int(top_h * 0.78)
        for st in self._stars:
            sx = int(st.x_norm * (radar_w - 1))
            sy = int(st.y_norm * max(1, max_star_y - 1))
            factor = (1.15 if is_space else 0.85) * (st.brightness / 255.0)
            col = (
                min(255, int(st.tint[0] * factor)),
                min(255, int(st.tint[1] * factor)),
                min(255, int(st.tint[2] * factor)),
            )
            if st.size == 1:
                surf.set_at((sx, sy), col)
            else:
                pygame.draw.circle(surf, col, (sx, sy), st.size // 2 + 1)

        if is_space:
            self._key = key
            self._surface = surf
            return surf

        sun_x = radar_w - 105
        sun_y = 84
        halo = pygame.Surface((140, 140), pygame.SRCALPHA)
        pygame.draw.circle(halo, (255, 195, 70, 20), (70, 70), 62)
        pygame.draw.circle(halo, (255, 215, 105, 36), (70, 70), 40)
        surf.blit(halo, (sun_x - 70, sun_y - 70))
        pygame.draw.circle(surf, (255, 224, 130), (sun_x, sun_y), 17)
        pygame.draw.circle(surf, (255, 248, 210), (sun_x - 4, sun_y - 4), 8)

        if body_code == "Ea":
            moon_x = int(radar_w * 0.24)
            moon_y = int(top_h * 0.22)
            pygame.draw.circle(surf, (176, 180, 190), (moon_x, moon_y), 15)
            pygame.draw.circle(surf, (124, 128, 140), (moon_x - 4, moon_y - 3), 4)
            pygame.draw.circle(surf, (116, 120, 132), (moon_x + 4, moon_y + 4), 3)
        elif body_code == "Mo":
            earth_x = int(radar_w * 0.23)
            earth_y = int(top_h * 0.21)
            pygame.draw.circle(surf, (34, 102, 190), (earth_x, earth_y), 18)
            pygame.draw.circle(surf, (58, 162, 96), (earth_x - 4, earth_y - 2), 6)
            pygame.draw.circle(surf, (64, 152, 92), (earth_x + 4, earth_y + 4), 4)

        horizon_y = int(top_h * 0.74)
        p_radius = max(radar_w, top_h) * 1.38
        cx = radar_w // 2
        cy = int(horizon_y + p_radius)

        if atmo_col is not None:
            atmo_surf = pygame.Surface((radar_w, 80), pygame.SRCALPHA)
            for layer_i in range(4):
                alpha = max(8, 32 - layer_i * 7)
                pygame.draw.ellipse(
                    atmo_surf,
                    (atmo_col[0], atmo_col[1], atmo_col[2], alpha),
                    (-90, 44 - layer_i * 10, radar_w + 180, 110),
                )
            surf.blit(atmo_surf, (0, horizon_y - 44))

        planet_layer = pygame.Surface((radar_w, top_h - horizon_y), pygame.SRCALPHA)
        local_cy = cy - horizon_y
        pygame.draw.circle(planet_layer, (*body_col, 248), (cx, local_cy), int(p_radius))
        pygame.draw.circle(planet_layer, (*accent_col, 175), (cx, local_cy), int(p_radius), 5)

        if has_rings:
            ring_layer = pygame.Surface((radar_w, top_h), pygame.SRCALPHA)
            ring_cx = radar_w // 2
            ring_cy = horizon_y + 18
            ring_specs = [
                (235, 44, (228, 204, 152, 85), 7),
                (205, 38, (245, 224, 175, 120), 6),
                (174, 32, (190, 166, 120, 75), 5),
            ]
            for rw, rh, r_col, r_width in ring_specs:
                rect_ring = pygame.Rect(ring_cx - rw, ring_cy - rh, rw * 2, rh * 2)
                pygame.draw.arc(ring_layer, r_col, rect_ring, math.radians(12), math.radians(168), r_width)
                pygame.draw.arc(ring_layer, r_col, rect_ring, math.radians(192), math.radians(348), r_width)
            surf.blit(ring_layer, (0, 0))

        surf.blit(planet_layer, (0, horizon_y))

        self._key = key
        self._surface = surf
        return surf


def _draw_median_panel(
    surface: pygame.Surface,
    medians: list[float],
    cur_max_gens: int,
    radar_w: int,
    width: int,
    top_h: int,
    font: pygame.font.Font,
    small_font: pygame.font.Font,
) -> None:
    """Полностью перерисовывает правый верхний график медианы без артефактов."""
    panel_rect = pygame.Rect(radar_w, 0, max(10, width - radar_w), top_h)
    pygame.draw.rect(surface, BG_SPACE, panel_rect)
    pygame.draw.line(surface, (35, 42, 62), (radar_w, 0), (radar_w, top_h), 2)

    chart_start_x = radar_w + 55
    chart_end_x = width - 35
    plot_top = 86
    plot_bottom = top_h - 52
    plot_h = max(20, plot_bottom - plot_top)
    chart_draw_w = max(20, chart_end_x - chart_start_x)

    grid_col = (26, 32, 48)
    for gx in range(chart_start_x, chart_end_x + 1, 90):
        pygame.draw.line(surface, grid_col, (gx, plot_top), (gx, plot_bottom), 1)
    for gy_i in range(5):
        gy = plot_top + int((plot_h / 4.0) * gy_i)
        pygame.draw.line(surface, grid_col, (chart_start_x, gy), (chart_end_x, gy), 1)

    pygame.draw.line(surface, TEXT_COLOR, (chart_start_x, plot_bottom), (chart_end_x, plot_bottom), 2)
    pygame.draw.line(surface, TEXT_COLOR, (chart_start_x, plot_top), (chart_start_x, plot_bottom), 2)

    surface.blit(
        font.render("FITNESS TREND (MEDIAN CONVERGENCE)", True, CHAMP_COLOR),
        (radar_w + 20, 20),
    )

    if not medians:
        surface.blit(
            small_font.render("SCALE: waiting for data...", True, MUTED_COLOR),
            (radar_w + 20, 50),
        )
        return

    mn_val = min(medians)
    mx_val = max(medians)
    span = mx_val - mn_val
    if span < 1e-6:
        span = max(1.0, abs(mx_val) * 0.1)

    scale_text = f"SCALE: {mn_val:.1f} .. {mx_val:.1f} m"
    scale_surf = small_font.render(scale_text, True, TEXT_COLOR)
    scale_bg = pygame.Rect(radar_w + 18, 46, scale_surf.get_width() + 12, scale_surf.get_height() + 6)
    pygame.draw.rect(surface, (18, 24, 38), scale_bg, border_radius=4)
    pygame.draw.rect(surface, ACCENT_CYAN, scale_bg, 1, border_radius=4)
    surface.blit(scale_surf, (scale_bg.x + 6, scale_bg.y + 3))

    if len(medians) >= 2:
        denom = max(1, max(cur_max_gens, len(medians)) - 1)
        pts: list[tuple[int, int]] = []
        for idx, val in enumerate(medians):
            px = chart_start_x + int((idx / denom) * chart_draw_w)
            norm_y = (val - mn_val) / span
            py = plot_bottom - int(norm_y * plot_h)
            pts.append((px, py))

        if len(pts) >= 2:
            pygame.draw.lines(surface, LINE_COLOR, False, pts, 2)
            for px, py in pts[:: max(1, len(pts) // 20)]:
                pygame.draw.circle(surface, ACCENT_CYAN, (px, py), 2)
            pygame.draw.circle(surface, CHAMP_COLOR, pts[-1], 4)


def draw_space_popup_widget(
    surface: pygame.Surface,
    rect: pygame.Rect,
    selected_code: str,
    planet_locked: bool,
    popup_open: bool,
    small_font: pygame.font.Font,
    mx: int,
    my: int,
    clicked: bool,
) -> tuple[str | None, bool, pygame.Rect]:
    """Компактная кнопка 'Space' в радаре; при нажатии открывает всплывающее табло выбора."""
    btn_w, btn_h = 112, 30
    space_btn = pygame.Rect(rect.right - btn_w - 14, rect.top + 14, btn_w, btn_h)
    is_space_active = selected_code == "Sp" or popup_open

    btn_fill = (42, 78, 132) if is_space_active else (18, 24, 40)
    btn_border = CHAMP_COLOR if selected_code == "Sp" else (ACCENT_CYAN if popup_open else (95, 115, 160))
    pygame.draw.rect(surface, btn_fill, space_btn, border_radius=6)
    pygame.draw.rect(surface, btn_border, space_btn, 1, border_radius=6)

    label = "Space [OPEN]" if popup_open else ("Space [ON]" if selected_code == "Sp" else "Space")
    lbl_surf = small_font.render(label, True, TEXT_COLOR)
    surface.blit(
        lbl_surf,
        (space_btn.x + (space_btn.width - lbl_surf.get_width()) // 2, space_btn.y + (space_btn.height - lbl_surf.get_height()) // 2),
    )

    next_popup_open = popup_open
    picked_code: str | None = None

    if space_btn.collidepoint(mx, my) and clicked:
        next_popup_open = not popup_open

    if not next_popup_open:
        return None, False, space_btn

    box_w, box_h = 250, 142
    box = pygame.Rect(rect.right - box_w - 14, space_btn.bottom + 8, box_w, box_h)

    panel = pygame.Surface((box.width, box.height), pygame.SRCALPHA)
    pygame.draw.rect(panel, (14, 18, 32, 232), (0, 0, box.width, box.height), border_radius=8)
    border_col = (155, 120, 45, 240) if planet_locked else (75, 110, 165, 240)
    pygame.draw.rect(panel, border_col, (0, 0, box.width, box.height), 1, border_radius=8)
    surface.blit(panel, box.topleft)

    header_txt = "SOLAR SYSTEM (LOCKED)" if planet_locked else "SOLAR SYSTEM (PICK BODY)"
    header_col = CHAMP_COLOR if planet_locked else ACCENT_CYAN
    surface.blit(small_font.render(header_txt, True, header_col), (box.x + 10, box.y + 7))

    sun_pos = (box.x + 26, box.y + box.height // 2 + 6)
    pygame.draw.circle(surface, (255, 205, 70), sun_pos, 7)

    max_orbit_px = box.width - sun_pos[0] - 28
    non_space = [b for b in CELESTIAL_BODIES if b[0] != "Sp"]
    earth_screen: tuple[int, int] | None = None

    for idx, (code, b_name, _, orbit_norm, b_col, _, _, _) in enumerate(non_space):
        if code == "Mo" and earth_screen is not None:
            ox = earth_screen[0] + 10
            oy = earth_screen[1] - 9
            r_dot = 3 if code != selected_code else 4
        else:
            ox = sun_pos[0] + int(orbit_norm * max_orbit_px)
            oy = sun_pos[1] + int(math.sin(idx * 1.15) * 26)
            r_dot = 5 if code == selected_code else 3
            if code == "Ea":
                earth_screen = (ox, oy)

        pygame.draw.circle(surface, b_col, (ox, oy), r_dot)
        if code == selected_code:
            pygame.draw.circle(surface, CHAMP_COLOR, (ox, oy), r_dot + 3, 1)

        hb = pygame.Rect(ox - 7, oy - 7, 14, 14)
        if hb.collidepoint(mx, my):
            surface.blit(small_font.render(b_name, True, TEXT_COLOR), (ox - 12, oy - 18))
            if clicked and not planet_locked:
                picked_code = code

    sp_btn = pygame.Rect(box.right - 74, box.bottom - 28, 64, 20)
    sp_active = selected_code == "Sp"
    pygame.draw.rect(
        surface,
        (45, 75, 125) if sp_active else (26, 32, 48),
        sp_btn,
        border_radius=4,
    )
    pygame.draw.rect(
        surface,
        CHAMP_COLOR if sp_active else (90, 105, 140),
        sp_btn,
        1,
        border_radius=4,
    )
    surface.blit(small_font.render("Space *", True, TEXT_COLOR), (sp_btn.x + 8, sp_btn.y + 4))
    if sp_btn.collidepoint(mx, my) and clicked and not planet_locked:
        picked_code = "Sp"

    return picked_code, next_popup_open, space_btn


def draw_material_cards_popup(
    surface: pygame.Surface,
    anchor_rect: pygame.Rect,
    selected_code: str,
    small_font: pygame.font.Font,
    mx: int,
    my: int,
    clicked: bool,
) -> tuple[str | None, bool]:
    """Вариация 1: Всплывающая сетка карточек материалов с множителем массы и G-лимитом."""
    cols = 3
    rows = (len(MATERIALS) + cols - 1) // cols
    card_w, card_h = 118, 34
    pad = 6
    pop_w = cols * card_w + (cols + 1) * pad
    pop_h = rows * card_h + (rows + 1) * pad + 26

    pop_x = min(surface.get_width() - pop_w - 12, max(12, anchor_rect.x))
    pop_y = max(12, anchor_rect.y - pop_h - 6)
    pop_rect = pygame.Rect(pop_x, pop_y, pop_w, pop_h)

    pygame.draw.rect(surface, (15, 19, 32), pop_rect, border_radius=8)
    pygame.draw.rect(surface, ACCENT_CYAN, pop_rect, 1, border_radius=8)
    surface.blit(
        small_font.render("MATERIAL CARDS (CLICK TO PICK)", True, CHAMP_COLOR),
        (pop_rect.x + 10, pop_rect.y + 6),
    )

    picked: str | None = None
    for idx, (m_code, m_name, m_mult, m_g, m_col) in enumerate(MATERIALS):
        c = idx % cols
        r = idx // cols
        cx = pop_rect.x + pad + c * (card_w + pad)
        cy = pop_rect.y + 24 + pad + r * (card_h + pad)
        crect = pygame.Rect(cx, cy, card_w, card_h)
        is_sel = m_code == selected_code
        hover = crect.collidepoint(mx, my)

        pygame.draw.rect(
            surface,
            (34, 42, 64) if (is_sel or hover) else (22, 27, 42),
            crect,
            border_radius=5,
        )
        pygame.draw.rect(
            surface,
            CHAMP_COLOR if is_sel else (ACCENT_CYAN if hover else (65, 75, 100)),
            crect,
            1,
            border_radius=5,
        )
        pygame.draw.rect(surface, m_col, (crect.x + 5, crect.y + 6, 6, card_h - 12), border_radius=2)
        g_label = "RND" if m_g < 0 else f"{m_g:.1f}G"
        surface.blit(
            small_font.render(f"{m_code} {m_name}", True, TEXT_COLOR),
            (crect.x + 16, crect.y + 4),
        )
        surface.blit(
            small_font.render(f"x{m_mult:.2f} | {g_label}", True, MUTED_COLOR),
            (crect.x + 16, crect.y + 18),
        )

        if hover and clicked:
            picked = m_code

    return picked, False


def run_mission_control() -> None:
    pygame.init()
    pygame.font.init()

    info = pygame.display.Info()
    width = max(1220, info.current_w)
    height = max(760, info.current_h)
    fullscreen = False
    screen = pygame.display.set_mode((width, height), pygame.RESIZABLE)
    pygame.display.set_caption("Core Global 3D Mission Control [Cards]")

    clock = pygame.time.Clock()
    font, small_font = _load_fonts()

    state = MissionState()
    camera = Camera3D()
    backdrop = BackdropCache(generate_starfield(count=220, seed=42))

    body_idx = 2  # Earth
    material_idx = 8  # ALU
    space_popup_open = False
    material_popup_open = False
    active_field: str | None = None
    field_rects: dict[str, pygame.Rect] = {}

    input_fields: dict[str, str] = {
        "Planet": CELESTIAL_BODIES[body_idx][1],
        "Material": MATERIALS[material_idx][0],
        "Target X": "500000",
        "Target Y": "500000",
        "Target Z": "500000",
        "PopSize": "100",
        "Gens": "100",
        "Pitch": "55.0",
        "Yaw": "35.0",
        "Fuel 1": "30.0",
        "Fuel 2": "15.0",
        "Burn 1": "5.0",
        "Burn 2": "3.5",
        "BodyMass": "15.0",
    }

    workers = [
        threading.Thread(target=radar_worker, args=(state,), daemon=True),
        threading.Thread(target=printer_worker, args=(state,), daemon=True),
        threading.Thread(target=parser_worker, args=(state,), daemon=True),
    ]
    for t in workers:
        t.start()

    try:
        while state.running:
            dt = clock.tick(FPS) / 1000.0

            top_h = int(height * 0.70)
            radar_w = width // 2
            bottom_y = top_h
            bottom_h = height - top_h
            zone_w = width // 3
            launch_btn_rect = pygame.Rect(20, height - 55, zone_w - 40, 38)

            mx, my = pygame.mouse.get_pos()
            left_click = False

            snap_before = state.snapshot()
            is_locked_now = bool(snap_before["planet_locked"])

            for event in pygame.event.get():
                if event.type == pygame.QUIT:
                    state.running = False
                elif event.type == pygame.VIDEORESIZE and not fullscreen:
                    width = max(1060, event.w)
                    height = max(700, event.h)
                    screen = pygame.display.set_mode((width, height), pygame.RESIZABLE)
                elif event.type == pygame.KEYDOWN:
                    if event.key == pygame.K_ESCAPE:
                        if material_popup_open:
                            material_popup_open = False
                        elif space_popup_open:
                            space_popup_open = False
                        else:
                            state.running = False
                    elif event.key == pygame.K_F11:
                        fullscreen = not fullscreen
                        flags = pygame.FULLSCREEN if fullscreen else pygame.RESIZABLE
                        screen = pygame.display.set_mode((width, height), flags)
                    elif event.key == pygame.K_r and active_field is None:
                        camera.reset()
                    elif event.key in (pygame.K_LEFT, pygame.K_RIGHT) and active_field == "Material":
                        step = -1 if event.key == pygame.K_LEFT else 1
                        material_idx = (material_idx + step) % len(MATERIALS)
                        input_fields["Material"] = MATERIALS[material_idx][0]
                    elif (
                        event.key in (pygame.K_LEFT, pygame.K_RIGHT)
                        and active_field in (None, "Planet")
                        and not is_locked_now
                    ):
                        step = -1 if event.key == pygame.K_LEFT else 1
                        body_idx = (body_idx + step) % len(CELESTIAL_BODIES)
                        input_fields["Planet"] = CELESTIAL_BODIES[body_idx][1]
                    elif event.key in (pygame.K_EQUALS, pygame.K_KP_PLUS) and active_field is None:
                        camera.adjust_zoom(0.1)
                    elif event.key in (pygame.K_MINUS, pygame.K_KP_MINUS) and active_field is None:
                        camera.adjust_zoom(-0.1)
                    elif active_field is not None:
                        if event.key == pygame.K_BACKSPACE:
                            input_fields[active_field] = input_fields[active_field][:-1]
                        elif event.key == pygame.K_RETURN:
                            if active_field == "Planet":
                                code = normalize_planet_code(input_fields["Planet"])
                                if code:
                                    body_idx = next(i for i, b in enumerate(CELESTIAL_BODIES) if b[0] == code)
                                    input_fields["Planet"] = CELESTIAL_BODIES[body_idx][1]
                            active_field = None
                        elif len(input_fields[active_field]) < 14:
                            if active_field == "Material" and event.unicode.isalpha():
                                input_fields[active_field] += event.unicode.upper()
                            elif active_field == "Planet" and not is_locked_now and event.unicode.isalpha():
                                input_fields[active_field] += event.unicode
                            elif active_field not in ("Planet", "Material") and event.unicode in "0123456789.-":
                                input_fields[active_field] += event.unicode
                elif event.type == pygame.MOUSEWHEEL:
                    if my < top_h and mx < radar_w:
                        camera.adjust_zoom(event.y * 0.1)
                elif event.type == pygame.MOUSEBUTTONDOWN and event.button == 1:
                    left_click = True
                    prev_active = active_field
                    active_field = None
                    clicked_mat_field = False
                    for name, rect in field_rects.items():
                        if name == "Planet" and is_locked_now:
                            continue
                        if rect.collidepoint(mx, my):
                            active_field = name
                            if name == "Material":
                                clicked_mat_field = True
                                material_popup_open = not material_popup_open
                            break

                    if not clicked_mat_field and material_popup_open:
                        # Проверим клик внутри всплывающего окна карточек ниже при отрисовке
                        pass

                    if prev_active == "Planet" and active_field != "Planet":
                        code = normalize_planet_code(input_fields["Planet"])
                        if code:
                            body_idx = next(i for i, b in enumerate(CELESTIAL_BODIES) if b[0] == code)
                            input_fields["Planet"] = CELESTIAL_BODIES[body_idx][1]

                    if launch_btn_rect.collidepoint(mx, my):
                        material_popup_open = False
                        try:
                            payload, p_idx, m_idx = build_injection_payload(input_fields)
                            body_idx = p_idx
                            material_idx = m_idx
                            input_fields["Planet"] = CELESTIAL_BODIES[body_idx][1]
                            input_fields["Material"] = MATERIALS[material_idx][0]
                            camera.auto_fit = True
                            state.start_new_run(payload)
                        except ValueError as exc:
                            state.set_status(f"INPUT ERROR: {exc}")

                    if my < top_h and mx < radar_w:
                        camera.dragging = True
                        camera.last_pos = (mx, my)
                elif event.type == pygame.MOUSEBUTTONUP and event.button == 1:
                    camera.dragging = False
                elif event.type == pygame.MOUSEMOTION:
                    camera.drag_to(mx, my)

            snap = state.snapshot()
            is_sleeping = bool(snap["sleeping"])
            planet_locked = bool(snap["planet_locked"])
            target_pos: tuple[float, float, float] | None = snap["target_pos"]  # type: ignore[assignment]
            trajectories: dict[int, tuple[tuple[int, int, int], list[tuple[float, float, float]]]] = snap["trajectories"]  # type: ignore[assignment]
            max_traj_extent = float(snap["max_traj_extent"])  # type: ignore[arg-type]
            medians: list[float] = snap["medians"]  # type: ignore[assignment]
            cur_max_gens: int = snap["max_generations"]  # type: ignore[assignment]
            champion: dict[str, object] = snap["champion"]  # type: ignore[assignment]
            cur_status: str = snap["status"]  # type: ignore[assignment]

            body_code, body_name, body_grav, _, body_col, accent_col, atmo_col, has_rings = (
                CELESTIAL_BODIES[body_idx]
            )
            is_space = body_code == "Sp"

            desired_bound = max(
                1000.0,
                max_traj_extent,
                abs(_safe_float(input_fields["Target X"], 0.0)),
                abs(_safe_float(input_fields["Target Y"], 0.0)),
                abs(_safe_float(input_fields["Target Z"], 0.0)),
            )
            if target_pos is not None:
                desired_bound = max(
                    desired_bound,
                    abs(target_pos[0]),
                    abs(target_pos[1]),
                    abs(target_pos[2]),
                )

            active_bound = camera.update_bound(desired_bound, dt, is_space)

            radar_rect = pygame.Rect(0, 0, radar_w, top_h)
            screen.set_clip(radar_rect)

            cached_bg = backdrop.get_surface(
                body_code=body_code,
                body_col=body_col,
                accent_col=accent_col,
                atmo_col=atmo_col,
                has_rings=has_rings,
                radar_w=radar_w,
                top_h=top_h,
            )
            screen.blit(cached_bg, (0, 0))

            if not is_space:
                grid_steps = 5
                grid_line_col = (135, 195, 235) if body_code == "Ne" else (
                    min(230, max(85, accent_col[0] + 55)),
                    min(230, max(95, accent_col[1] + 65)),
                    min(240, max(110, accent_col[2] + 75)),
                )
                for i in range(grid_steps + 1):
                    pos = (active_bound / grid_steps) * i
                    pygame.draw.line(
                        screen,
                        grid_line_col,
                        camera.project(0.0, 0.0, pos, active_bound, radar_w, top_h, False),
                        camera.project(active_bound, 0.0, pos, active_bound, radar_w, top_h, False),
                        1,
                    )
                    pygame.draw.line(
                        screen,
                        grid_line_col,
                        camera.project(pos, 0.0, 0.0, active_bound, radar_w, top_h, False),
                        camera.project(pos, 0.0, active_bound, active_bound, radar_w, top_h, False),
                        1,
                    )

            ox, oy = camera.project(0.0, 0.0, 0.0, active_bound, radar_w, top_h, is_space)
            ax_x, ay_x = camera.project(active_bound * 1.1, 0.0, 0.0, active_bound, radar_w, top_h, is_space)
            ax_y, ay_y = camera.project(0.0, active_bound * 1.1, 0.0, active_bound, radar_w, top_h, is_space)
            ax_z, ay_z = camera.project(0.0, 0.0, active_bound * 1.1, active_bound, radar_w, top_h, is_space)

            pygame.draw.line(screen, (215, 70, 70), (ox, oy), (ax_x, ay_x), 2)
            pygame.draw.line(screen, (70, 215, 110), (ox, oy), (ax_y, ay_y), 2)
            pygame.draw.line(screen, (75, 130, 245), (ox, oy), (ax_z, ay_z), 2)
            pygame.draw.circle(screen, (255, 255, 255), (ox, oy), 4)
            if not is_space:
                pygame.draw.circle(screen, CHAMP_COLOR, (ox, oy), 9, 1)

            screen.blit(font.render("X", True, (230, 90, 90)), (ax_x + 4, ay_x - 8))
            screen.blit(font.render("Y (ALT)", True, (90, 230, 120)), (ax_y + 4, ay_y - 8))
            screen.blit(font.render("Z", True, (90, 145, 255)), (ax_z + 4, ay_z - 8))

            if target_pos is not None:
                tx, ty = camera.project(
                    target_pos[0], target_pos[1], target_pos[2], active_bound, radar_w, top_h, is_space
                )
                if not is_space:
                    tx_g, ty_g = camera.project(
                        target_pos[0], 0.0, target_pos[2], active_bound, radar_w, top_h, False
                    )
                    pygame.draw.line(screen, (190, 65, 65), (tx_g, ty_g), (tx, ty), 1)
                    pygame.draw.circle(screen, (190, 65, 65), (tx_g, ty_g), 3)

                pygame.draw.circle(screen, (255, 65, 65), (tx, ty), 8, 2)
                pygame.draw.circle(screen, (255, 255, 255), (tx, ty), 2)
                screen.blit(font.render("TARGET", True, ERROR_COLOR), (tx + 10, ty - 8))

            leader_pts: list[tuple[int, int]] | None = None
            for r_id, (color, pts) in trajectories.items():
                if len(pts) < 2:
                    continue
                sampled = _subsample_points(pts, MAX_RENDER_POINTS)
                s_pts = [
                    camera.project(px, py, pz, active_bound, radar_w, top_h, is_space)
                    for px, py, pz in sampled
                ]
                if len(s_pts) < 2:
                    continue
                if r_id == 1:
                    leader_pts = s_pts
                else:
                    dim_color = (max(30, color[0] // 2), max(30, color[1] // 2), max(30, color[2] // 2))
                    pygame.draw.lines(screen, dim_color, False, s_pts, 1)
                    pygame.draw.circle(screen, color, s_pts[-1], 2)

            if leader_pts and len(leader_pts) > 1:
                pygame.draw.lines(screen, CHAMP_COLOR, False, leader_pts, 3)
                lx, ly = leader_pts[-1]
                px_prev, py_prev = leader_pts[-2]
                ang = math.atan2(ly - py_prev, lx - px_prev)
                nose = (lx + int(math.cos(ang) * 9), ly + int(math.sin(ang) * 9))
                left_w = (lx + int(math.cos(ang + 2.45) * 6), ly + int(math.sin(ang + 2.45) * 6))
                right_w = (lx + int(math.cos(ang - 2.45) * 6), ly + int(math.sin(ang - 2.45) * 6))
                pygame.draw.polygon(screen, CHAMP_COLOR, [nose, left_w, right_w])

            picked_code, space_popup_open, _ = draw_space_popup_widget(
                screen,
                radar_rect,
                body_code,
                planet_locked,
                space_popup_open,
                small_font,
                mx,
                my,
                left_click,
            )
            if picked_code is not None and not planet_locked:
                body_idx = next(i for i, b in enumerate(CELESTIAL_BODIES) if b[0] == picked_code)
                input_fields["Planet"] = CELESTIAL_BODIES[body_idx][1]
                camera.auto_fit = True
                space_popup_open = False

            screen.set_clip(None)

            fit_tag = "AUTO-FIT" if camera.auto_fit else "MANUAL ZOOM"
            sleep_tag = " | SLEEPING" if is_sleeping else ""
            screen.blit(
                font.render(
                    f"3D RADAR [{fit_tag}{sleep_tag}] | Drag: Rotate | Wheel: Zoom | [R]: Reset",
                    True,
                    (0, 255, 200),
                ),
                (20, 20),
            )
            screen.blit(
                font.render(
                    f"Body: {body_name} ({body_grav:.2f} m/s^2) | Span: {active_bound:,.0f} m",
                    True,
                    CHAMP_COLOR,
                ),
                (20, 42),
            )

            _draw_median_panel(
                surface=screen,
                medians=medians,
                cur_max_gens=cur_max_gens,
                radar_w=radar_w,
                width=width,
                top_h=top_h,
                font=font,
                small_font=small_font,
            )

            pygame.draw.rect(screen, PANEL_BG, (0, bottom_y, width, bottom_h))
            pygame.draw.line(surface=screen, color=(40, 48, 68), start_pos=(0, bottom_y), end_pos=(width, bottom_y), width=3)
            pygame.draw.line(screen, (40, 48, 68), (zone_w, bottom_y), (zone_w, height), 1)
            pygame.draw.line(screen, (40, 48, 68), (zone_w * 2, bottom_y), (zone_w * 2, height), 1)

            screen.blit(font.render("SYSTEM CONFIGURATION", True, MUTED_COLOR), (20, bottom_y + 15))
            start_x = 20
            start_y = bottom_y + 45
            col_w = zone_w // 2
            field_rects.clear()

            for idx, (field_name, value) in enumerate(input_fields.items()):
                c = idx % 2
                r = idx // 2
                x_pos = start_x + (c * col_w)
                y_pos = start_y + (r * 32)
                screen.blit(font.render(f"{field_name}:", True, TEXT_COLOR), (x_pos, y_pos + 3))
                input_rect = pygame.Rect(x_pos + 95, y_pos, col_w - 110, 22)
                field_rects[field_name] = input_rect
                is_field_locked = field_name == "Planet" and planet_locked
                box_color = (
                    (140, 110, 45)
                    if is_field_locked
                    else (LINE_COLOR if active_field == field_name else (60, 60, 80))
                )
                pygame.draw.rect(screen, box_color, input_rect, 1)
                val_col = CHAMP_COLOR if is_field_locked else (255, 255, 255)
                screen.blit(font.render(value, True, val_col), (input_rect.x + 5, input_rect.y + 3))

            btn_color = (0, 180, 100) if launch_btn_rect.collidepoint(mx, my) else (0, 120, 70)
            pygame.draw.rect(screen, btn_color, launch_btn_rect)
            pygame.draw.rect(screen, LINE_COLOR, launch_btn_rect, 1)
            btn_text = font.render("INJECT CONFIG & IGNITE ENGINE", True, (255, 255, 255))
            screen.blit(
                btn_text,
                (
                    launch_btn_rect.x + (launch_btn_rect.width - btn_text.get_width()) // 2,
                    launch_btn_rect.y + 11,
                ),
            )

            center_x = zone_w + 20
            screen.blit(font.render("TELEMETRY STATUS MONITOR", True, MUTED_COLOR), (center_x, bottom_y + 15))
            log_rect = pygame.Rect(center_x, bottom_y + 45, zone_w - 40, height - bottom_y - 75)
            pygame.draw.rect(screen, (10, 10, 14), log_rect)
            pygame.draw.rect(screen, (28, 34, 48), log_rect, 1)
            screen.blit(font.render(f"-> Core Engine : {cur_status}", True, CHAMP_COLOR), (log_rect.x + 15, log_rect.y + 15))
            screen.blit(
                font.render(f"-> Generation : {len(medians)} / {cur_max_gens}", True, TEXT_COLOR),
                (log_rect.x + 15, log_rect.y + 45),
            )
            if medians:
                screen.blit(
                    font.render(f"-> Current Med : {medians[-1]:.4f}", True, LINE_COLOR),
                    (log_rect.x + 15, log_rect.y + 75),
                )
                bar_str = _make_bar(medians[-1], 25)
                screen.blit(
                    font.render(f"-> Trend : |{bar_str}|", True, LINE_COLOR),
                    (log_rect.x + 15, log_rect.y + 105),
                )

            right_x = (zone_w * 2) + 20
            is_final = bool(champion["IsFinal"])
            title_color = CHAMP_COLOR if is_final else MUTED_COLOR
            title_str = "CHAMPION TRAJECTORY MATRIX" if is_final else "LEADER PROFILE MATRIX"
            screen.blit(font.render(title_str, True, title_color), (right_x, bottom_y + 15))

            card_rect = pygame.Rect(right_x, bottom_y + 45, zone_w - 40, height - bottom_y - 75)
            card_bg = CHAMPION_CARD_BG if is_final else CARD_BG
            pygame.draw.rect(screen, card_bg, card_rect)
            pygame.draw.rect(screen, title_color, card_rect, 1)

            rows = [
                ("Miss Distance:", str(champion["MissDistance"]), (255, 100, 100) if not is_final else CHAMP_COLOR),
                ("Hull Material:", str(champion["Material"]), ACCENT_CYAN),
                ("Body Mass :", str(champion["Mass"]), TEXT_COLOR),
                ("Launch Pitch :", str(champion["Pitch"]), TEXT_COLOR),
                ("Launch Yaw :", str(champion["Yaw"]), TEXT_COLOR),
                ("Stage 1 Fuel :", str(champion["Fuel1"]), LINE_COLOR),
                ("Stage 2 Fuel :", str(champion["Fuel2"]), LINE_COLOR),
                ("Stage 1 Burn :", str(champion["Burn1"]), LINE_COLOR),
                ("Stage 2 Burn :", str(champion["Burn2"]), LINE_COLOR),
            ]
            for idx, (label, val, val_color) in enumerate(rows):
                screen.blit(font.render(label, True, TEXT_COLOR), (card_rect.x + 15, card_rect.y + 10 + (idx * 19)))
                screen.blit(font.render(val, True, val_color), (card_rect.x + 160, card_rect.y + 10 + (idx * 19)))

            if material_popup_open and "Material" in field_rects:
                picked_mat, _ = draw_material_cards_popup(
                    screen,
                    field_rects["Material"],
                    input_fields["Material"].strip().upper(),
                    small_font,
                    mx,
                    my,
                    left_click,
                )
                if picked_mat is not None:
                    material_idx = next(i for i, m in enumerate(MATERIALS) if m[0] == picked_mat)
                    input_fields["Material"] = picked_mat
                    material_popup_open = False

            pygame.display.flip()
    finally:
        state.running = False
        pygame.quit()
        sys.exit(0)


if __name__ == "__main__":
    run_mission_control()