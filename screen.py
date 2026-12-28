from __future__ import annotations
from dataclasses import dataclass, field
from functools import lru_cache
import math
import random
import select
import socket
import struct
import sys
import threading
import time
import zlib
import pygame
from rich.console import Console
console = Console()
HOST = "127.0.0.1"
PORT = 8800
FPS = 60
READ_CHUNK_SIZE = 262_144  # было 4096: сотни recv на поколение = сотни передач GIL
SOCKET_RCVBUF = 4 * 1024 * 1024
MAX_PACKET_SIZE = 50 * 1024 * 1024  # как в coreFunc.go ReadPacket
IO_POLL_TIMEOUT = 0.25
PRINTER_DRAIN_MAX = 1.0
START_MAX_W = 1600
START_MAX_H = 900
RECONNECT_DELAY = 0.25
MAX_RENDER_POINTS = 80
BG_SPACE = (6, 8, 16)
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
AU_METERS = 149_600_000_000.0
SUN_RADIUS_M = 696_340_000.0
# (code, en_name, ru_name, gravity, radius_m, orbit_au, angle_deg, incl_deg, orbit_norm, body_col, accent_col, atmo_col, has_rings)
CELESTIAL_BODIES: list[
    tuple[
        str,
        str,
        str,
        float,
        float,
        float,
        float,
        float,
        float,
        tuple[int, int, int],
        tuple[int, int, int],
        tuple[int, int, int] | None,
        bool,
    ]
] = [
    ("Me", "Mercury", "Меркурий", 3.70, 2_439_700.0, 0.39, 38.0, 4.0, 0.20, (138, 132, 126), (95, 90, 86), None, False),
    ("Ve", "Venus", "Венера", 8.87, 6_051_800.0, 0.72, 142.0, -2.5, 0.32, (192, 146, 78), (138, 96, 44), (225, 180, 105), False),
    ("Ea", "Earth", "Земля", 9.81, 6_371_000.0, 1.00, 215.0, 0.0, 0.45, (28, 86, 172), (46, 138, 82), (80, 180, 255), False),
    ("Mo", "Moon", "Луна", 1.62, 1_737_400.0, 1.00, 215.0, 0.0, 0.51, (166, 169, 178), (112, 116, 126), None, False),
    ("Ma", "Mars", "Марс", 3.71, 3_389_500.0, 1.52, 295.0, 1.8, 0.61, (182, 76, 46), (124, 46, 26), (210, 115, 78), False),
    ("Ju", "Jupiter", "Юпитер", 24.79, 69_911_000.0, 5.20, 78.0, -1.3, 0.74, (186, 142, 102), (138, 94, 62), (210, 175, 135), False),
    ("Sa", "Saturn", "Сатурн", 10.44, 58_232_000.0, 9.58, 175.0, 2.5, 0.86, (196, 172, 122), (146, 124, 80), (218, 196, 148), True),
    ("Ur", "Uranus", "Уран", 8.87, 25_362_000.0, 19.20, 330.0, -0.8, 0.94, (98, 176, 194), (62, 128, 146), (130, 205, 222), True),
    ("Ne", "Neptune", "Нептун", 11.15, 24_622_000.0, 30.05, 110.0, 1.8, 1.00, (48, 88, 198), (34, 64, 152), (80, 130, 235), False),
    ("Sp", "Space", "Космос", 0.00, 10_000_000.0, 0.00, 0.0, 0.0, 0.00, (16, 20, 34), (36, 44, 68), None, False),
]
BODY_BY_CODE = {item[0]: item for item in CELESTIAL_BODIES}
BODY_BY_NAME_LOWER: dict[str, str] = {}
for _item in CELESTIAL_BODIES:
    BODY_BY_NAME_LOWER[_item[1].lower()] = _item[0]
    BODY_BY_NAME_LOWER[_item[2].lower()] = _item[0]
# (code, en_name, ru_name, color) for one-click target bar
TARGET_BAR_BODIES: list[tuple[str, str, str, tuple[int, int, int]]] = [
    ("Sun", "Sun", "Солнце", (255, 220, 100)),
    ("Me", "Mercury", "Меркурий", (138, 132, 126)),
    ("Ve", "Venus", "Венера", (192, 146, 78)),
    ("Ea", "Earth", "Земля", (40, 120, 220)),
    ("Mo", "Moon", "Луна", (166, 169, 178)),
    ("Ma", "Mars", "Марс", (196, 86, 54)),
    ("Ju", "Jupiter", "Юпитер", (196, 152, 110)),
    ("Sa", "Saturn", "Сатурн", (212, 186, 134)),
    ("Ur", "Uranus", "Уран", (98, 176, 194)),
    ("Ne", "Neptune", "Нептун", (64, 108, 225)),
]
TARGET_NAME_MAP: dict[str, tuple[str, str]] = {
    code: (en, ru) for code, en, ru, _ in TARGET_BAR_BODIES
}
# (code, en_name, ru_name, mass_multiplier, max_g, swatch_color)
MATERIALS: list[tuple[str, str, str, float, float, tuple[int, int, int]]] = [
    ("PPR", "Paper", "Бумага", 0.30, 4.5, (225, 220, 205)),
    ("WOD", "Wood", "Дерево", 0.20, 12.5, (176, 122, 72)),
    ("ICE", "Pykrete", "Пайкерит", 0.34, 2.7, (130, 215, 245)),
    ("PLS", "Plastic", "Пластик", 0.40, 5.2, (95, 195, 165)),
    ("FBR", "Fiberglass", "Стеклопласт", 0.70, 33.3, (235, 185, 85)),
    ("CFR", "Carbon", "Карбон", 0.59, 84.3, (95, 105, 125)),
    ("CER", "Ceramic", "Керамика", 0.85, 4.2, (215, 135, 105)),
    ("BER", "Beryllium", "Бериллий", 0.68, 24.8, (145, 210, 145)),
    ("ALU", "Aluminum", "Алюминий", 1.00, 15.0, (185, 198, 218)),
    ("TTN", "Titanium", "Титан", 1.64, 19.4, (150, 165, 215)),
    ("STL", "Steel", "Сталь", 2.93, 13.7, (130, 140, 155)),
    ("CPR", "Copper", "Медь", 3.30, 3.6, (215, 125, 75)),
    ("LED", "Lead", "Свинец", 4.20, 0.5, (95, 95, 115)),
    ("TNG", "Tungsten", "Вольфрам", 7.15, 4.7, (115, 130, 175)),
    ("RND", "Random", "Случайный", 1.00, -1.0, (225, 110, 225)),
]
MATERIAL_CODES: set[str] = {c for c, _, _, _, _, _ in MATERIALS}
MATERIAL_G_MAP: dict[str, float] = {c: g for c, _, _, _, g, _ in MATERIALS}
TRANSLATIONS: dict[str, dict[str, str]] = {
    "EN": {
        "caption": "Core Global 3D Mission Control",
        "radar_header": "3D RADAR [{sleep}] | LMB: Rotate | Wheel: Zoom | Shift+Wheel: Alt | RMB: Target | [1]Start [2]Planet [3]System",
        "sleeping": "SLEEPING",
        "live": "REAL SCALE",
        "body_span": "Origin: {name} ({grav:.2f} m/s^2) | View Span: {span:,.0f} m",
        "alt_axis": "Y (ALT)",
        "target": "TARGET",
        "sun_label": "SUN",
        "trend_title": "FITNESS TREND (MEDIAN CONVERGENCE)",
        "scale_wait": "SCALE: waiting for data...",
        "scale_val": "SCALE: {mn:.1f} .. {mx:.1f} m",
        "sys_cfg": "SYSTEM CONFIGURATION",
        "ignite_btn": "INJECT CONFIG & IGNITE ENGINE",
        "ignite_flight": "LAUNCH SINGLE ROCKET (FLIGHT)",
        "mode_label": "Mode:",
        "telemetry": "TELEMETRY STATUS MONITOR",
        "core_engine": "-> Core Engine : {status}",
        "gen_row": "-> Generation : {cur} / {mx}",
        "med_row": "-> Current Med : {val:.4f}",
        "trend_row": "-> Trend : |{bar}|",
        "champ_matrix": "CHAMPION TRAJECTORY MATRIX",
        "leader_matrix": "LEADER PROFILE MATRIX",
        "miss_dist": "Miss Distance:",
        "hull_mat": "Hull Material:",
        "body_mass": "Body Mass :",
        "pitch": "Launch Pitch :",
        "yaw": "Launch Yaw :",
        "fuel1": "Stage 1 Fuel :",
        "fuel2": "Stage 2 Fuel :",
        "burn1": "Stage 1 Burn :",
        "burn2": "Stage 2 Burn :",
        "mat_cards": "MATERIAL CARDS (CLICK TO PICK)",
        "input_err": "INPUT ERROR: {err}",
        "status_ready": "READY TO INJECT CONFIG",
        "status_running": "ENGINE RUNNING",
        "status_hit": "SLEEPING (CHAMPION HIT)",
        "status_no_hit": "SLEEPING (NO HIT)",
        "deg": "deg",
        "m": "m",
        "target_label": "Target:",
        "manual_btn": "XYZ",
        "rmb_hint": "RMB: ({x}, {y}, {z})",
        "rmb_planet": "{name} [RMB: Target]",
        "target_bar_prefix": "TARGET:",
        "field_Planet": "Planet",
        "field_Material": "Material",
        "field_Target X": "Target X",
        "field_Target Y": "Target Y",
        "field_Target Z": "Target Z",
        "field_PopSize": "PopSize",
        "field_Gens": "Gens",
        "field_Pitch": "Pitch",
        "field_Yaw": "Yaw",
        "field_Fuel 1": "Fuel 1",
        "field_Fuel 2": "Fuel 2",
        "field_Burn 1": "Burn 1",
        "field_Burn 2": "Burn 2",
        "field_BodyMass": "BodyMass",
    },
    "RU": {
        "caption": "Центр управления полётами 3D",
        "radar_header": "3D РАДАР [{sleep}] | ЛКМ: Вращение | Колесо: Зум | Shift+Колесо: Высота | ПКМ: Цель | [1]Старт [2]Планета [3]Система",
        "sleeping": "СОН",
        "live": "РЕАЛЬНЫЙ МАСШТАБ",
        "body_span": "Старт: {name} ({grav:.2f} м/с^2) | Охват: {span:,.0f} м",
        "alt_axis": "Y (ВЫС)",
        "target": "ЦЕЛЬ",
        "sun_label": "СОЛНЦЕ",
        "trend_title": "СХОДИМОСТЬ АЛГОРИТМА (МЕДИАНА)",
        "scale_wait": "ШКАЛА: ожидание данных...",
        "scale_val": "ШКАЛА: {mn:.1f} .. {mx:.1f} м",
        "sys_cfg": "КОНФИГУРАЦИЯ СИСТЕМЫ",
        "ignite_btn": "ЗАГРУЗИТЬ И ЗАПУСТИТЬ ДВИГАТЕЛЬ",
        "ignite_flight": "ЗАПУСТИТЬ ОДНУ РАКЕТУ (FLIGHT)",
        "mode_label": "Режим:",
        "telemetry": "МОНИТОР ТЕЛЕМЕТРИИ",
        "core_engine": "-> Движок Go : {status}",
        "gen_row": "-> Поколение : {cur} / {mx}",
        "med_row": "-> Медиана : {val:.4f}",
        "trend_row": "-> Тренд : |{bar}|",
        "champ_matrix": "МАТРИЦА ЧЕМПИОНА",
        "leader_matrix": "ПРОФИЛЬ ЛИДЕРА",
        "miss_dist": "Промах:",
        "hull_mat": "Материал:",
        "body_mass": "Масса корпуса:",
        "pitch": "Тангаж:",
        "yaw": "Рыскание:",
        "fuel1": "Топливо 1 ст.:",
        "fuel2": "Топливо 2 ст.:",
        "burn1": "Расход 1 ст.:",
        "burn2": "Расход 2 ст.:",
        "mat_cards": "МАТЕРИАЛЫ (КЛИК ДЛЯ ВЫБОРА)",
        "input_err": "ОШИБКА ВВОДА: {err}",
        "status_ready": "ГОТОВ К ЗАПУСКУ",
        "status_running": "РАСЧЁТ ТРАЕКТОРИИ",
        "status_hit": "СОН (ЦЕЛЬ ПОРАЖЕНА)",
        "status_no_hit": "СОН (ПРОМАХ)",
        "deg": "град",
        "m": "м",
        "target_label": "Цель:",
        "manual_btn": "XYZ",
        "rmb_hint": "ПКМ: ({x}, {y}, {z})",
        "rmb_planet": "{name} [ПКМ: Цель]",
        "target_bar_prefix": "ЦЕЛЬ:",
        "field_Planet": "Планета",
        "field_Material": "Материал",
        "field_Target X": "Цель X",
        "field_Target Y": "Цель Y",
        "field_Target Z": "Цель Z",
        "field_PopSize": "Популяция",
        "field_Gens": "Поколения",
        "field_Pitch": "Тангаж",
        "field_Yaw": "Рыскание",
        "field_Fuel 1": "Топливо 1",
        "field_Fuel 2": "Топливо 2",
        "field_Burn 1": "Расход 1",
        "field_Burn 2": "Расход 2",
        "field_BodyMass": "Масса",
    },
}


def format_distance(meters: float, lang: str = "RU") -> str:
    abs_m = abs(meters)
    sign = "-" if meters < 0 else ""
    if abs_m >= 1e9:
        unit = "млн км" if lang == "RU" else "M km"
        return f"{sign}{abs_m / 1e9:.1f} {unit}"
    if abs_m >= 1e6:
        unit = "тыс км" if lang == "RU" else "k km"
        return f"{sign}{abs_m / 1e6:.1f} {unit}"
    if abs_m >= 1000.0:
        unit = "км" if lang == "RU" else "km"
        return f"{sign}{abs_m / 1000.0:.1f} {unit}"
    unit = "м" if lang == "RU" else "m"
    return f"{sign}{int(abs_m)} {unit}"


@lru_cache(maxsize=None)
def get_heliocentric_pos(code: str) -> tuple[float, float, float]:
    """Возвращает 3D-координаты тела относительно Солнца (0, 0, 0) в метрах."""
    if code == "Sun":
        return (0.0, 0.0, 0.0)
    if code == "Sp":
        r = 15.5 * AU_METERS
        a = math.radians(285.0)
        return (r * math.cos(a), 0.0, r * math.sin(a))
    if code == "Mo":
        ex, ey, ez = get_heliocentric_pos("Ea")
        return (ex + 220_000_000.0, ey + 140_000_000.0, ez + 280_000_000.0)
    _, _, _, _, _, orbit_au, ang_deg, incl_deg, _, _, _, _, _ = BODY_BY_CODE[code]
    r = orbit_au * AU_METERS
    a = math.radians(ang_deg)
    inc = math.radians(incl_deg)
    return (
        r * math.cos(a) * math.cos(inc),
        r * math.sin(inc),
        r * math.sin(a) * math.cos(inc),
    )


@lru_cache(maxsize=None)
def get_local_body_center(target_code: str, origin_code: str) -> tuple[float, float, float]:
    """Координаты центра любого тела в локальной системе отсчёта стартовой точки (0, 0, 0)."""
    tx, ty, tz = get_heliocentric_pos(target_code)
    ox, oy, oz = get_heliocentric_pos(origin_code)
    if origin_code == "Sp":
        return (tx - ox, ty - oy, tz - oz)
    origin_r = BODY_BY_CODE[origin_code][4]
    return (tx - ox, (ty - oy) - origin_r, tz - oz)


def _load_fonts() -> tuple[pygame.font.Font, pygame.font.Font]:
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


def resolve_material(g_limit: float, lang: str = "EN") -> str:
    if g_limit <= 0:
        return "ALU (15.0G)"
    for code, en_name, ru_name, _, max_g, _ in MATERIALS:
        if max_g > 0 and abs(g_limit - max_g) < 0.05:
            name = ru_name if lang == "RU" else en_name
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


class CompressedSocket:
    """TCP + raw-deflate + 4-байтовый BigEndian префикс длины (протокол coreFunc.go)."""

    def __init__(self, sock: socket.socket) -> None:
        self.sock = sock
        self.sock.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
        try:
            self.sock.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, SOCKET_RCVBUF)
        except OSError:
            pass
        self._compressor = zlib.compressobj(level=1, wbits=-zlib.MAX_WBITS)
        self._decompressor = zlib.decompressobj(wbits=-zlib.MAX_WBITS)
        self._buf = bytearray()
        self._pos = 0
        self._eof = False

    def send_packet(self, text: str) -> None:
        """Отправляет пакет [uint32 BE length][utf-8 payload] внутри raw-deflate потока."""
        payload = text.encode("utf-8")
        frame = struct.pack(">I", len(payload)) + payload
        compressed = self._compressor.compress(frame) + self._compressor.flush(zlib.Z_SYNC_FLUSH)
        self.sock.sendall(compressed)

    def send_line(self, text: str) -> None:
        self.send_packet(text)

    def finish_and_shutdown(self) -> None:
        try:
            tail = self._compressor.flush(zlib.Z_FINISH)
            if tail:
                self.sock.sendall(tail)
            self.sock.shutdown(socket.SHUT_WR)
        except OSError:
            pass

    def _fill_at_least(self, need: int, poll: float | None) -> bool | None:
        """Дочитывает в _buf так, чтобы было >= need непрочитанных байт.
        Возвращает True (хватает), False (EOF), None (таймаут poll до прихода новых данных)."""
        while len(self._buf) - self._pos < need:
            if self._eof:
                return False
            if poll is not None:
                ready, _, _ = select.select([self.sock], [], [], poll)
                if not ready:
                    return None
            chunk = self.sock.recv(READ_CHUNK_SIZE)
            if not chunk:
                self._eof = True
                try:
                    tail = self._decompressor.flush()
                    if tail:
                        self._buf += tail
                except zlib.error:
                    pass
                return len(self._buf) - self._pos >= need
            data = self._decompressor.decompress(chunk)
            if data:
                self._buf += data
        return True

    def read_packet_bytes(self, poll: float | None = None) -> bytes | None:
        """Читает один пакет [uint32 BE length][data].
        Возвращает bytes (payload), b"" при EOF, None при таймауте `poll`."""
        ok = self._fill_at_least(4, poll)
        if ok is None:
            return None
        if not ok:
            return b""
        length = struct.unpack_from(">I", self._buf, self._pos)[0]
        if length > MAX_PACKET_SIZE:
            raise ValueError(f"packet too large for 4 bytes: {length}")
        # Если заголовок уже есть, дочитываем тело (частичный буфер не теряется).
        ok = self._fill_at_least(4 + length, poll)
        if ok is None:
            return None
        if not ok:
            return b""
        start = self._pos + 4
        end = start + length
        payload = bytes(self._buf[start:end])
        self._pos = end
        if self._pos >= len(self._buf):
            self._buf.clear()
            self._pos = 0
        elif self._pos > (1 << 22):
            del self._buf[: self._pos]
            self._pos = 0
        return payload

    def read_packet(self, poll: float | None = None) -> str | None:
        raw = self.read_packet_bytes(poll)
        if raw is None:
            return None
        return raw.decode("utf-8", errors="replace")


@dataclass
class Star:
    x_norm: float
    y_norm: float
    size: int
    brightness: int
    tint: tuple[int, int, int]


def generate_starfield(count: int = 260, seed: int = 42) -> list[Star]:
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
    base_bound: float = 1_500_000.0
    dragging: bool = False
    last_pos: tuple[int, int] = (0, 0)
    _trig_key: tuple[float, float] | None = field(default=None, init=False, repr=False)
    _trig: tuple[float, float, float, float] = field(default=(1.0, 0.0, 1.0, 0.0), init=False, repr=False)

    def set_preset(self, base_bound: float, zoom: float = 1.0) -> None:
        self.base_bound = max(10_000.0, base_bound)
        self.zoom = zoom

    def reset(self, body_radius: float) -> None:
        self.pitch = -0.34
        self.yaw = 0.55
        self.base_bound = max(1_000_000.0, body_radius * 0.45)
        self.zoom = 1.0

    def adjust_zoom(self, wheel_steps: float) -> None:
        factor = 1.22 ** wheel_steps
        self.zoom = max(1e-7, min(500.0, self.zoom * factor))

    def active_span(self) -> float:
        return self.base_bound / max(1e-8, self.zoom)

    def drag_to(self, mx: int, my: int) -> None:
        if not self.dragging:
            return
        dx = mx - self.last_pos[0]
        dy = my - self.last_pos[1]
        self.yaw += dx * 0.006
        self.pitch = max(-1.35, min(0.65, self.pitch + dy * 0.006))
        self.last_pos = (mx, my)

    def _get_trig(self) -> tuple[float, float, float, float]:
        """cos/sin(yaw), cos/sin(pitch) считаются один раз, пока камера не повернулась."""
        key = (self.yaw, self.pitch)
        if key != self._trig_key:
            self._trig = (math.cos(self.yaw), math.sin(self.yaw), math.cos(self.pitch), math.sin(self.pitch))
            self._trig_key = key
        return self._trig

    def project_raw(
        self,
        x: float,
        y: float,
        z: float,
        radar_w: int,
        top_h: int,
        is_space: bool,
    ) -> tuple[int, int, float]:
        norm = max(100.0, self.active_span())
        k = (min(radar_w, top_h) * 0.34) / norm
        cyw, syw, cp, sp = self._get_trig()
        nx = x * k
        ny = y * k
        nz = z * k
        x1 = nx * cyw - nz * syw
        z1 = nx * syw + nz * cyw
        y2 = ny * cp - z1 * sp
        z2 = ny * sp + z1 * cp
        center_x = radar_w * 0.50
        center_y = top_h * (0.50 if is_space else 0.58)
        # clamp: pygame падает на координатах за пределами int32
        sx = max(-1.0e7, min(1.0e7, center_x + x1))
        sy = max(-1.0e7, min(1.0e7, center_y - y2))
        return int(sx), int(sy), z2

    def project(
        self,
        x: float,
        y: float,
        z: float,
        radar_w: int,
        top_h: int,
        is_space: bool,
    ) -> tuple[int, int]:
        sx, sy, _ = self.project_raw(x, y, z, radar_w, top_h, is_space)
        return sx, sy

    def project_many(
        self,
        pts: list[tuple[float, float, float]],
        radar_w: int,
        top_h: int,
        is_space: bool,
        extent: float = 0.0,
    ) -> list[tuple[int, int]]:
        """Пакетная проекция траектории (тригонометрия и константы вынесены из цикла)."""
        norm = max(100.0, self.active_span())
        k = (min(radar_w, top_h) * 0.34) / norm
        cyw, syw, cp, sp = self._get_trig()
        cx = radar_w * 0.50
        cy = top_h * (0.50 if is_space else 0.58)
        out: list[tuple[int, int]] = []
        append = out.append
        if extent * k * 2.0 < 1.0e8:
            for x, y, z in pts:
                nx = x * k
                nz = z * k
                z1 = nx * syw + nz * cyw
                append((int(cx + nx * cyw - nz * syw), int(cy - (y * k * cp - z1 * sp))))
            return out
        lim = 1.0e7
        for x, y, z in pts:
            nx = x * k
            nz = z * k
            z1 = nx * syw + nz * cyw
            sx = max(-lim, min(lim, cx + nx * cyw - nz * syw))
            sy = max(-lim, min(lim, cy - (y * k * cp - z1 * sp)))
            append((int(sx), int(sy)))
        return out

    def screen_to_plane_y(
        self,
        mx: int,
        my: int,
        plane_y: float,
        radar_w: int,
        top_h: int,
        is_space: bool,
    ) -> tuple[float, float, float]:
        """Обратная проекция точки экрана (mx, my) на горизонтальную плоскость y = plane_y."""
        norm = max(100.0, self.active_span())
        span_px = max(1.0, min(radar_w, top_h) * 0.34)
        center_x = radar_w * 0.50
        center_y = top_h * (0.50 if is_space else 0.58)
        x1 = float(mx) - center_x
        y2 = center_y - float(my)
        ny = (plane_y / norm) * span_px
        sin_p = math.sin(self.pitch)
        if abs(sin_p) < 0.04:
            sin_p = 0.04 if sin_p >= 0 else -0.04
        z1 = (ny * math.cos(self.pitch) - y2) / sin_p
        cos_y = math.cos(self.yaw)
        sin_y = math.sin(self.yaw)
        nx = x1 * cos_y + z1 * sin_y
        nz = -x1 * sin_y + z1 * cos_y
        wx = (nx / span_px) * norm
        wz = (nz / span_px) * norm
        return wx, plane_y, wz


def _default_champion() -> dict[str, object]:
    return {
        "Pitch": 0.0,
        "Yaw": 0.0,
        "Fuel1": 0.0,
        "Fuel2": 0.0,
        "Burn1": 0.0,
        "Burn2": 0.0,
        "Mass": 0.0,
        "GLimit": 15.0,
        "MissDistance": None,
        "IsFinal": False,
    }
Trajectory = tuple[tuple[int, int, int], list[tuple[float, float, float]], float]


@dataclass
class MissionState:
    lock: threading.RLock = field(default_factory=threading.RLock)
    running: bool = True
    sleeping: bool = True
    planet_locked: bool = False
    target_pos: tuple[float, float, float] | None = None
    # rocket_id -> (цвет, уже прореженные точки, макс. |координата|)
    trajectories: dict[int, Trajectory] = field(default_factory=dict)
    incoming_generation: dict[int, Trajectory] = field(default_factory=dict)
    incoming_extent: float = 0.0
    max_traj_extent: float = 0.0
    max_generations: int = 100
    median_history: list[float] = field(default_factory=list)
    champion: dict[str, object] = field(default_factory=_default_champion)
    status_key: str = "status_ready"
    status_err: str | None = None
    pending_payload: str | None = None
    launch_mode: str = "Algorithm"
    version: int = 0  # растёт при любом изменении -> UI перерисовывается только когда нужно
    traj_version: int = 0  # растёт при смене набора траекторий -> кэш проекции
    run_id: int = 0

    def start_new_run(self, payload: str, launch_mode: str = "Algorithm") -> None:
        with self.lock:
            self.sleeping = False
            self.planet_locked = True
            self.launch_mode = launch_mode
            self.target_pos = None
            self.trajectories = {}
            self.incoming_generation = {}
            self.incoming_extent = 0.0
            self.max_traj_extent = 0.0
            self.median_history.clear()
            self.champion = _default_champion()
            self.pending_payload = payload
            self.status_key = "status_running"
            self.status_err = None
            self.run_id += 1
            self.traj_version += 1
            self.version += 1

    def enter_sleep(self, status_key: str, err_msg: str | None = None) -> None:
        with self.lock:
            self.sleeping = True
            self.planet_locked = False
            self.status_key = status_key
            self.status_err = err_msg
            self.version += 1

    def clear_target(self) -> None:
        with self.lock:
            self.target_pos = None
            self.version += 1

    def pop_pending_payload(self) -> str | None:
        with self.lock:
            payload = self.pending_payload
            self.pending_payload = None
            return payload

    def set_error(self, err_msg: str) -> None:
        with self.lock:
            self.status_key = "input_err"
            self.status_err = err_msg
            self.version += 1

    def set_status_key(self, key: str) -> None:
        with self.lock:
            self.status_key = key
            self.status_err = None
            self.version += 1

    def set_target(self, x: float, y: float, z: float) -> None:
        with self.lock:
            self.target_pos = (x, y, z)
            self.version += 1

    def add_trajectory(self, rocket_id: int, points: list[tuple[float, float, float]], extent: float = 0.0) -> None:
        color = TRAJECTORY_PALETTE[(rocket_id - 1) % len(TRAJECTORY_PALETTE)]
        with self.lock:
            self.incoming_generation[rocket_id] = (color, points, extent)
            if extent > self.incoming_extent:
                self.incoming_extent = extent

    def commit_generation(self) -> None:
        """Подмена буфера целиком: O(1), без пересчёта точек."""
        with self.lock:
            self.trajectories = self.incoming_generation
            self.max_traj_extent = self.incoming_extent
            self.incoming_generation = {}
            self.incoming_extent = 0.0
            self.traj_version += 1
            self.version += 1

    def set_max_generations(self, gens: int) -> None:
        if gens > 0:
            with self.lock:
                self.max_generations = gens
                self.version += 1

    def record_median(self, value: float) -> int:
        with self.lock:
            self.median_history.append(value)
            self.version += 1
            return len(self.median_history)

    def champion_is_final(self) -> bool:
        with self.lock:
            miss = self.champion.get("MissDistance")
            if self.launch_mode == "Flight":
                return miss is not None and float(miss) <= 80.0
            return bool(self.champion["IsFinal"])

    def update_champion(self, parts: list[str]) -> bool:
        # Формат coreFunc.go RocketProtocol("T|..."):
        # [0]=cmd, [1]=Pitch, [2]=Yaw, [3]=Fuel1, [4]=Fuel2, [5]=Burn1, [6]=Burn2,
        # [7]=Mass, [8]=EngineEfficiency, [9]=GravityLimit, [10]=X, [11]=Y, [12]=Z, [13]=Fitness
        if len(parts) < 14:
            return False
        g_limit = _safe_float(parts[9], 15.0)
        miss_val = _safe_float(parts[13])
        is_final = parts[0] == "CHAMPION" and (self.launch_mode != "Flight" or miss_val <= 80.0)
        with self.lock:
            self.champion = {
                "Pitch": _safe_float(parts[1]),
                "Yaw": _safe_float(parts[2]),
                "Fuel1": _safe_float(parts[3]),
                "Fuel2": _safe_float(parts[4]),
                "Burn1": _safe_float(parts[5]),
                "Burn2": _safe_float(parts[6]),
                "Mass": _safe_float(parts[7]),
                "GLimit": g_limit,
                "MissDistance": miss_val,
                "IsFinal": is_final,
            }
            self.version += 1
        return is_final

    def snapshot(self) -> dict[str, object]:
        with self.lock:
            return {
                "running": self.running,
                "sleeping": self.sleeping,
                "planet_locked": self.planet_locked,
                "target_pos": self.target_pos,
                "trajectories": self.trajectories,  # после commit больше не меняется -> копия не нужна
                "max_traj_extent": self.max_traj_extent,
                "medians": list(self.median_history),
                "max_generations": self.max_generations,
                "champion": dict(self.champion),
                "status_key": self.status_key,
                "status_err": self.status_err,
                "version": self.version,
                "traj_version": self.traj_version,
            }


def _parse_trajectory_csv(
    csv_data: bytes, max_pts: int = MAX_RENDER_POINTS
) -> tuple[list[tuple[float, float, float]], float]:
    """Парсит ТОЛЬКО те точки, что реально рисуются (<= max_pts): split в C, float() на ~80 точек вместо тысяч."""
    raw = csv_data.strip().rstrip(b";").split(b";")
    n = len(raw)
    if n > max_pts:
        step = n / max_pts
        raw = [raw[int(i * step)] for i in range(max_pts - 1)] + [raw[-1]]
    points: list[tuple[float, float, float]] = []
    extent = 0.0
    isfinite = math.isfinite
    for item in raw:
        c = item.split(b",")
        if len(c) < 2:
            continue
        try:
            x = float(c[0])
            y = float(c[1])
            z = float(c[2]) if len(c) > 2 else 0.0
        except ValueError:
            continue
        if isfinite(x) and isfinite(y) and isfinite(z):
            points.append((x, y, z))
            m = max(abs(x), abs(y), abs(z))
            if m > extent:
                extent = m
    return points, extent


def _send_raw_packet(sock: socket.socket, text: str) -> None:
    """Рукопожатие до deflate: 4 байта BE длины + UTF-8 (как core.ReadPacket в main.go)."""
    data = text.encode("utf-8")
    sock.sendall(struct.pack(">I", len(data)) + data)


def _connect_and_handshake(role_header: str) -> tuple[socket.socket, CompressedSocket]:
    sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    sock.settimeout(5.0)
    sock.connect((HOST, PORT))
    sock.settimeout(None)
    _send_raw_packet(sock, role_header)
    return sock, CompressedSocket(sock)


def _close_quietly(sock: socket.socket | None) -> None:
    if sock is not None:
        try:
            sock.close()
        except OSError:
            pass


def radar_worker(state: MissionState) -> None:
    last_run_id = 0
    while state.running:
        with state.lock:
            cur_run = state.run_id
            sleeping = state.sleeping
        if sleeping or cur_run == 0 or cur_run == last_run_id:
            time.sleep(0.05)
            continue
        # Ровно одно подключение на запуск (run_id) — никакого спама клонами.
        last_run_id = cur_run
        sock: socket.socket | None = None
        finished_cleanly = False
        try:
            sock, cs = _connect_and_handshake("I|AM|VISUALIZATION")
            while state.running and not state.sleeping and state.run_id == cur_run:
                raw = cs.read_packet_bytes(IO_POLL_TIMEOUT)
                if raw is None:
                    continue
                if not raw:  # сервер закрыл соединение
                    break
                if raw.startswith(b"ROCKET_ID|"):  # горячий путь: ~100 строк на поколение
                    parts = raw.split(b"|", 2)
                    if len(parts) == 3:
                        try:
                            rocket_id = int(parts[1])
                        except ValueError:
                            continue
                        pts, extent = _parse_trajectory_csv(parts[2])
                        if pts:
                            state.add_trajectory(rocket_id, pts, extent)
                    continue
                line = raw.strip()
                if not line:
                    continue
                if line == b"END_OF_GENERATION":
                    # сначала подтверждаем серверу (он сразу считает следующее поколение), потом подменяем буфер
                    cs.send_packet("NEXT_GEN_READY")
                    state.commit_generation()
                elif line == b"FINISHWORKING":
                    finished_cleanly = True
                    state.enter_sleep("status_hit" if state.champion_is_final() else "status_no_hit")
                    break
                elif line.startswith(b"TARGET|"):
                    parts = line.split(b"|")
                    if len(parts) >= 3:
                        tx = _safe_float(parts[1])
                        ty = _safe_float(parts[2])
                        tz = _safe_float(parts[3]) if len(parts) > 3 else 0.0
                        state.set_target(tx, ty, tz)
        except OSError as exc:
            if state.run_id == cur_run and not state.sleeping:
                state.enter_sleep("input_err", str(exc))
        except Exception as exc:
            console.print(f"[red][RADAR ERROR][/red] {exc}", markup=True)
            if state.run_id == cur_run and not state.sleeping:
                state.enter_sleep("input_err", str(exc))
        finally:
            _close_quietly(sock)
        if not finished_cleanly and state.run_id == cur_run and not state.sleeping:
            state.enter_sleep("status_hit" if state.champion_is_final() else "status_no_hit")


def printer_worker(state: MissionState) -> None:
    last_run_id = 0
    while state.running:
        with state.lock:
            cur_run = state.run_id
            sleeping = state.sleeping
        if sleeping or cur_run == 0 or cur_run == last_run_id:
            time.sleep(0.05)
            continue
        # Ровно одно подключение на запуск (run_id) — никакого спама клонами.
        last_run_id = cur_run
        sock: socket.socket | None = None
        try:
            sock, cs = _connect_and_handshake("I|AM|PRINTER")
            sleep_since: float | None = None
            while state.running:
                if state.sleeping:
                    # Радар уже получил FINISHWORKING, но финальный CHAMPION мог ещё лежать в сокете:
                    # дочитываем до тишины.
                    now = time.monotonic()
                    if sleep_since is None:
                        sleep_since = now
                    elif now - sleep_since > PRINTER_DRAIN_MAX or state.run_id != cur_run:
                        break
                poll_t = 0.05 if state.sleeping else IO_POLL_TIMEOUT
                raw = cs.read_packet_bytes(poll_t)
                if raw is None:
                    if state.sleeping and sleep_since is not None and (time.monotonic() - sleep_since) >= 0.35:
                        break
                    continue
                if not raw:
                    break
                line = raw.decode("utf-8", errors="replace").strip()
                if not line:
                    continue
                if line == "FINISHWORKING":
                    break
                if "|" not in line:
                    continue
                parts = line.split("|")
                cmd = parts[0]
                if cmd == "CHARACTERISTICS" and len(parts) >= 2:
                    state.set_max_generations(_safe_int(parts[1], 100))
                elif cmd == "MEDIAN" and len(parts) >= 2:
                    med_val = _safe_float(parts[1])
                    gen_idx = state.record_median(med_val)
                    bar = _make_bar(med_val, 20)
                    # markup=False: иначе rich принимает "[####....]" за тег стиля и съедает шкалу
                    console.print(
                        f"Gen {gen_idx:>3}: Median {med_val:8.2f} [{bar}]", markup=False, highlight=False
                    )
                elif cmd in ("GENERATION_CHAMPION", "CHAMPION"):
                    state.update_champion(parts)
        except OSError as exc:
            console.print(f"[red][PRINTER ERROR][/red] {exc}", markup=True)
        except Exception as exc:
            console.print(f"[red][PRINTER ERROR][/red] {exc}", markup=True)
        finally:
            _close_quietly(sock)


def parser_worker(state: MissionState) -> None:
    while state.running:
        payload = state.pop_pending_payload()
        if payload is not None:
            sock: socket.socket | None = None
            try:
                sock, cs = _connect_and_handshake("I|AM|PARSER")
                # Go tryReadInput делает 3 отдельных ReadPacketSliced — отправляем 3 отдельных пакета.
                for packet in payload.splitlines():
                    if packet:
                        cs.send_packet(packet)
                cs.finish_and_shutdown()
                state.set_status_key("status_running")
            except Exception as exc:
                state.enter_sleep("input_err", str(exc))
            finally:
                _close_quietly(sock)
        else:
            time.sleep(0.05)


def build_injection_payload(fields: dict[str, str], launch_mode: str = "Algorithm") -> tuple[str, int, int]:
    planet_code = normalize_planet_code(fields["Planet"])
    if planet_code is None:
        raise ValueError("Unknown planet! Use Mercury..Space or Me..Sp")
    mat_code = fields["Material"].strip().upper()
    if mat_code not in MATERIAL_CODES:
        raise ValueError("Unknown material! Use ICE, PPR, WOD, CFR, ALU, RND...")
    tgt_x = int(float(fields["Target X"]))
    tgt_y = int(float(fields["Target Y"]))
    tgt_z = int(float(fields["Target Z"]))
    if tgt_x == 0 and tgt_y == 0 and tgt_z == 0:
        raise ValueError("Target cannot be (0, 0, 0)!")
    if launch_mode == "Flight":
        pop_size = 1
        gens_count = 1
    else:
        pop_size = int(fields["PopSize"])
        gens_count = int(fields["Gens"])
    if pop_size <= 0 or gens_count <= 0:
        raise ValueError("PopSize and Gens must be positive!")
    pitch_val = float(fields["Pitch"])
    yaw_val = float(fields["Yaw"])
    fuel1_val = float(fields["Fuel 1"])
    fuel2_val = float(fields["Fuel 2"])
    burn1_val = float(fields["Burn 1"])
    burn2_val = float(fields["Burn 2"])
    mass_val = float(fields["BodyMass"])
    if fuel1_val <= 0 or fuel2_val <= 0 or burn1_val <= 0 or burn2_val <= 0 or mass_val <= 0:
        raise ValueError("Mass, fuel, and burn rates must be positive!")
    g_current = BODY_BY_CODE[planet_code][3]
    start_g_limit = MATERIAL_G_MAP[mat_code]
    total_mass = mass_val + fuel1_val + fuel2_val
    raw_eff = (total_mass * g_current / burn1_val) * 1.5 if g_current > 0 else 1500.0
    calc_eff = max(500.0, min(2500.0, raw_eff))
    line1 = f"{planet_code}|{tgt_x}|{tgt_y}|{tgt_z}\n"
    line2 = (
        f"{pitch_val}|{yaw_val}|{fuel1_val}|{fuel2_val}|"
        f"{burn1_val}|{burn2_val}|{mass_val:.2f}|{calc_eff:.2f}|{start_g_limit}\n"
    )
    line3 = f"{pop_size}|{gens_count}|{launch_mode}\n"
    p_idx = next(i for i, b in enumerate(CELESTIAL_BODIES) if b[0] == planet_code)
    m_idx = next(i for i, m in enumerate(MATERIALS) if m[0] == mat_code)
    return line1 + line2 + line3, p_idx, m_idx
_TEXT_CACHE: dict[tuple[int, str, tuple[int, int, int]], pygame.Surface] = {}


def txt(font: pygame.font.Font, text: str, color: tuple[int, int, int]) -> pygame.Surface:
    """font.render с кэшем: ~50 одинаковых надписей на кадр больше не растеризуются заново."""
    key = (id(font), text, color)
    surf = _TEXT_CACHE.get(key)
    if surf is None:
        if len(_TEXT_CACHE) > 800:
            _TEXT_CACHE.clear()
        surf = font.render(text, True, color)
        _TEXT_CACHE[key] = surf
    return surf


_ATMO_CACHE: dict[tuple[int, int, tuple[int, int, int]], tuple[pygame.Surface, int]] = {}


def _get_atmosphere(atmo_r: int, r_px: int, atmo_col: tuple[int, int, int]) -> tuple[pygame.Surface, int]:
    key = (atmo_r, r_px, atmo_col)
    hit = _ATMO_CACHE.get(key)
    if hit is not None:
        return hit
    atmo_surf = pygame.Surface((atmo_r * 2 + 4, atmo_r * 2 + 4), pygame.SRCALPHA)
    ca = atmo_r + 2
    pygame.draw.circle(atmo_surf, (*atmo_col, 24), (ca, ca), int(r_px * 1.05))
    pygame.draw.circle(atmo_surf, (*atmo_col, 42), (ca, ca), int(r_px * 1.02))
    if len(_ATMO_CACHE) >= 6:
        _ATMO_CACHE.clear()
    _ATMO_CACHE[key] = (atmo_surf, ca)
    return atmo_surf, ca


_CHIP_BG_CACHE: dict[tuple[int, int], pygame.Surface] = {}


def _get_chip_bg(w: int, h: int) -> pygame.Surface:
    bg = _CHIP_BG_CACHE.get((w, h))
    if bg is None:
        bg = pygame.Surface((w, h), pygame.SRCALPHA)
        pygame.draw.rect(bg, (10, 14, 26, 215), (0, 0, w, h), border_radius=7)
        pygame.draw.rect(bg, (55, 72, 110, 220), (0, 0, w, h), 1, border_radius=7)
        if len(_CHIP_BG_CACHE) > 8:
            _CHIP_BG_CACHE.clear()
        _CHIP_BG_CACHE[(w, h)] = bg
    return bg

def _project_trajectories(
    camera: Camera3D,
    trajectories: dict[int, Trajectory],
    radar_w: int,
    top_h: int,
    is_space: bool,
) -> tuple[list[tuple[tuple[int, int, int], tuple[int, int, int], list[tuple[int, int]]]], list[tuple[int, int]] | None]:
    """Проекция всех траекторий. Результат кэшируется, пока не изменились камера или поколение."""
    others = []
    leader: list[tuple[int, int]] | None = None
    for r_id, (color, pts, extent) in trajectories.items():
        if len(pts) < 2:
            continue
        s_pts = camera.project_many(pts, radar_w, top_h, is_space, extent)
        if len(s_pts) < 2:
            continue
        if r_id == 1:
            leader = s_pts
        else:
            dim = (max(30, color[0] // 2), max(30, color[1] // 2), max(30, color[2] // 2))
            others.append((dim, color, s_pts))
    return others, leader


def _draw_axes(
    surface: pygame.Surface,
    camera: Camera3D,
    active_bound: float,
    radar_w: int,
    top_h: int,
    is_space: bool,
    font: pygame.font.Font,
    tr: dict[str, str],
) -> None:
    ox, oy = camera.project(0.0, 0.0, 0.0, radar_w, top_h, is_space)
    ax_len = active_bound * 0.90
    ax_x, ay_x = camera.project(ax_len, 0.0, 0.0, radar_w, top_h, is_space)
    ax_y, ay_y = camera.project(0.0, ax_len, 0.0, radar_w, top_h, is_space)
    ax_z, ay_z = camera.project(0.0, 0.0, ax_len, radar_w, top_h, is_space)
    pygame.draw.line(surface, (215, 70, 70), (ox, oy), (ax_x, ay_x), 1)
    pygame.draw.line(surface, (70, 215, 110), (ox, oy), (ax_y, ay_y), 1)
    pygame.draw.line(surface, (75, 130, 245), (ox, oy), (ax_z, ay_z), 1)
    if not is_space:
        pygame.draw.circle(surface, (255, 255, 255), (ox, oy), 4)
        pygame.draw.circle(surface, CHAMP_COLOR, (ox, oy), 9, 1)
    surface.blit(txt(font, "X", (230, 90, 90)), (ax_x + 4, ay_x - 8))
    surface.blit(txt(font, tr["alt_axis"], (90, 230, 120)), (ax_y + 4, ay_y - 8))
    surface.blit(txt(font, "Z", (90, 145, 255)), (ax_z + 4, ay_z - 8))


class BackdropCache:
    """Кэширует только глубокое звёздное небо."""
    def __init__(self, stars: list[Star]) -> None:
        self._stars = stars
        self._key: tuple[int, int] | None = None
        self._surface: pygame.Surface | None = None
    def get_surface(self, radar_w: int, top_h: int) -> pygame.Surface:
        key = (radar_w, top_h)
        if self._key == key and self._surface is not None:
            return self._surface
        surf = pygame.Surface((radar_w, top_h))
        surf.fill(BG_SPACE)
        for st in self._stars:
            sx = int(st.x_norm * (radar_w - 1))
            sy = int(st.y_norm * (top_h - 1))
            factor = st.brightness / 255.0
            col = (
                min(255, int(st.tint[0] * factor)),
                min(255, int(st.tint[1] * factor)),
                min(255, int(st.tint[2] * factor)),
            )
            if st.size == 1:
                surf.set_at((sx, sy), col)
            else:
                pygame.draw.circle(surf, col, (sx, sy), st.size // 2 + 1)
        self._key = key
        self._surface = surf
        return surf


def _draw_ring_arc_3d(
    surface: pygame.Surface,
    camera: Camera3D,
    center_pos: tuple[float, float, float],
    r_ring: float,
    radar_w: int,
    top_h: int,
    is_space: bool,
    draw_back: bool,
    width_px: int,
) -> None:
    cx_w, cy_w, cz_w = center_pos
    _, _, z_center = camera.project_raw(cx_w, cy_w, cz_w, radar_w, top_h, is_space)
    pts: list[tuple[int, int]] = []
    for k in range(65):
        ang = (2 * math.pi / 64) * k
        px = cx_w + r_ring * math.cos(ang)
        pz = cz_w + r_ring * math.sin(ang)
        sx, sy, z_cam = camera.project_raw(px, cy_w, pz, radar_w, top_h, is_space)
        is_back = z_cam > z_center
        if is_back == draw_back:
            pts.append((sx, sy))
        else:
            if len(pts) >= 2:
                pygame.draw.lines(surface, (215, 194, 148), False, pts, width_px)
            pts.clear()
    if len(pts) >= 2:
        pygame.draw.lines(surface, (215, 194, 148), False, pts, width_px)


def draw_planet_sphere_3d(
    surface: pygame.Surface,
    camera: Camera3D,
    body_code: str,
    center_w: tuple[float, float, float],
    radius_m: float,
    body_col: tuple[int, int, int],
    accent_col: tuple[int, int, int],
    atmo_col: tuple[int, int, int] | None,
    has_rings: bool,
    radar_w: int,
    top_h: int,
    is_space: bool,
    draw_grid: bool,
) -> tuple[int, int, int]:
    cx_w, cy_w, cz_w = center_w
    cx_s, cy_s, z_center = camera.project_raw(cx_w, cy_w, cz_w, radar_w, top_h, is_space)
    span_px = min(radar_w, top_h) * 0.34
    r_px = max(3, int((radius_m / max(100.0, camera.active_span())) * span_px))
    if cx_s + r_px < -40 or cx_s - r_px > radar_w + 40 or cy_s + r_px < -40 or cy_s - r_px > top_h + 40:
        return cx_s, cy_s, r_px
    draw_r = min(r_px, 4500)
    if has_rings and 6 <= r_px <= 2500:
        for r_mult, w_px in ((1.38, max(1, min(4, r_px // 25))), (1.58, max(1, min(3, r_px // 30)))):
            _draw_ring_arc_3d(surface, camera, center_w, radius_m * r_mult, radar_w, top_h, is_space, True, w_px)
    if atmo_col is not None and 12 <= r_px < 1800:
        atmo_r = int(r_px * 1.06)
        atmo_surf, ca = _get_atmosphere(atmo_r, r_px, atmo_col)
        surface.blit(atmo_surf, (cx_s - ca, cy_s - ca))
    night_col = (
        max(8, int(body_col[0] * 0.42)),
        max(10, int(body_col[1] * 0.42)),
        max(14, int(body_col[2] * 0.42)),
    )
    day_col = (
        int(body_col[0] * 0.88),
        int(body_col[1] * 0.88),
        int(body_col[2] * 0.88),
    )
    pygame.draw.circle(surface, night_col, (cx_s, cy_s), draw_r)
    if draw_r >= 8:
        pygame.draw.circle(
            surface,
            day_col,
            (cx_s + max(1, int(draw_r * 0.04)), cy_s - max(1, int(draw_r * 0.04))),
            max(1, int(draw_r * 0.90)),
        )
    if 28 <= r_px <= 4500 and draw_grid:
        if body_code == "Ea":
            continent_specs = [
                (0.25, 0.3, 0.16),
                (0.45, -1.1, 0.20),
                (0.55, 1.8, 0.18),
                (0.80, 0.7, 0.22),
                (0.70, -2.2, 0.19),
            ]
            for theta_c, phi_c, rad_ang in continent_specs:
                poly: list[tuple[int, int]] = []
                front_ok = True
                for k in range(12):
                    ang = (2 * math.pi / 12) * k
                    th = theta_c + rad_ang * math.sin(ang) * (1.0 + 0.2 * math.cos(k * 2))
                    ph = phi_c + rad_ang * math.cos(ang)
                    px = cx_w + radius_m * math.sin(th) * math.cos(ph)
                    py = cy_w + radius_m * math.cos(th)
                    pz = cz_w + radius_m * math.sin(th) * math.sin(ph)
                    sx, sy, z_cam = camera.project_raw(px, py, pz, radar_w, top_h, is_space)
                    if z_cam > z_center:
                        front_ok = False
                        break
                    poly.append((sx, sy))
                if front_ok and len(poly) >= 3:
                    pygame.draw.polygon(surface, accent_col, poly)
        elif body_code in ("Mo", "Me"):
            crater_specs = [(0.28, 0.4, 0.07), (0.52, -0.9, 0.09), (0.65, 1.5, 0.08)]
            for theta_c, phi_c, rad_ang in crater_specs:
                poly = []
                front_ok = True
                for k in range(12):
                    ang = (2 * math.pi / 12) * k
                    th = theta_c + rad_ang * math.sin(ang)
                    ph = phi_c + rad_ang * math.cos(ang)
                    px = cx_w + radius_m * math.sin(th) * math.cos(ph)
                    py = cy_w + radius_m * math.cos(th)
                    pz = cz_w + radius_m * math.sin(th) * math.sin(ph)
                    sx, sy, z_cam = camera.project_raw(px, py, pz, radar_w, top_h, is_space)
                    if z_cam > z_center:
                        front_ok = False
                        break
                    poly.append((sx, sy))
                if front_ok and len(poly) >= 3:
                    pygame.draw.polygon(surface, accent_col, poly, 1)
        grid_col = (
            max(14, int(body_col[0] * 0.62)),
            max(16, int(body_col[1] * 0.62)),
            max(22, int(body_col[2] * 0.68)),
        )
        for lat_deg in (30, 60, 90, 120):
            th = math.radians(lat_deg)
            seg: list[tuple[int, int]] = []
            for k in range(41):
                ph = (2 * math.pi / 40) * k
                px = cx_w + radius_m * math.sin(th) * math.cos(ph)
                py = cy_w + radius_m * math.cos(th)
                pz = cz_w + radius_m * math.sin(th) * math.sin(ph)
                sx, sy, z_cam = camera.project_raw(px, py, pz, radar_w, top_h, is_space)
                if z_cam <= z_center:
                    seg.append((sx, sy))
                else:
                    if len(seg) >= 2:
                        pygame.draw.lines(surface, grid_col, False, seg, 1)
                    seg.clear()
            if len(seg) >= 2:
                pygame.draw.lines(surface, grid_col, False, seg, 1)
        for lon_i in range(6):
            ph = (2 * math.pi / 6) * lon_i
            seg = []
            for k in range(25):
                th = (math.pi / 24) * k
                px = cx_w + radius_m * math.sin(th) * math.cos(ph)
                py = cy_w + radius_m * math.cos(th)
                pz = cz_w + radius_m * math.sin(th) * math.sin(ph)
                sx, sy, z_cam = camera.project_raw(px, py, pz, radar_w, top_h, is_space)
                if z_cam <= z_center:
                    seg.append((sx, sy))
                else:
                    if len(seg) >= 2:
                        pygame.draw.lines(surface, grid_col, False, seg, 1)
                    seg.clear()
            if len(seg) >= 2:
                pygame.draw.lines(surface, grid_col, False, seg, 1)
    if 6 <= r_px <= 4500:
        pygame.draw.circle(surface, atmo_col if atmo_col else accent_col, (cx_s, cy_s), draw_r, 1)
    if has_rings and 6 <= r_px <= 2500:
        for r_mult, w_px in ((1.38, max(1, min(4, r_px // 25))), (1.58, max(1, min(3, r_px // 30)))):
            _draw_ring_arc_3d(surface, camera, center_w, radius_m * r_mult, radar_w, top_h, is_space, False, w_px)
    return cx_s, cy_s, r_px


def r_px_check(radius_m: float, active_span: float, span_px: float) -> bool:
    return int((radius_m / max(100.0, active_span)) * span_px) >= 28


def draw_solar_system_3d(
    surface: pygame.Surface,
    camera: Camera3D,
    origin_code: str,
    selected_target_body: str | None,
    radar_w: int,
    top_h: int,
    is_space: bool,
    small_font: pygame.font.Font,
    lang: str,
    tr: dict[str, str],
) -> list[tuple[str, str, int, int, int]]:
    """Рисует 3D Солнечную систему. Возвращает (code, name, screen_x, screen_y, hit_radius)."""
    clickable_bodies: list[tuple[str, str, int, int, int]] = []
    span_px = min(radar_w, top_h) * 0.34
    active_span = camera.active_span()
    sun_w = get_local_body_center("Sun", origin_code)
    if active_span > 5e9:
        for b in CELESTIAL_BODIES:
            b_code, _, _, _, _, orbit_au, _, incl_deg, _, _, _, _, _ = b
            if b_code in ("Sp", "Mo"):
                continue
            r = orbit_au * AU_METERS
            inc = math.radians(incl_deg)
            pts: list[tuple[int, int]] = []
            for k in range(49):
                a = (2 * math.pi / 48) * k
                px = sun_w[0] + r * math.cos(a) * math.cos(inc)
                py = sun_w[1] + r * math.sin(inc)
                pz = sun_w[2] + r * math.sin(a) * math.cos(inc)
                pts.append(camera.project(px, py, pz, radar_w, top_h, is_space))
            pygame.draw.lines(surface, (28, 36, 56), True, pts, 1)
    sun_sx, sun_sy, _ = camera.project_raw(sun_w[0], sun_w[1], sun_w[2], radar_w, top_h, is_space)
    sun_px = max(6, min(36, int((SUN_RADIUS_M / max(100.0, active_span)) * span_px)))
    if -40 <= sun_sx <= radar_w + 40 and -40 <= sun_sy <= top_h + 40:
        halo = pygame.Surface((sun_px * 4 + 8, sun_px * 4 + 8), pygame.SRCALPHA)
        hc = sun_px * 2 + 4
        pygame.draw.circle(halo, (255, 190, 60, 28), (hc, hc), sun_px * 2)
        pygame.draw.circle(halo, (255, 220, 110, 52), (hc, hc), int(sun_px * 1.4))
        surface.blit(halo, (sun_sx - hc, sun_sy - hc))
        pygame.draw.circle(surface, (255, 224, 120), (sun_sx, sun_sy), sun_px)
        pygame.draw.circle(surface, (255, 248, 215), (sun_sx, sun_sy), max(2, sun_px // 2))
        if selected_target_body == "Sun":
            pygame.draw.circle(surface, ERROR_COLOR, (sun_sx, sun_sy), sun_px + 6, 2)
        surface.blit(txt(small_font, tr["sun_label"], (255, 225, 140)), (sun_sx + sun_px + 5, sun_sy - 6))
        clickable_bodies.append(("Sun", tr["sun_label"], sun_sx, sun_sy, max(14, sun_px + 5)))
    for b in CELESTIAL_BODIES:
        b_code, en_name, ru_name, _, radius_m, _, _, _, _, b_col, acc_col, atmo_col, has_rings = b
        if b_code == "Sp":
            continue
        b_name = ru_name if lang == "RU" else en_name
        center_w = get_local_body_center(b_code, origin_code)
        is_origin = b_code == origin_code
        sx, sy, r_px = draw_planet_sphere_3d(
            surface=surface,
            camera=camera,
            body_code=b_code,
            center_w=center_w,
            radius_m=radius_m,
            body_col=b_col,
            accent_col=acc_col,
            atmo_col=atmo_col,
            has_rings=has_rings,
            radar_w=radar_w,
            top_h=top_h,
            is_space=is_space,
            draw_grid=is_origin or r_px_check(radius_m, active_span, span_px),
        )
        if not is_origin and -20 <= sx <= radar_w + 20 and -20 <= sy <= top_h + 20:
            if r_px < 4:
                pygame.draw.circle(surface, b_col, (sx, sy), 4)
            if selected_target_body == b_code and r_px < 200:
                pygame.draw.circle(surface, ERROR_COLOR, (sx, sy), max(8, r_px + 5), 2)
            lbl_col = (210, 220, 245) if b_code != "Mo" else (190, 200, 225)
            surface.blit(txt(small_font, b_name, lbl_col), (sx + max(6, min(40, r_px + 4)), sy - 6))
            clickable_bodies.append((b_code, b_name, sx, sy, max(12, min(80, r_px + 5))))
    return clickable_bodies

def _draw_median_panel(
    surface: pygame.Surface,
    medians: list[float],
    cur_max_gens: int,
    radar_w: int,
    width: int,
    top_h: int,
    font: pygame.font.Font,
    small_font: pygame.font.Font,
    tr: dict[str, str],
) -> None:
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
    surface.blit(txt(font, tr["trend_title"], CHAMP_COLOR), (radar_w + 20, 20))
    if not medians:
        surface.blit(txt(small_font, tr["scale_wait"], MUTED_COLOR), (radar_w + 20, 50))
        return
    mn_val = min(medians)
    mx_val = max(medians)
    span = mx_val - mn_val
    if span < 1e-6:
        span = max(1.0, abs(mx_val) * 0.1)
    scale_text = tr["scale_val"].format(mn=mn_val, mx=mx_val)
    scale_surf = txt(small_font, scale_text, TEXT_COLOR)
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


def draw_target_chip_bar(
    surface: pygame.Surface,
    radar_rect: pygame.Rect,
    origin_code: str,
    selected_target_body: str | None,
    small_font: pygame.font.Font,
    mx: int,
    my: int,
    lang: str,
    tr: dict[str, str],
) -> tuple[list[tuple[str, pygame.Rect]], pygame.Rect]:
    """Постоянная полоска выбора цели в один клик без выпадающих списков."""
    bar_h = 30
    bar_rect = pygame.Rect(radar_rect.x + 10, radar_rect.bottom - bar_h - 8, radar_rect.width - 20, bar_h)
    surface.blit(_get_chip_bg(bar_rect.width, bar_rect.height), bar_rect.topleft)
    prefix_surf = txt(small_font, tr["target_bar_prefix"], MUTED_COLOR)
    surface.blit(prefix_surf, (bar_rect.x + 8, bar_rect.y + 8))
    chips_start_x = bar_rect.x + prefix_surf.get_width() + 14
    avail_w = bar_rect.right - chips_start_x - 8
    count = len(TARGET_BAR_BODIES)
    gap = 4
    chip_w = max(38, (avail_w - gap * (count - 1)) // count)
    chip_rects: list[tuple[str, pygame.Rect]] = []
    hovered_info: tuple[str, pygame.Rect] | None = None
    for idx, (code, en_name, ru_name, col) in enumerate(TARGET_BAR_BODIES):
        cx = chips_start_x + idx * (chip_w + gap)
        crect = pygame.Rect(cx, bar_rect.y + 4, chip_w, bar_h - 8)
        is_sel = selected_target_body == code
        is_origin = code == origin_code
        hover = crect.collidepoint(mx, my)
        if is_sel:
            fill = (65, 24, 28)
            border = ERROR_COLOR
        elif is_origin:
            fill = (24, 34, 48)
            border = CHAMP_COLOR
        elif hover:
            fill = (32, 46, 74)
            border = ACCENT_CYAN
        else:
            fill = (18, 24, 38)
            border = (52, 66, 95)
        pygame.draw.rect(surface, fill, crect, border_radius=4)
        pygame.draw.rect(surface, border, crect, 1, border_radius=4)
        pygame.draw.circle(surface, col, (crect.x + 8, crect.centery), 3)
        short_lbl = "Sun" if (code == "Sun" and lang == "EN") else ("Сол" if code == "Sun" else code)
        txt_col = TEXT_COLOR if not is_origin else CHAMP_COLOR
        lbl_surf = txt(small_font, short_lbl, txt_col)
        surface.blit(lbl_surf, (crect.x + 14, crect.y + (crect.height - lbl_surf.get_height()) // 2))
        chip_rects.append((code, crect))
        if hover:
            full_name = ru_name if lang == "RU" else en_name
            if is_origin:
                full_name += " (Старт)" if lang == "RU" else " (Origin)"
            hovered_info = (full_name, crect)
    if hovered_info is not None:
        h_text, h_rect = hovered_info
        tip_surf = txt(small_font, h_text, TEXT_COLOR)
        tip_rect = pygame.Rect(
            min(radar_rect.right - tip_surf.get_width() - 16, max(radar_rect.x + 8, h_rect.x)),
            bar_rect.y - 24,
            tip_surf.get_width() + 12,
            20,
        )
        pygame.draw.rect(surface, (16, 22, 36), tip_rect, border_radius=4)
        pygame.draw.rect(surface, ACCENT_CYAN, tip_rect, 1, border_radius=4)
        surface.blit(tip_surf, (tip_rect.x + 6, tip_rect.y + 3))
    return chip_rects, bar_rect


def get_material_popup_rect(surface: pygame.Surface, anchor_rect: pygame.Rect) -> pygame.Rect:
    cols = 3
    rows = (len(MATERIALS) + cols - 1) // cols
    card_w, card_h = 132, 34
    pad = 6
    pop_w = cols * card_w + (cols + 1) * pad
    pop_h = rows * card_h + (rows + 1) * pad + 26
    pop_x = min(surface.get_width() - pop_w - 12, max(12, anchor_rect.x))
    pop_y = max(12, anchor_rect.y - pop_h - 6)
    return pygame.Rect(pop_x, pop_y, pop_w, pop_h)


def draw_material_cards_popup(
    surface: pygame.Surface,
    anchor_rect: pygame.Rect,
    selected_code: str,
    small_font: pygame.font.Font,
    mx: int,
    my: int,
    clicked: bool,
    lang: str,
    tr: dict[str, str],
) -> tuple[str | None, pygame.Rect]:
    cols = 3
    card_w, card_h = 132, 34
    pad = 6
    pop_rect = get_material_popup_rect(surface, anchor_rect)
    pygame.draw.rect(surface, (15, 19, 32), pop_rect, border_radius=8)
    pygame.draw.rect(surface, ACCENT_CYAN, pop_rect, 1, border_radius=8)
    surface.blit(txt(small_font, tr["mat_cards"], CHAMP_COLOR), (pop_rect.x + 10, pop_rect.y + 6))
    picked: str | None = None
    for idx, (m_code, en_name, ru_name, m_mult, m_g, m_col) in enumerate(MATERIALS):
        m_name = ru_name if lang == "RU" else en_name
        c = idx % cols
        r = idx // cols
        cx = pop_rect.x + pad + c * (card_w + pad)
        cy = pop_rect.y + 24 + pad + r * (card_h + pad)
        crect = pygame.Rect(cx, cy, card_w, card_h)
        is_sel = m_code == selected_code
        hover = crect.collidepoint(mx, my)
        pygame.draw.rect(surface, (34, 42, 64) if (is_sel or hover) else (22, 27, 42), crect, border_radius=5)
        pygame.draw.rect(surface, CHAMP_COLOR if is_sel else (ACCENT_CYAN if hover else (65, 75, 100)), crect, 1, border_radius=5)
        pygame.draw.rect(surface, m_col, (crect.x + 5, crect.y + 6, 6, card_h - 12), border_radius=2)
        g_label = "RND" if m_g < 0 else f"{m_g:.1f}G"
        surface.blit(txt(small_font, f"{m_code} {m_name}", TEXT_COLOR), (crect.x + 16, crect.y + 4))
        surface.blit(txt(small_font, f"x{m_mult:.2f} | {g_label}", MUTED_COLOR), (crect.x + 16, crect.y + 18))
        if hover and clicked:
            picked = m_code
    return picked, pop_rect


def run_mission_control() -> None:
    sys.setswitchinterval(0.0005)  # сетевые потоки быстрее получают GIL у рендера
    pygame.init()
    pygame.font.init()
    info = pygame.display.Info()
    width = max(1240, min(info.current_w, START_MAX_W))
    height = max(780, min(info.current_h, START_MAX_H))
    fullscreen = False
    screen = pygame.display.set_mode((width, height), pygame.RESIZABLE)
    lang = "RU"
    launch_mode = "Algorithm"
    pygame.display.set_caption(TRANSLATIONS[lang]["caption"])
    clock = pygame.time.Clock()
    font, small_font = _load_fonts()
    state = MissionState()
    body_idx = 2  # Earth
    material_idx = 8  # ALU
    camera = Camera3D()
    camera.reset(CELESTIAL_BODIES[body_idx][4])
    backdrop = BackdropCache(generate_starfield(count=260, seed=42))
    material_popup_open = False
    manual_target_open = False
    selected_target_body: str | None = None
    target_pulse_until = 0.0
    active_field: str | None = None
    field_rects: dict[str, pygame.Rect] = {}
    clickable_bodies: list[tuple[str, str, int, int, int]] = []
    target_chip_rects: list[tuple[str, pygame.Rect]] = []
    target_bar_rect = pygame.Rect(0, 0, 0, 0)
    scene_layer: pygame.Surface | None = None
    scene_key_cached: tuple | None = None
    scene_bodies: list[tuple[str, str, int, int, int]] = []
    traj_key_cached: tuple | None = None
    traj_cache: tuple = ([], None)
    last_draw_sig: tuple | None = None
    last_draw_t = 0.0
    material_box_rect: pygame.Rect | None = None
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
    def set_target_body(code: str, origin_code: str) -> None:
        nonlocal selected_target_body, target_pulse_until
        tx, ty, tz = get_local_body_center(code, origin_code)
        input_fields["Target X"] = str(int(tx))
        input_fields["Target Y"] = str(int(ty))
        input_fields["Target Z"] = str(int(tz))
        selected_target_body = code
        target_pulse_until = time.monotonic() + 0.65
        state.clear_target()
    def set_target_point(tx: float, ty: float, tz: float) -> None:
        nonlocal selected_target_body, target_pulse_until
        input_fields["Target X"] = str(int(tx))
        input_fields["Target Y"] = str(int(ty))
        input_fields["Target Z"] = str(int(tz))
        selected_target_body = None
        target_pulse_until = time.monotonic() + 0.65
        state.clear_target()
    workers = [
        threading.Thread(target=radar_worker, args=(state,), daemon=True),
        threading.Thread(target=printer_worker, args=(state,), daemon=True),
        threading.Thread(target=parser_worker, args=(state,), daemon=True),
    ]
    for t in workers:
        t.start()
    try:
        while state.running:
            clock.tick(FPS)
            tr = TRANSLATIONS[lang]
            top_h = int(height * 0.68)
            radar_w = width // 2
            bottom_y = top_h
            bottom_h = height - top_h
            zone_w = width // 3
            lang_btn_rect = pygame.Rect(width - 96, 14, 78, 28)
            mode_btn_rect = pygame.Rect(zone_w - 175, bottom_y + 10, 155, 24)
            manual_btn_rect = pygame.Rect(zone_w - 58, bottom_y + 42, 38, 22)
            launch_btn_rect = pygame.Rect(20, height - 48, zone_w - 40, 36)
            mx, my = pygame.mouse.get_pos()
            left_click = False
            is_locked_now = state.planet_locked
            cur_radius = CELESTIAL_BODIES[body_idx][4]
            cur_code = CELESTIAL_BODIES[body_idx][0]
            cur_is_space = cur_code == "Sp"
            events = pygame.event.get()
            had_events = bool(events)
            for event in events:
                if event.type == pygame.QUIT:
                    state.running = False
                elif event.type == pygame.VIDEORESIZE and not fullscreen:
                    new_w = max(1060, event.w)
                    new_h = max(720, event.h)
                    if (new_w, new_h) != (event.w, event.h) or pygame.version.vernum[0] < 2:
                        screen = pygame.display.set_mode((new_w, new_h), pygame.RESIZABLE)
                    else:
                        screen = pygame.display.get_surface()  # pygame 2 уже ресайзнул окно
                    width, height = new_w, new_h
                elif event.type == pygame.KEYDOWN:
                    if event.key == pygame.K_ESCAPE:
                        if material_popup_open:
                            material_popup_open = False
                        elif active_field is not None:
                            active_field = None
                        else:
                            state.running = False
                    elif event.key == pygame.K_F11:
                        fullscreen = not fullscreen
                        flags = pygame.FULLSCREEN if fullscreen else pygame.RESIZABLE
                        screen = pygame.display.set_mode((width, height), flags)
                    elif event.key == pygame.K_r and active_field is None:
                        camera.reset(cur_radius)
                    elif event.key == pygame.K_1 and active_field is None:
                        camera.set_preset(max(500_000.0, cur_radius * 0.25), 1.0)
                    elif event.key == pygame.K_2 and active_field is None:
                        camera.set_preset(max(1_500_000.0, cur_radius * 1.4), 1.0)
                    elif event.key == pygame.K_3 and active_field is None:
                        camera.set_preset(AU_METERS * 8.0, 1.0)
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
                        new_code = CELESTIAL_BODIES[body_idx][0]
                        input_fields["Planet"] = CELESTIAL_BODIES[body_idx][1]
                        camera.reset(CELESTIAL_BODIES[body_idx][4])
                        if selected_target_body is not None:
                            set_target_body(selected_target_body, new_code)
                    elif event.key in (pygame.K_EQUALS, pygame.K_KP_PLUS) and active_field is None:
                        camera.adjust_zoom(1.0)
                    elif event.key in (pygame.K_MINUS, pygame.K_KP_MINUS) and active_field is None:
                        camera.adjust_zoom(-1.0)
                    elif active_field is not None:
                        if event.key == pygame.K_BACKSPACE:
                            input_fields[active_field] = input_fields[active_field][:-1]
                            if active_field.startswith("Target "):
                                selected_target_body = None
                                state.clear_target()
                        elif event.key == pygame.K_RETURN:
                            if active_field == "Planet":
                                code = normalize_planet_code(input_fields["Planet"])
                                if code:
                                    body_idx = next(i for i, b in enumerate(CELESTIAL_BODIES) if b[0] == code)
                                    input_fields["Planet"] = CELESTIAL_BODIES[body_idx][1]
                                    camera.reset(CELESTIAL_BODIES[body_idx][4])
                                    if selected_target_body is not None:
                                        set_target_body(selected_target_body, code)
                            active_field = None
                        elif len(input_fields[active_field]) < 18:
                            if active_field == "Material" and event.unicode.isalpha():
                                input_fields[active_field] += event.unicode.upper()
                            elif active_field == "Planet" and not is_locked_now and event.unicode.isalpha():
                                input_fields[active_field] += event.unicode
                            elif active_field in ("PopSize", "Gens") and event.unicode and event.unicode in "0123456789":
                                input_fields[active_field] += event.unicode
                            elif active_field not in ("Planet", "Material", "PopSize", "Gens") and event.unicode and event.unicode in "0123456789.-":
                                input_fields[active_field] += event.unicode
                                if active_field.startswith("Target "):
                                    selected_target_body = None
                                    state.clear_target()
                elif event.type == pygame.MOUSEWHEEL:
                    if my < top_h and mx < radar_w:
                        mods = pygame.key.get_mods()
                        if mods & pygame.KMOD_SHIFT:
                            step_y = max(1000.0, camera.active_span() * 0.05) * event.y
                            cur_y = _safe_float(input_fields["Target Y"], 0.0)
                            new_y = cur_y + step_y
                            set_target_point(
                                _safe_float(input_fields["Target X"], 0.0),
                                new_y,
                                _safe_float(input_fields["Target Z"], 0.0),
                            )
                        else:
                            camera.adjust_zoom(event.y)
                elif event.type == pygame.MOUSEBUTTONDOWN and event.button == 3:
                    if my < top_h and mx < radar_w and not target_bar_rect.collidepoint(mx, my):
                        picked_body = None
                        for b_code, _, bx, by, br in reversed(clickable_bodies):
                            if math.hypot(mx - bx, my - by) <= br:
                                picked_body = b_code
                                break
                        if picked_body is not None:
                            set_target_body(picked_body, cur_code)
                        else:
                            plane_y = 0.0 if selected_target_body is not None else _safe_float(input_fields["Target Y"], 0.0)
                            wx, wy, wz = camera.screen_to_plane_y(mx, my, plane_y, radar_w, top_h, cur_is_space)
                            set_target_point(wx, wy, wz)
                elif event.type == pygame.MOUSEBUTTONDOWN and event.button == 1:
                    left_click = True
                    if lang_btn_rect.collidepoint(mx, my):
                        lang = "EN" if lang == "RU" else "RU"
                        tr = TRANSLATIONS[lang]
                        pygame.display.set_caption(tr["caption"])
                        continue
                    if mode_btn_rect.collidepoint(mx, my):
                        launch_mode = "Flight" if launch_mode == "Algorithm" else "Algorithm"
                        continue
                    if manual_btn_rect.collidepoint(mx, my):
                        manual_target_open = not manual_target_open
                        continue
                    if material_popup_open and material_box_rect is not None and material_box_rect.collidepoint(mx, my):
                        continue
                    if target_bar_rect.collidepoint(mx, my):
                        for t_code, t_rect in target_chip_rects:
                            if t_rect.collidepoint(mx, my):
                                set_target_body(t_code, cur_code)
                                break
                        continue
                    prev_active = active_field
                    active_field = None
                    clicked_mat = False
                    for name, rect in field_rects.items():
                        if name == "Planet" and is_locked_now:
                            continue
                        if launch_mode == "Flight" and name in ("PopSize", "Gens"):
                            continue
                        if rect.collidepoint(mx, my):
                            active_field = name
                            if name == "Material":
                                clicked_mat = True
                                material_popup_open = not material_popup_open
                            break
                    if not clicked_mat:
                        material_popup_open = False
                    if prev_active == "Planet" and active_field != "Planet":
                        code = normalize_planet_code(input_fields["Planet"])
                        if code:
                            body_idx = next(i for i, b in enumerate(CELESTIAL_BODIES) if b[0] == code)
                            input_fields["Planet"] = CELESTIAL_BODIES[body_idx][1]
                            camera.reset(CELESTIAL_BODIES[body_idx][4])
                            if selected_target_body is not None:
                                set_target_body(selected_target_body, code)
                    if launch_btn_rect.collidepoint(mx, my):
                        material_popup_open = False
                        try:
                            payload, p_idx, m_idx = build_injection_payload(input_fields, launch_mode)
                            body_idx = p_idx
                            material_idx = m_idx
                            input_fields["Planet"] = CELESTIAL_BODIES[body_idx][1]
                            input_fields["Material"] = MATERIALS[material_idx][0]
                            state.start_new_run(payload, launch_mode)
                        except (ValueError, OverflowError) as exc:
                            state.set_error(str(exc))
                        continue
                    if my < top_h and mx < radar_w and active_field is None:
                        camera.dragging = True
                        camera.last_pos = (mx, my)
                elif event.type == pygame.MOUSEBUTTONUP and event.button == 1:
                    camera.dragging = False
                elif event.type == pygame.MOUSEMOTION:
                    camera.drag_to(event.pos[0], event.pos[1])
            snap = state.snapshot()
            now_t = time.monotonic()
            draw_sig = (
                snap["version"], mx, my, width, height, lang, launch_mode, active_field,
                material_popup_open, manual_target_open, selected_target_body, body_idx,
                camera.yaw, camera.pitch, camera.zoom, camera.base_bound, camera.dragging,
                tuple(input_fields.values()),
            )
            # Ничего не изменилось -> не рисуем: поток сети не конкурирует с рендером за GIL
            if (
                not had_events
                and draw_sig == last_draw_sig
                and now_t >= target_pulse_until
                and now_t - last_draw_t < 0.5
            ):
                continue
            last_draw_sig = draw_sig
            last_draw_t = now_t
            is_sleeping = bool(snap["sleeping"])
            planet_locked = bool(snap["planet_locked"])
            live_target_pos: tuple[float, float, float] | None = snap["target_pos"]  # type: ignore[assignment]
            trajectories: dict[int, Trajectory] = snap["trajectories"]  # type: ignore[assignment]
            medians: list[float] = snap["medians"]  # type: ignore[assignment]
            cur_max_gens: int = snap["max_generations"]  # type: ignore[assignment]
            champion: dict[str, object] = snap["champion"]  # type: ignore[assignment]
            status_key: str = snap["status_key"]  # type: ignore[assignment]
            status_err: str | None = snap["status_err"]  # type: ignore[assignment]
            if status_key == "input_err" and status_err:
                cur_status = tr["input_err"].format(err=status_err)
            else:
                cur_status = tr.get(status_key, status_key)
            body_code, en_name, ru_name, body_grav, body_radius, _, _, _, _, _, _, _, _ = (
                CELESTIAL_BODIES[body_idx]
            )
            body_name = ru_name if lang == "RU" else en_name
            is_space = body_code == "Sp"
            active_bound = camera.active_span()
            radar_rect = pygame.Rect(0, 0, radar_w, top_h)
            screen.set_clip(radar_rect)
            scene_key = (
                camera.yaw, camera.pitch, camera.zoom, camera.base_bound,
                body_code, selected_target_body, lang, radar_w, top_h,
            )
            if scene_layer is None or scene_key != scene_key_cached:
                scene_layer = pygame.Surface((radar_w, top_h))
                scene_layer.blit(backdrop.get_surface(radar_w, top_h), (0, 0))
                scene_bodies = draw_solar_system_3d(
                    surface=scene_layer,
                    camera=camera,
                    origin_code=body_code,
                    selected_target_body=selected_target_body,
                    radar_w=radar_w,
                    top_h=top_h,
                    is_space=is_space,
                    small_font=small_font,
                    lang=lang,
                    tr=tr,
                )
                _draw_axes(scene_layer, camera, active_bound, radar_w, top_h, is_space, font, tr)
                scene_key_cached = scene_key
            clickable_bodies = scene_bodies
            screen.blit(scene_layer, (0, 0))
            in_radar = (
                radar_rect.collidepoint(mx, my)
                and not target_bar_rect.collidepoint(mx, my)
                and not camera.dragging
            )
            if in_radar:
                hover_body = None
                for b_code, b_name, bx, by, br in reversed(clickable_bodies):
                    if math.hypot(mx - bx, my - by) <= br:
                        hover_body = (b_code, b_name, bx, by, br)
                        break
                if hover_body is not None:
                    _, b_name, bx, by, br = hover_body
                    pygame.draw.circle(screen, ACCENT_CYAN, (bx, by), min(60, br + 3), 2)
                    hint = tr["rmb_planet"].format(name=b_name)
                    screen.blit(txt(small_font, hint, ACCENT_CYAN), (mx + 14, my - 18))
                else:
                    plane_y = 0.0 if selected_target_body is not None else _safe_float(input_fields["Target Y"], 0.0)
                    hx, hy, hz = camera.screen_to_plane_y(mx, my, plane_y, radar_w, top_h, is_space)
                    hsx, hsy = camera.project(hx, hy, hz, radar_w, top_h, is_space)
                    hsx_0, hsy_0 = camera.project(hx, 0.0, hz, radar_w, top_h, is_space)
                    pygame.draw.line(screen, (0, 150, 185), (hsx_0, hsy_0), (hsx, hsy), 1)
                    pygame.draw.circle(screen, (0, 150, 185), (hsx_0, hsy_0), 4, 1)
                    pygame.draw.circle(screen, ACCENT_CYAN, (hsx, hsy), 7, 1)
                    hint = tr["rmb_hint"].format(
                        x=format_distance(hx, lang),
                        y=format_distance(hy, lang),
                        z=format_distance(hz, lang),
                    )
                    screen.blit(txt(small_font, hint, ACCENT_CYAN), (mx + 12, my - 18))
            if live_target_pos is not None and not is_sleeping:
                preview_target = live_target_pos
                is_preview = False
            else:
                preview_target = (
                    _safe_float(input_fields["Target X"], 0.0),
                    _safe_float(input_fields["Target Y"], 0.0),
                    _safe_float(input_fields["Target Z"], 0.0),
                )
                is_preview = True
            if preview_target is not None:
                px_t, py_t, pz_t = preview_target
                tx, ty = camera.project(px_t, py_t, pz_t, radar_w, top_h, is_space)
                rad_sq = px_t ** 2 + pz_t ** 2
                if not is_space and rad_sq <= body_radius * body_radius:
                    surf_y = math.sqrt(max(0.0, body_radius * body_radius - rad_sq)) - body_radius
                else:
                    surf_y = 0.0
                tx_g, ty_g = camera.project(px_t, surf_y, pz_t, radar_w, top_h, is_space)
                line_col = (210, 80, 80) if not is_preview else (175, 70, 85)
                pygame.draw.line(screen, line_col, (tx_g, ty_g), (tx, ty), 1)
                pygame.draw.circle(screen, line_col, (tx_g, ty_g), 4, 1)
                pygame.draw.circle(screen, (255, 65, 65), (tx, ty), 9, 2)
                pygame.draw.circle(screen, (255, 255, 255), (tx, ty), 2)
                now = time.monotonic()
                if now < target_pulse_until:
                    prog = 1.0 - (target_pulse_until - now) / 0.65
                    pulse_r = int(10 + prog * 28)
                    pygame.draw.circle(screen, ACCENT_CYAN, (tx, ty), pulse_r, 2)
                if selected_target_body is not None and selected_target_body in TARGET_NAME_MAP:
                    t_en, t_ru = TARGET_NAME_MAP[selected_target_body]
                    t_lbl = f"{tr['target']}: {t_ru if lang == 'RU' else t_en}"
                else:
                    t_lbl = f"{tr['target']} ({format_distance(px_t, lang)}, {format_distance(py_t, lang)}, {format_distance(pz_t, lang)})"
                screen.blit(txt(small_font, t_lbl, ERROR_COLOR), (tx + 12, ty - 8))
            traj_key = (
                snap["traj_version"], camera.yaw, camera.pitch, camera.zoom, camera.base_bound,
                radar_w, top_h, is_space,
            )
            if traj_key != traj_key_cached:
                traj_cache = _project_trajectories(camera, trajectories, radar_w, top_h, is_space)
                traj_key_cached = traj_key
            other_trajs, leader_pts = traj_cache
            for dim_color, color, s_pts in other_trajs:
                pygame.draw.lines(screen, dim_color, False, s_pts, 1)
                pygame.draw.circle(screen, color, s_pts[-1], 2)
            if leader_pts and len(leader_pts) > 1:
                pygame.draw.lines(screen, (180, 120, 20), False, leader_pts, 5)
                pygame.draw.lines(screen, CHAMP_COLOR, False, leader_pts, 2)
                lx, ly = leader_pts[-1]
                px_prev, py_prev = leader_pts[-2]
                ang = math.atan2(ly - py_prev, lx - px_prev)
                nose = (lx + int(math.cos(ang) * 10), ly + int(math.sin(ang) * 10))
                left_w = (lx + int(math.cos(ang + 2.45) * 6), ly + int(math.sin(ang + 2.45) * 6))
                right_w = (lx + int(math.cos(ang - 2.45) * 6), ly + int(math.sin(ang - 2.45) * 6))
                pygame.draw.circle(screen, (255, 140, 40), (lx, ly), 5)
                pygame.draw.polygon(screen, CHAMP_COLOR, [nose, left_w, right_w])
            target_chip_rects, target_bar_rect = draw_target_chip_bar(
                screen,
                radar_rect,
                body_code,
                selected_target_body,
                small_font,
                mx,
                my,
                lang,
                tr,
            )
            screen.set_clip(None)
            sleep_tag = tr["sleeping"] if is_sleeping else tr["live"]
            screen.blit(
                txt(small_font, tr["radar_header"].format(sleep=sleep_tag), (0, 255, 200)),
                (14, 14),
            )
            screen.blit(
                txt(font, tr["body_span"].format(name=body_name, grav=body_grav, span=active_bound), CHAMP_COLOR),
                (14, 34),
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
                tr=tr,
            )
            pygame.draw.rect(screen, (26, 36, 58), lang_btn_rect, border_radius=6)
            pygame.draw.rect(screen, ACCENT_CYAN, lang_btn_rect, 1, border_radius=6)
            lang_lbl = txt(small_font, f"LANG: {lang}", TEXT_COLOR)
            screen.blit(
                lang_lbl,
                (
                    lang_btn_rect.x + (lang_btn_rect.width - lang_lbl.get_width()) // 2,
                    lang_btn_rect.y + (lang_btn_rect.height - lang_lbl.get_height()) // 2,
                ),
            )
            pygame.draw.rect(screen, PANEL_BG, (0, bottom_y, width, bottom_h))
            pygame.draw.line(surface=screen, color=(40, 48, 68), start_pos=(0, bottom_y), end_pos=(width, bottom_y), width=3)
            pygame.draw.line(screen, (40, 48, 68), (zone_w, bottom_y), (zone_w, height), 1)
            pygame.draw.line(screen, (40, 48, 68), (zone_w * 2, bottom_y), (zone_w * 2, height), 1)
            screen.blit(txt(font, tr["sys_cfg"], MUTED_COLOR), (20, bottom_y + 12))
            mode_fill = (68, 42, 108) if launch_mode == "Flight" else (24, 48, 72)
            mode_border = CHAMP_COLOR if launch_mode == "Flight" else ACCENT_CYAN
            pygame.draw.rect(screen, mode_fill, mode_btn_rect, border_radius=5)
            pygame.draw.rect(screen, mode_border, mode_btn_rect, 1, border_radius=5)
            mode_txt = txt(small_font, f"{tr['mode_label']} {launch_mode}", TEXT_COLOR)
            screen.blit(
                mode_txt,
                (
                    mode_btn_rect.x + (mode_btn_rect.width - mode_txt.get_width()) // 2,
                    mode_btn_rect.y + (mode_btn_rect.height - mode_txt.get_height()) // 2,
                ),
            )
            tx_cur = _safe_float(input_fields["Target X"], 0.0)
            ty_cur = _safe_float(input_fields["Target Y"], 0.0)
            tz_cur = _safe_float(input_fields["Target Z"], 0.0)
            dist_cur = math.sqrt(tx_cur * tx_cur + ty_cur * ty_cur + tz_cur * tz_cur)
            tgt_box = pygame.Rect(20, bottom_y + 40, zone_w - 84, 24)
            pygame.draw.rect(screen, (14, 20, 34), tgt_box, border_radius=4)
            pygame.draw.rect(screen, ERROR_COLOR if selected_target_body else ACCENT_CYAN, tgt_box, 1, border_radius=4)
            if selected_target_body is not None and selected_target_body in TARGET_NAME_MAP:
                t_en, t_ru = TARGET_NAME_MAP[selected_target_body]
                t_name = t_ru if lang == "RU" else t_en
                tgt_summary = f"{tr['target_label']} {t_name} ({format_distance(dist_cur, lang)})"
            else:
                tgt_summary = f"{tr['target_label']} ({format_distance(tx_cur, lang)}, {format_distance(ty_cur, lang)}, {format_distance(tz_cur, lang)})"
            screen.blit(txt(small_font, tgt_summary, TEXT_COLOR), (tgt_box.x + 8, tgt_box.y + 5))
            pygame.draw.rect(screen, (36, 52, 82) if manual_target_open else (22, 28, 44), manual_btn_rect, border_radius=4)
            pygame.draw.rect(screen, ACCENT_CYAN if manual_target_open else (70, 85, 115), manual_btn_rect, 1, border_radius=4)
            m_lbl = txt(small_font, tr["manual_btn"], TEXT_COLOR)
            screen.blit(
                m_lbl,
                (
                    manual_btn_rect.x + (manual_btn_rect.width - m_lbl.get_width()) // 2,
                    manual_btn_rect.y + (manual_btn_rect.height - m_lbl.get_height()) // 2,
                ),
            )
            start_x = 20
            start_y = bottom_y + 72
            col_w = zone_w // 2
            field_rects.clear()
            visible_fields = [
                (k, v)
                for k, v in input_fields.items()
                if manual_target_open or not k.startswith("Target ")
            ]
            row_step = 25 if manual_target_open else 29
            for idx, (field_name, value) in enumerate(visible_fields):
                c = idx % 2
                r = idx // 2
                x_pos = start_x + (c * col_w)
                y_pos = start_y + (r * row_step)
                disp_label = tr.get(f"field_{field_name}", field_name)
                is_disabled = launch_mode == "Flight" and field_name in ("PopSize", "Gens")
                lbl_col = (95, 100, 120) if is_disabled else TEXT_COLOR
                screen.blit(txt(small_font, f"{disp_label}:", lbl_col), (x_pos, y_pos + 3))
                input_rect = pygame.Rect(x_pos + 96, y_pos, col_w - 110, 21)
                field_rects[field_name] = input_rect
                is_field_locked = field_name == "Planet" and planet_locked
                box_color = (
                    (40, 42, 54)
                    if is_disabled
                    else (
                        (140, 110, 45)
                        if is_field_locked
                        else (LINE_COLOR if active_field == field_name else (60, 60, 80))
                    )
                )
                pygame.draw.rect(screen, box_color, input_rect, 1)
                shown_val = "1" if is_disabled else value
                val_col = (105, 110, 130) if is_disabled else (CHAMP_COLOR if is_field_locked else (255, 255, 255))
                screen.blit(txt(small_font, shown_val, val_col), (input_rect.x + 5, input_rect.y + 3))
            btn_color = (0, 180, 100) if launch_btn_rect.collidepoint(mx, my) else (0, 120, 70)
            pygame.draw.rect(screen, btn_color, launch_btn_rect)
            pygame.draw.rect(screen, LINE_COLOR, launch_btn_rect, 1)
            btn_label = tr["ignite_flight"] if launch_mode == "Flight" else tr["ignite_btn"]
            btn_text = txt(font, btn_label, (255, 255, 255))
            screen.blit(
                btn_text,
                (
                    launch_btn_rect.x + (launch_btn_rect.width - btn_text.get_width()) // 2,
                    launch_btn_rect.y + 10,
                ),
            )
            center_x = zone_w + 20
            screen.blit(txt(font, tr["telemetry"], MUTED_COLOR), (center_x, bottom_y + 14))
            log_rect = pygame.Rect(center_x, bottom_y + 44, zone_w - 40, height - bottom_y - 68)
            pygame.draw.rect(screen, (10, 10, 14), log_rect)
            pygame.draw.rect(screen, (28, 34, 48), log_rect, 1)
            screen.blit(
                txt(font, tr["core_engine"].format(status=cur_status), CHAMP_COLOR),
                (log_rect.x + 15, log_rect.y + 15),
            )
            screen.blit(
                txt(font, tr["gen_row"].format(cur=len(medians), mx=1 if launch_mode == "Flight" else cur_max_gens), TEXT_COLOR),
                (log_rect.x + 15, log_rect.y + 45),
            )
            if medians:
                screen.blit(
                    txt(font, tr["med_row"].format(val=medians[-1]), LINE_COLOR),
                    (log_rect.x + 15, log_rect.y + 75),
                )
                bar_str = _make_bar(medians[-1], 25)
                screen.blit(
                    txt(font, tr["trend_row"].format(bar=bar_str), LINE_COLOR),
                    (log_rect.x + 15, log_rect.y + 105),
                )
            right_x = (zone_w * 2) + 20
            is_final = bool(champion["IsFinal"])
            title_color = CHAMP_COLOR if is_final else MUTED_COLOR
            title_str = tr["champ_matrix"] if is_final else tr["leader_matrix"]
            screen.blit(txt(font, title_str, title_color), (right_x, bottom_y + 14))
            card_rect = pygame.Rect(right_x, bottom_y + 44, zone_w - 40, height - bottom_y - 68)
            card_bg = CHAMPION_CARD_BG if is_final else CARD_BG
            pygame.draw.rect(screen, card_bg, card_rect)
            pygame.draw.rect(screen, title_color, card_rect, 1)
            miss_val = champion["MissDistance"]
            miss_str = "N/A" if miss_val is None else f"{float(miss_val):.2f} {tr['m']}"
            rows = [
                (tr["miss_dist"], miss_str, (255, 100, 100) if not is_final else CHAMP_COLOR),
                (tr["hull_mat"], resolve_material(float(champion["GLimit"]), lang), ACCENT_CYAN),
                (tr["body_mass"], f"{float(champion['Mass']):.1f} kg", TEXT_COLOR),
                (tr["pitch"], f"{float(champion['Pitch']):.2f} {tr['deg']}", TEXT_COLOR),
                (tr["yaw"], f"{float(champion['Yaw']):.2f} {tr['deg']}", TEXT_COLOR),
                (tr["fuel1"], f"{float(champion['Fuel1']):.1f} kg", LINE_COLOR),
                (tr["fuel2"], f"{float(champion['Fuel2']):.1f} kg", LINE_COLOR),
                (tr["burn1"], f"{float(champion['Burn1']):.1f} kg/s", LINE_COLOR),
                (tr["burn2"], f"{float(champion['Burn2']):.1f} kg/s", LINE_COLOR),
            ]
            for idx, (label, val, val_color) in enumerate(rows):
                screen.blit(txt(font, label, TEXT_COLOR), (card_rect.x + 15, card_rect.y + 10 + (idx * 20)))
                screen.blit(txt(font, val, val_color), (card_rect.x + 165, card_rect.y + 10 + (idx * 20)))
            if material_popup_open and "Material" in field_rects:
                picked_mat, material_box_rect = draw_material_cards_popup(
                    screen,
                    field_rects["Material"],
                    input_fields["Material"].strip().upper(),
                    small_font,
                    mx,
                    my,
                    left_click,
                    lang,
                    tr,
                )
                if picked_mat is not None:
                    material_idx = next(i for i, m in enumerate(MATERIALS) if m[0] == picked_mat)
                    input_fields["Material"] = picked_mat
                    material_popup_open = False
            else:
                material_box_rect = None
            pygame.display.flip()
    finally:
        state.running = False
        pygame.quit()
        sys.exit(0)
if __name__ == "__main__":
    run_mission_control()