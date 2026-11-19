import socket
import pygame
import sys
import threading
import time
import math
import zlib
from rich.console import Console

console = Console()


# --- ПОТОКОВОЕ СЖАТИЕ (АНАЛОГ GO compress/flate + TCP_NODELAY) ---
class CompressedSocket:
    def __init__(self, sock):
        self.sock = sock
        self.sock.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
        self.compressor = zlib.compressobj(level=1, wbits=-zlib.MAX_WBITS)
        self.decompressor = zlib.decompressobj(wbits=-zlib.MAX_WBITS)
        self.buffer = b""

    def send_line(self, text: str):
        data = text.encode('utf-8')
        compressed = self.compressor.compress(data) + self.compressor.flush(zlib.Z_SYNC_FLUSH)
        self.sock.sendall(compressed)

    def readline(self) -> str:
        while b"\n" not in self.buffer:
            chunk = self.sock.recv(4096)
            if not chunk:
                if self.buffer:
                    line = self.buffer
                    self.buffer = b""
                    return line.decode('utf-8', errors='ignore')
                return ""
            self.buffer += self.decompressor.decompress(chunk)

        line, self.buffer = self.buffer.split(b"\n", 1)
        return line.decode('utf-8', errors='ignore') + "\n"


# --- ИНИЦИАЛИЗАЦИЯ И ПОЛНОЭКРАННЫЙ РЕЖИМ ---
pygame.init()
pygame.font.init()

info_object = pygame.display.Info()
WIDTH, HEIGHT = info_object.current_w, info_object.current_h

screen = pygame.display.set_mode((WIDTH, HEIGHT), pygame.FULLSCREEN)
pygame.display.set_caption("🛸 Core Global 3D Mission Control")
clock = pygame.time.Clock()
font = pygame.font.SysFont("Courier", 15)
font_bold = pygame.font.SysFont("Courier", 16, bold=True)

# --- ГЕОМЕТРИЯ ЭКРАНА ---
TOP_PANEL_HEIGHT = int(HEIGHT * 0.70)
RADAR_WIDTH = WIDTH // 2
BOTTOM_PANEL_START_Y = TOP_PANEL_HEIGHT
BOTTOM_PANEL_HEIGHT = HEIGHT - TOP_PANEL_HEIGHT

# --- ЦВЕТОВАЯ ПАЛИТРА ---
BG_COLOR = (12, 12, 18)
GRID_COLOR = (25, 25, 35)
TEXT_COLOR = (240, 240, 245)
LINE_COLOR = (0, 255, 150)
CHAMP_COLOR = (255, 215, 0)
PARSER_BG = (18, 18, 26)
COLORS = [
    (255, 80, 80), (80, 255, 120), (80, 140, 255),
    (255, 220, 80), (220, 80, 255), (0, 230, 255)
]

# --- СПРАВОЧНИК ПЛАНЕТ ---
PLANETS_LIST = [
    ("Me", "Mercury", 3.70),
    ("Ve", "Venus", 8.87),
    ("Ea", "Earth", 9.81),
    ("Mo", "Moon", 1.62),
    ("Ma", "Mars", 3.71),
    ("Ju", "Jupiter", 24.79),
    ("Sa", "Saturn", 10.44),
    ("Ur", "Uranus", 8.87),
    ("Ne", "Neptune", 11.15),
    ("Sp", "Space", 0.00),
]
planet_idx = 2  # Earth по умолчанию

# --- ПАРАМЕТРЫ 3D КАМЕРЫ ---
DEFAULT_PITCH = -0.4
DEFAULT_YAW = 0.6
DEFAULT_ZOOM = 1.2

cam_pitch = DEFAULT_PITCH
cam_yaw = DEFAULT_YAW
cam_zoom = DEFAULT_ZOOM
is_dragging = False
last_mouse_pos = (0, 0)

# --- ГЛОБАЛЬНЫЕ ДАННЫЕ И МЬЮТЕКС ---
data_lock = threading.Lock()

system_running = True
radar_active = True
printer_active = True

target_phys_x, target_phys_y, target_phys_z = None, None, None
trajectories_dict = {}
incoming_generation = {}

max_generations = 100
median_history = []

champion_stats = {
    "Pitch": "0.00°", "Yaw": "0.00°", "Fuel1": "0.0 kg", "Fuel2": "0.0 kg",
    "Burn1": "0.0 kg/s", "Burn2": "0.0 kg/s", "Mass": "0.0 kg", "MissDistance": "N/A",
    "IsFinal": False
}

input_fields = {
    "Planet": "Ea", "Target X": "500000", "Target Y": "500000", "Target Z": "500000",
    "PopSize": "100", "Gens": "100", "Pitch": "55.0",
    "Yaw": "35.0", "Fuel 1": "30.0", "Fuel 2": "15.0",
    "Burn 1": "5.0", "Burn 2": "3.5", "BodyMass": "15.0"
}

active_field = None
field_rects = {}
status_message = "READY TO INJECT CONFIG"

trigger_injection = False
injection_data = ""


# --- ПРОЕКЦИЯ 3D -> 2D ---
def project_3d(x, y, z, max_bound):
    norm = 1.0 if (max_bound is None or math.isnan(max_bound) or max_bound <= 0.0) else float(max_bound)

    x = 0.0 if math.isnan(x) or math.isinf(x) else x
    y = 0.0 if math.isnan(y) or math.isinf(y) else y
    z = 0.0 if math.isnan(z) or math.isinf(z) else z

    nx = (x / norm) * 260 - 130
    nz = (z / norm) * 260 - 130
    ny = (y / norm) * 260 - 130

    x1 = nx * math.cos(cam_yaw) - nz * math.sin(cam_yaw)
    z1 = nx * math.sin(cam_yaw) + nz * math.cos(cam_yaw)
    y2 = ny * math.cos(cam_pitch) - z1 * math.sin(cam_pitch)

    screen_x = int(RADAR_WIDTH // 2 + x1 * cam_zoom)
    screen_y = int(TOP_PANEL_HEIGHT // 2 - y2 * cam_zoom)
    return screen_x, screen_y


# --- ПОТОК 1: RADAR DISPATCHER ---
def radar_worker():
    global target_phys_x, target_phys_y, target_phys_z, trajectories_dict, incoming_generation, radar_active
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    try:
        s.connect(("localhost", 8800))
        s.sendall(b"I|AM|VISUALIZATION\n")
        cs = CompressedSocket(s)
        target_synced = False

        while system_running and radar_active:
            line = cs.readline()
            if not line:
                break
            line = line.strip()

            if line == "FINISHWORKING":
                radar_active = False
                break

            if line.startswith("TARGET|") and not target_synced:
                parts = line.split("|")
                with data_lock:
                    target_phys_x = float(parts[1])
                    target_phys_y = float(parts[2])
                    target_phys_z = float(parts[3]) if len(parts) > 3 else 0.0
                cs.send_line("READY\n")
                target_synced = True
                continue

            if line.startswith("ROCKET_ID|"):
                parts = line.split("|")
                try:
                    rocket_id = int(parts[1])
                    csv_points = parts[2]
                    phys_points = []
                    for pt in csv_points.split(";"):
                        if "," in pt:
                            coords = pt.split(",")
                            phys_points.append((
                                float(coords[0]),
                                float(coords[1]),
                                float(coords[2]) if len(coords) > 2 else 0.0
                            ))

                    if phys_points:
                        with data_lock:
                            incoming_generation[rocket_id] = (COLORS[(rocket_id - 1) % len(COLORS)], phys_points)
                except (ValueError, IndexError):
                    continue

            if line == "END_OF_GENERATION":
                with data_lock:
                    trajectories_dict = incoming_generation.copy()
                    incoming_generation.clear()
                cs.send_line("NEXT_GEN_READY\n")

    except Exception as e:
        console.print(f"[red][RADAR ERROR][/red] {e}")
    finally:
        s.close()


# --- ПОТОК 2: METRICS LOG PRINTER ---
def printer_worker():
    global max_generations, median_history, printer_active, champion_stats
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    try:
        s.connect(("localhost", 8800))
        s.sendall(b"I|AM|PRINTER\n")
        cs = CompressedSocket(s)
        specs_synced = False

        while system_running and printer_active:
            line = cs.readline()
            if not line:
                break
            line = line.strip()

            if line == "FINISHWORKING":
                printer_active = False
                break
            if not line or "|" not in line:
                continue

            parts = line.split("|")
            if parts[0] == "CHARACTERISTICS" and not specs_synced:
                with data_lock:
                    max_generations = int(parts[1])
                specs_synced = True
                continue
            elif parts[0] == "MEDIAN":
                median_val = float(parts[1])
                with data_lock:
                    median_history.append(median_val)
                filled = max(1, min(20, int(500 / (median_val + 1))))
                bar = "█" * filled + "░" * (20 - filled)
                console.print(f"📉 [cyan][GLOBAL LOG][/cyan] Gen {len(median_history):>3}: Median {median_val:8.2f} |[green]{bar}[/green]|")
            elif parts[0] in ("GENERATION_CHAMPION", "CHAMPION"):
                with data_lock:
                    champion_stats["Pitch"] = f"{float(parts[1]):.2f}°"
                    champion_stats["Yaw"] = f"{float(parts[2]):.2f}°"
                    champion_stats["Fuel1"] = f"{float(parts[3]):.1f} kg"
                    champion_stats["Fuel2"] = f"{float(parts[4]):.1f} kg"
                    champion_stats["Burn1"] = f"{float(parts[5]):.1f} kg/s"
                    champion_stats["Burn2"] = f"{float(parts[6]):.1f} kg/s"
                    champion_stats["Mass"] = f"{float(parts[7]):.1f} kg"
                    champion_stats["MissDistance"] = f"{float(parts[11]):.2f} m"
                    champion_stats["IsFinal"] = (parts[0] == "CHAMPION")
                if parts[0] == "CHAMPION":
                    printer_active = False

    except Exception as e:
        console.print(f"[red][PRINTER ERROR][/red] {e}")
    finally:
        s.close()


# --- ПОТОК 3: CONFIG INJECTOR ---
def parser_worker():
    global trigger_injection, status_message
    while system_running:
        if trigger_injection:
            s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            try:
                s.connect(("localhost", 8800))
                s.sendall(b"I|AM|PARSER\n")
                cs = CompressedSocket(s)
                with data_lock:
                    payload = injection_data
                cs.send_line(payload)
                with data_lock:
                    status_message = "ENGINE RUNNING"
            except Exception as e:
                with data_lock:
                    status_message = f"ERROR: {e}"
            finally:
                s.close()
                trigger_injection = False
        time.sleep(0.05)

# --- ЗАПУСК ФОНОВЫХ ПОТОКОВ (ТОЛЬКО ОДИН РАЗ!) ---
threading.Thread(target=radar_worker, daemon=True).start()
threading.Thread(target=printer_worker, daemon=True).start()
threading.Thread(target=parser_worker, daemon=True).start()

# --- ПРЯМОУГОЛЬНИК КНОПКИ ЗАПУСКА ---
ZONE_WIDTH = WIDTH // 3
launch_btn_rect = pygame.Rect(20, HEIGHT - 55, ZONE_WIDTH - 40, 38)

# --- ГЛАВНЫЙ ЦИКЛ ОБРАБОТКИ СОБЫТИЙ И ОТРИСОВКИ ---
while system_running:
    screen.fill(BG_COLOR)
    mx, my = pygame.mouse.get_pos()

    # 📋 Перехват ввода пользователя (клавиатура и клики мыши)
    for event in pygame.event.get():
        if event.type == pygame.QUIT:
            system_running = False

        elif event.type == pygame.KEYDOWN:
            if event.key == pygame.K_ESCAPE:
                system_running = False

            # Сброс камеры по клавише R (если не вводим текст)
            elif event.key == pygame.K_r and active_field is None:
                cam_pitch = DEFAULT_PITCH
                cam_yaw = DEFAULT_YAW
                cam_zoom = DEFAULT_ZOOM

            # Зум клавишами + / - работает только если поле ввода не активно
            # Переключение планеты стрелками влево/вправо
            elif event.key in (pygame.K_LEFT, pygame.K_RIGHT) and (active_field is None or active_field == "Planet"):
                step = -1 if event.key == pygame.K_LEFT else 1
                planet_idx = (planet_idx + step) % len(PLANETS_LIST)
                input_fields["Planet"] = PLANETS_LIST[planet_idx][0]
            elif (event.key == pygame.K_EQUALS or event.key == pygame.K_KP_PLUS) and active_field is None:
                cam_zoom = min(5.0, cam_zoom + 0.1)
            elif (event.key == pygame.K_MINUS or event.key == pygame.K_KP_MINUS) and active_field is None:
                cam_zoom = max(0.2, cam_zoom - 0.1)

            # Обработка ввода текста в активное поле
            elif active_field is not None:
                if event.key == pygame.K_BACKSPACE:
                    input_fields[active_field] = input_fields[active_field][:-1]
                elif event.key == pygame.K_RETURN:
                    active_field = None
                else:
                    if len(input_fields[active_field]) < 12:
                        if active_field == "Planet":
                            if event.unicode.isalpha():
                                input_fields[active_field] += event.unicode
                        else:
                            if event.unicode in "0123456789.-":
                                input_fields[active_field] += event.unicode

        elif event.type == pygame.MOUSEWHEEL:
            # Зум колёсиком мыши в зоне радара
            if my < TOP_PANEL_HEIGHT and mx < RADAR_WIDTH:
                cam_zoom = max(0.2, min(5.0, cam_zoom + event.y * 0.1))

        elif event.type == pygame.MOUSEBUTTONDOWN:
            if event.button == 1:
                active_field = None
                for field_name, rect in field_rects.items():
                    if rect.collidepoint(mx, my):
                        active_field = field_name

                # Клик по кнопке инжекции параметров
                if launch_btn_rect.collidepoint(mx, my) and not trigger_injection:
                    try:
                        planet_val = input_fields["Planet"].strip()
                        planet_found = False

                        # Синхронизируем индекс планеты для отображения в HUD
                        for idx_p, (code_p, _, _) in enumerate(PLANETS_LIST):
                            if code_p.lower() == planet_val.lower():
                                planet_idx = idx_p
                                planet_val = code_p
                                input_fields["Planet"] = code_p
                                planet_found = True
                                break

                        if not planet_found:
                            raise ValueError("Unknown planet code! Use Me, Ve, Ea, Mo, Ma, Ju, Sa, Ur, Ne, Sp")

                        # 1. Считываем и проверяем целые числа
                        tgt_x = int(input_fields["Target X"])
                        tgt_y = int(input_fields["Target Y"])
                        tgt_z = int(input_fields["Target Z"])
                        pop_size = int(input_fields["PopSize"])
                        gens_count = int(input_fields["Gens"])

                        if (planet_val != "Sp" and tgt_y < 0) or pop_size <= 0 or gens_count <= 0:
                            raise ValueError("Height (>=0), size, and generations must be positive!")

                        # 2. Считываем ТТХ двухступенчатой ракеты (float)
                        pitch_val = float(input_fields["Pitch"])
                        yaw_val = float(input_fields["Yaw"])
                        fuel1_val = float(input_fields["Fuel 1"])
                        fuel2_val = float(input_fields["Fuel 2"])
                        burn1_val = float(input_fields["Burn 1"])
                        burn2_val = float(input_fields["Burn 2"])
                        mass_val = float(input_fields["BodyMass"])

                        if fuel1_val < 0 or fuel2_val < 0 or burn1_val <= 0 or burn2_val <= 0 or mass_val <= 0:
                            raise ValueError("Mass, fuel, and burn rates must be positive!")

                        # --- ДИНАМИЧЕСКИЙ РАСЧЕТ ЭФФЕКТИВНОСТИ ДВИГАТЕЛЯ ---
                        gravity_map = {code: grav for code, _, grav in PLANETS_LIST}
                        g_current = gravity_map.get(planet_val, 9.81)

                        total_mass = mass_val + fuel1_val + fuel2_val
                        calculated_eff = (total_mass * g_current / burn1_val) * 1.5 if g_current > 0 else 1500.0
                        calculated_eff = max(500.0, min(2500.0, calculated_eff))

                        # Строгое формирование пакета для Go-сервера
                        line1 = f"{planet_val}|{tgt_x}|{tgt_y}|{tgt_z}\n"
                        line2 = f"{pitch_val}|{yaw_val}|{fuel1_val}|{fuel2_val}|{burn1_val}|{burn2_val}|{mass_val}|{calculated_eff:.2f}\n"
                        line3 = f"{pop_size}|{gens_count}\n"

                        with data_lock:
                            injection_data = line1 + line2 + line3
                            status_message = "TRANSMITTING DATA MATRIX..."
                        trigger_injection = True

                    except ValueError as e:
                        with data_lock:
                            status_message = f"INPUT ERROR: {str(e) if ('must' in str(e) or 'planet' in str(e)) else 'Enter valid numbers only!'}"

                # Проверяем клик в зоне 3D радара для старта вращения сцены
                if my < TOP_PANEL_HEIGHT and mx < RADAR_WIDTH:
                    is_dragging = True
                    last_mouse_pos = (mx, my)

        elif event.type == pygame.MOUSEBUTTONUP:
            if event.button == 1:
                is_dragging = False

        elif event.type == pygame.MOUSEMOTION:
            if is_dragging:
                last_mx, last_my = last_mouse_pos
                dx = mx - last_mx
                dy = my - last_my

                cam_yaw += dx * 0.007
                cam_pitch = max(-math.pi / 2, min(math.pi / 2, cam_pitch + dy * 0.007))
                last_mouse_pos = (mx, my)

    # Безопасный экспорт данных из фоновых сетевых потоков через мьютекс
    with data_lock:
        cur_target_x, cur_target_y, cur_target_z = target_phys_x, target_phys_y, target_phys_z
        cur_trajectories = trajectories_dict.copy()
        cur_medians = median_history.copy()
        cur_max_gens = max_generations
        cur_champion = champion_stats.copy()
        cur_status = status_message

    # Фиксированный масштаб сцены по координатам цели (чтобы цель не прыгала по экрану)
    max_bound = 1000.0
    if cur_target_x is not None:
        max_bound = max(max_bound, abs(cur_target_x), abs(cur_target_y), abs(cur_target_z))
    else:
        try:
            max_bound = max(
                max_bound,
                abs(float(input_fields["Target X"])),
                abs(float(input_fields["Target Y"])),
                abs(float(input_fields["Target Z"])),
            )
        except ValueError:
            pass



    # =========================================================================
    # 1. 🛰️ ЗОНА РАДАРA (ЛЕВЫЙ ВЕРХНИЙ СЕКТОР - НАСТОЯЩЕЕ 3D)
    # =========================================================================
    # Ограничиваем область рисования только зоной радара, чтобы линии не залезали на графики
    radar_clip_rect = pygame.Rect(0, 0, RADAR_WIDTH, TOP_PANEL_HEIGHT)
    screen.set_clip(radar_clip_rect)

    # 1. Полупрозрачная сетка "земли" (плоскость Y = 0)
    grid_steps = 5
    for i in range(grid_steps + 1):
        pos = (max_bound / grid_steps) * i
        # Линии вдоль X
        p1 = project_3d(0, 0, pos, max_bound)
        p2 = project_3d(max_bound, 0, pos, max_bound)
        pygame.draw.line(screen, (28, 32, 45), p1, p2, 1)
        # Линии вдоль Z
        p3 = project_3d(pos, 0, 0, max_bound)
        p4 = project_3d(pos, 0, max_bound, max_bound)
        pygame.draw.line(screen, (28, 32, 45), p3, p4, 1)

    # 2. Главные оси с подписями и точка старта (0, 0, 0)
    o_x, o_y = project_3d(0, 0, 0, max_bound)
    ax_x, ay_x = project_3d(max_bound * 1.1, 0, 0, max_bound)
    ax_y, ay_y = project_3d(0, max_bound * 1.1, 0, max_bound)
    ax_z, ay_z = project_3d(0, 0, max_bound * 1.1, max_bound)

    pygame.draw.line(screen, (200, 60, 60), (o_x, o_y), (ax_x, ay_x), 2)
    pygame.draw.line(screen, (60, 200, 60), (o_x, o_y), (ax_y, ay_y), 2)
    pygame.draw.line(screen, (60, 100, 220), (o_x, o_y), (ax_z, ay_z), 2)
    pygame.draw.circle(screen, (255, 255, 255), (o_x, o_y), 4)

    screen.blit(font.render("X", True, (220, 80, 80)), (ax_x + 4, ay_x - 8))
    screen.blit(font.render("Y (ALT)", True, (80, 220, 80)), (ax_y + 4, ay_y - 8))
    screen.blit(font.render("Z", True, (80, 130, 240)), (ax_z + 4, ay_z - 8))

    # 3. Отрисовка ЦЕЛИ (TARGET) и её проекции на "землю" (Y = 0)
    if cur_target_x is not None:
        tx, ty = project_3d(cur_target_x, cur_target_y, cur_target_z, max_bound)
        tx_g, ty_g = project_3d(cur_target_x, 0, cur_target_z, max_bound)

        # Вертикальная линия высоты цели до поверхности
        pygame.draw.line(screen, (180, 50, 50), (tx_g, ty_g), (tx, ty), 1)
        pygame.draw.circle(screen, (180, 50, 50), (tx_g, ty_g), 3)

        # Мишень цели
        pygame.draw.circle(screen, (255, 60, 60), (tx, ty), 8, 2)
        pygame.draw.circle(screen, (255, 255, 255), (tx, ty), 2)
        screen.blit(font.render("TARGET", True, (255, 90, 90)), (tx + 10, ty - 8))

    # 4. Отрисовка траекторий: сначала обычные (тонкие), поверх них — Лидер (ID == 1, золотой)
    leader_pts = None
    for r_id, (color, pts) in cur_trajectories.items():
        if not pts:
            continue
        s_pts = [project_3d(px, py, pz, max_bound) for px, py, pz in pts]
        if len(s_pts) > 1:
            if r_id == 1:
                leader_pts = s_pts
            else:
                dim_color = (color[0] // 2, color[1] // 2, color[2] // 2)
                pygame.draw.lines(screen, dim_color, False, s_pts, 1)

    if leader_pts and len(leader_pts) > 1:
        pygame.draw.lines(screen, CHAMP_COLOR, False, leader_pts, 3)
        pygame.draw.circle(screen, CHAMP_COLOR, leader_pts[-1], 4)

    # Снимаем ограничение области рисования перед отрисовкой остальных панелей
    screen.set_clip(None)

    # Вертикальный разделитель между радаром и графиком медианы
    pygame.draw.line(screen, GRID_COLOR, (RADAR_WIDTH, 0), (RADAR_WIDTH, TOP_PANEL_HEIGHT), 2)

    # Обновленная подсказка в углу радара (исправлено имя и гравитация планеты)
    _, planet_name, planet_grav = PLANETS_LIST[planet_idx]
    screen.blit(font.render("🛰️ LIVE 3D RADAR | Drag: Rotate | Wheel: Zoom | [R]: Reset | [←/→]: Planet", True, (0, 255, 200)), (20, 20))
    screen.blit(font.render(f"🌍 Active Body: {planet_name} ({planet_grav:.2f} m/s²)", True, CHAMP_COLOR), (20, 42))

    # =========================================================================
    # 2. 📊 ЗОНА МЕДИАНЫ (ПРАВЫЙ ВЕРХНИЙ СЕКТОР)
    # =========================================================================
    chart_start_x = RADAR_WIDTH + 50
    chart_end_x = WIDTH - 50
    chart_draw_width = chart_end_x - chart_start_x

    for cx in range(chart_start_x, chart_end_x, 100):
        pygame.draw.line(screen, GRID_COLOR, (cx, 80), (cx, TOP_PANEL_HEIGHT - 50), 1)
    for cy in range(80, TOP_PANEL_HEIGHT - 50, 60):
        pygame.draw.line(screen, GRID_COLOR, (chart_start_x, cy), (chart_end_x, cy), 1)

    pygame.draw.line(screen, TEXT_COLOR, (chart_start_x, TOP_PANEL_HEIGHT - 50), (chart_end_x, TOP_PANEL_HEIGHT - 50), 2)
    pygame.draw.line(screen, TEXT_COLOR, (chart_start_x, 80), (chart_start_x, TOP_PANEL_HEIGHT - 50), 2)

    if len(cur_medians) > 1:
        mx_val, mn_val = max(cur_medians), min(cur_medians)
        rng = (mx_val - mn_val) if (mx_val - mn_val) > 0 else 1.0
        x_step = chart_draw_width / (max(cur_max_gens, len(cur_medians)) - 1)
        c_points = [
            (
                chart_start_x + int(i * x_step),
                (TOP_PANEL_HEIGHT - 50) - int(((v - mn_val) / rng) * (TOP_PANEL_HEIGHT - 170)) - 15
            )
            for i, v in enumerate(cur_medians)
        ]
        pygame.draw.lines(screen, LINE_COLOR, False, c_points, 3)

    screen.blit(font.render("📊 FITNESS TREND (MEDIAN CONVERGENCE)", True, CHAMP_COLOR), (chart_start_x - 30, 20))

    # =========================================================================
    # 3. 📥 ТРЕХЗОННЫЙ КОМАНДНЫЙ ИНТЕРФЕЙС (НИЖНЯЯ ПАНЕЛЬ КОНФИГУРАЦИИ)
    # =========================================================================
    pygame.draw.line(screen, GRID_COLOR, (0, BOTTOM_PANEL_START_Y), (WIDTH, BOTTOM_PANEL_START_Y), 3)
    pygame.draw.rect(screen, PARSER_BG, (0, BOTTOM_PANEL_START_Y, WIDTH, BOTTOM_PANEL_HEIGHT))

    ZONE_WIDTH = WIDTH // 3
    pygame.draw.line(screen, GRID_COLOR, (ZONE_WIDTH, BOTTOM_PANEL_START_Y), (ZONE_WIDTH, HEIGHT), 1)
    pygame.draw.line(screen, GRID_COLOR, (ZONE_WIDTH * 2, BOTTOM_PANEL_START_Y), (ZONE_WIDTH * 2, HEIGHT), 1)

    # --- СЕКТОР А: НАСТРОЙКА ПАРАМЕТРОВ ---
    screen.blit(font.render("🧬 SYSTEM CONFIGURATION", True, (160, 160, 220)), (20, BOTTOM_PANEL_START_Y + 15))
    start_x = 20
    start_y = BOTTOM_PANEL_START_Y + 45
    col_w = ZONE_WIDTH // 2
    field_rects.clear()

    for idx, (field_name, value) in enumerate(input_fields.items()):
        c = idx % 2
        r = idx // 2
        x_pos = start_x + (c * col_w)
        y_pos = start_y + (r * 32)

        screen.blit(font.render(f"{field_name}:", True, TEXT_COLOR), (x_pos, y_pos + 3))
        input_rect = pygame.Rect(x_pos + 95, y_pos, col_w - 110, 22)
        field_rects[field_name] = input_rect

        box_color = LINE_COLOR if active_field == field_name else (60, 60, 80)
        pygame.draw.rect(screen, box_color, input_rect, 1)
        screen.blit(font.render(value, True, (255, 255, 255)), (input_rect.x + 5, input_rect.y + 3))

    # Кнопка пуска под сеткой полей
    launch_btn_rect = pygame.Rect(20, HEIGHT - 55, ZONE_WIDTH - 40, 38)
    btn_color = (0, 180, 100) if launch_btn_rect.collidepoint(mx, my) else (0, 120, 70)
    pygame.draw.rect(screen, btn_color, launch_btn_rect)
    pygame.draw.rect(screen, LINE_COLOR, launch_btn_rect, 1)

    btn_text = font.render("🔥 INJECT CONFIG & IGNITE ENGINE", True, (255, 255, 255))
    screen.blit(btn_text, (launch_btn_rect.x + (launch_btn_rect.width - btn_text.get_width()) // 2, launch_btn_rect.y + 11))

    # --- СЕКТОР Б: МОНИТОР СТАТУСА СИМУЛЯЦИИ ---
    center_x = ZONE_WIDTH + 20
    screen.blit(font.render("📡 TELEMETRY STATUS MONITOR", True, (160, 160, 220)), (center_x, BOTTOM_PANEL_START_Y + 15))

    log_rect = pygame.Rect(center_x, BOTTOM_PANEL_START_Y + 45, ZONE_WIDTH - 40, HEIGHT - BOTTOM_PANEL_START_Y - 75)
    pygame.draw.rect(screen, (10, 10, 14), log_rect)
    pygame.draw.rect(screen, GRID_COLOR, log_rect, 1)

    screen.blit(font.render(f"👉 Core Engine : {cur_status}", True, CHAMP_COLOR), (log_rect.x + 15, log_rect.y + 15))
    screen.blit(font.render(f"👉 Generation  : {len(cur_medians)} / {cur_max_gens}", True, TEXT_COLOR), (log_rect.x + 15, log_rect.y + 45))
    if cur_medians:
        screen.blit(font.render(f"👉 Current Med : {cur_medians[-1]:.4f}", True, LINE_COLOR), (log_rect.x + 15, log_rect.y + 75))
        bar_len = max(1, min(25, int(500 / (cur_medians[-1] + 1))))
        bar_str = "█" * bar_len + "░" * (25 - bar_len)
        screen.blit(font.render(f"👉 Trend       : |{bar_str}|", True, LINE_COLOR), (log_rect.x + 15, log_rect.y + 105))

    # --- СЕКТОР В: КАРТОЧКА ХАРАКТЕРИСТИК ЛИДЕРА (CHAMPION SPECS) ---
    right_x = (ZONE_WIDTH * 2) + 20
    title_color = CHAMP_COLOR if cur_champion["IsFinal"] else (160, 160, 220)
    title_str = "🏆 CHAMPION TRAJECTORY MATRIX" if cur_champion["IsFinal"] else "👑 LEADER PROFILE MATRIX"
    screen.blit(font.render(title_str, True, title_color), (right_x, BOTTOM_PANEL_START_Y + 15))

    card_rect = pygame.Rect(right_x, BOTTOM_PANEL_START_Y + 45, ZONE_WIDTH - 40, HEIGHT - BOTTOM_PANEL_START_Y - 75)
    card_bg = (24, 24, 16) if cur_champion["IsFinal"] else (14, 14, 22)
    pygame.draw.rect(screen, card_bg, card_rect)
    pygame.draw.rect(screen, title_color, card_rect, 1)

    metrics = [
        ("Miss Distance:", cur_champion["MissDistance"], (255, 100, 100) if not cur_champion["IsFinal"] else CHAMP_COLOR),
        ("Launch Pitch :", cur_champion["Pitch"], TEXT_COLOR),
        ("Launch Yaw   :", cur_champion["Yaw"], TEXT_COLOR),
        ("Stage 1 Fuel :", cur_champion["Fuel1"], LINE_COLOR),
        ("Stage 2 Fuel :", cur_champion["Fuel2"], LINE_COLOR),
        ("Stage 1 Burn :", cur_champion["Burn1"], LINE_COLOR),
        ("Stage 2 Burn :", cur_champion["Burn2"], LINE_COLOR),
        ("Body Mass    :", cur_champion["Mass"], TEXT_COLOR),
    ]
    
    for i, (label, val, val_color) in enumerate(metrics):
        screen.blit(font.render(label, True, TEXT_COLOR), (card_rect.x + 15, card_rect.y + 12 + (i * 20)))
        screen.blit(font.render(val, True, val_color), (card_rect.x + 160, card_rect.y + 12 + (i * 20)))
        
    pygame.display.flip()
    clock.tick(30)

with data_lock:
    system_running = False
pygame.quit()
sys.exit()

