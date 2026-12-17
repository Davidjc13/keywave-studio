# KeyWave Studio 🎹✨

**KeyWave Studio** is a lightweight, pure **Go** RGB lighting engine and GPU-accelerated native **Linux & Windows 10/11** desktop studio built on top of the [OpenRGB](https://openrgb.org/) SDK protocol and [Gio](https://gioui.org/).

It compiles into a **single self-contained binary** (`keywave-studio`) with **no HTML, CSS, JavaScript, or WebView** that acts as both:
1. A **30 FPS headless audio/lighting daemon** (`keywave-studio --daemon`) with an in-place Cooley-Tukey Radix-2 FFT audio analyzer, live screen Ambilight sampler, and multi-GPU hardware telemetry monitor (~0.05% CPU, zero USB traffic when idle).
2. A **pure-Go GPU-accelerated Pro Hardware Studio GUI** (`gioui.org` — native Wayland/X11 on Linux, pure-Go Win32/D3D11/OpenGL on Windows 10/11, 0 MB GUI overhead when closed) featuring a real-time interactive 2D keyboard matrix mirror, 8-zone vector mouse preview, pure-Go HSV color picker, and per-key brush painter.

---

## ✨ Universal Hardware Support

- **1,000+ OpenRGB Keyboards Supported Automatically:**
  - **Per-Key 2D Matrix Boards:** Auto-detects **40%**, **60%**, **65%**, **75%**, **TKL**, **1800 / 96%**, and **Full-Size (ISO & ANSI)** keyboards from Logitech, Razer, Corsair, Keychron, Wooting, SteelSeries, ASUS ROG, HyperX, Ducky, Glorious, QMK/VIA, and more — automatically computing physical multi-unit keycap spans (`Space`, `Shift`, `ISO/ANSI Enter`, `Backspace`, `Numpad + / Enter / 0`) from OpenRGB's matrix map.
  - **Multi-Zone & Single-Zone Fallbacks:** Synthesizes virtual grids for 4/5-zone keyboards and falls back to hardware `Static` mode updates for budget single-zone keyboards without `Direct` mode.
  - **Multi-Keyboard & Peripheral Sync:** Live device selector when multiple keyboards are plugged in, automatic **USB/HID hotplug & replug detection** (triggers an OpenRGB SDK v5 hardware rescan, re-enables `Direct` mode, and live-updates the UI matrix & game presets when unplugging/replugging or connecting a new keyboard), dedicated **Mouse RGB Music Wave & Color Gradient** engine (supporting both multi-LED OpenRGB mice at 30 FPS and direct pure-Go USB HID control for Holtek/Redragon `04d9:fc61` gradient mice with **Spectrum Wave**, **VU Fill**, **Beat Pulse**, and **Mirror Keyboard** styles + live 8-zone mouse SVG preview), plus 1-click **Peripheral RGB Sync** to synchronize motherboards (ASUS Aura, MSI Mystic Light, Gigabyte RGB Fusion), mousepads, and ARGB LED strips to the live music beat or active palette.
- **Multi-Vendor GPU & Thermal Telemetry:** Supports **NVIDIA** (`nvidia-smi`), **AMD Radeon** (`amdgpu` sysfs), **Intel Arc/iGPU** (`i915`/`xe` sysfs), and laptop CPU thermal zones.
- **Audio & Display Servers (Linux & Windows):**
  - **Linux:** **PipeWire** & **PulseAudio** (`parecord`), plus **Wayland** (`grim`) & **X11** (`ffmpeg x11grab`) for live Screen Ambilight.
  - **Windows 10 / 11:** Pure Go Win32 **WASAPI Loopback** desktop audio capture (zero virtual audio cables or third-party drivers needed!), pure Win32 **GDI `StretchBlt`** Screen Ambilight, and Win32 `GetSystemTimes` / `GlobalMemoryStatusEx` / `nvidia-smi` telemetry.

---

## 🎨 10 Real-Time Lighting Modes

| Mode | ID | Description |
| :--- | :--- | :--- |
| 🎵 **Music Wave** | `music` | Adaptive *N*-band FFT spectrum & time-domain audio visualizer with **4 wave styles** (**Area Bars**, **Spectrum Line**, **Oscilloscope**, **Beat Pulse**), dedicated **Line & BG color pickers** (or 3-stop palette), floating peak caps, sub-bass shockwave, and smart silence standby |
| 💓 **Beat Pulse** | `pulse` | Radial audio beat pulse & outward shockwave ring expanding from the center keys across any 2D matrix or multi-zone keyboard |
| 🖥️ **Screen Ambilight** | `ambilight` | Projects live on-screen display colors onto your keyboard's physical rows & columns in real time |
| 📊 **Telemetry HUD** | `telemetry` | Turns your keyboard into a live hardware dashboard: CPU usage bar (top row), RAM usage bar (second row), and live GPU/CPU °C thermal glow |
| 🌌 **Aurora Plasma** | `aurora` | Multi-octave 2D Northern Borealis plasma waves flowing across the matrix |
| 🔥 **Campfire Embers** | `ember` | Rising thermal ember simulation with flickering golden sparks |
| 💻 **Cyber Rain** | `matrix` | Cascading digital droplets with bright heads and fading trails |
| 🌈 **Wave Gradient** | `gradient` | Smooth 3-stop diagonal color sweep |
| ☀️ **Solid Glow** | `static` | Clean uniform illumination in your chosen color and intensity |
| 🖌️ **Per-Key Paint** | `custom` | Click & drag on-screen **or toggle `⌨️ Record Keys` to press physical keys** to paint individual keycaps (`right-click` or `🧽 Eraser` to erase), optional custom **Game BG** backdrop, built-in templates (**FPS WASD**, **RPG Hotbar**, **Coder/Vim**), and **Custom Game Presets** |

Includes **6 built-in palettes** (*Sunset-Twilight*, *Night City Neon*, *Northern Borealis*, *Avernus Hellfire*, *Outrun 1986*, *CachyOS Emerald*), 4 live color pickers, sliders for **Master Intensity**, **Speed**, **Audio Sensitivity**, and **Dark-Room Backdrop**, plus **Custom Profile saving/loading** (`~/.config/keywave-studio/config.json`).

---

## 🗂️ Project Structure

```text
keywave-studio/
├── cmd/
│   └── keywave-studio/          # CLI entrypoint, daemon client & GUI launcher
├── internal/
│   ├── ambilight/               # Live screen Ambilight sampler (Wayland/X11 & Win32 GDI)
│   ├── audio/                   # Real-time FFT & oscilloscope DSP engine (PipeWire/Pulse & WASAPI)
│   ├── colorutil/               # Core RGB math, hex parsing, gradients & zone resampling
│   ├── config/                  # Studio configuration, built-in palettes & preset persistence
│   ├── devices/
│   │   ├── mouse/               # Pure-Go USB HID Holtek/Redragon 04d9 mouse driver & rate gate
│   │   └── openrgb/             # OpenRGB SDK v4/v5 TCP client & universal 2D keycap mapper
│   ├── effects/                 # 10 keyboard lighting modes & 4 mouse wave gradient renderers
│   ├── platform/                # OS service management, notifications & USB/HID hotplug detection
│   ├── server/                  # Headless 30 FPS render daemon & HTTP/SSE REST API
│   ├── studio/                  # Pure-Go GPU-accelerated Pro Hardware Studio GUI (Gio)
│   └── telemetry/               # Cross-platform CPU, RAM & multi-vendor GPU thermal monitor
├── scripts/                     # Cross-distro Linux & Windows PowerShell installers
├── packaging/
│   └── linux/                   # Desktop launcher, systemd user units & udev HID rules
├── Makefile
└── go.mod
```

---

## 🚀 Quick Install

### Linux One-Command Install (Arch / CachyOS, Ubuntu / Debian, Fedora)
```bash
git clone https://github.com/Davidjc13/keywave-studio.git
cd keywave-studio
./scripts/install.sh
```

### Windows 10 / 11 Install
- **One-Click GUI Installer (Recommended):** Download and run `KeyWave-Studio-Setup-amd64.exe` from GitHub Releases (or build it via `make build-windows-installer`). It automatically installs **KeyWave Studio**, installs **OpenRGB SDK Server** if missing (via `winget` or the official OpenRGB 64-bit ZIP), configures Start Menu & Windows Login Autostart, registers a Windows Apps & Features uninstaller, and launches both services.
- **PowerShell Installer:** Alternatively, run:
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\install-windows.ps1
```

### Cross-Compile & Test
```bash
make build-linux    # -> ./bin/keywave-studio (Linux native ELF)
make build-windows  # -> ./dist/keywave-studio-windows-amd64.exe (Windows PE32+ GUI executable)
make build-all      # Builds both targets
make test           # Runs the Go unit test suite
```

### Automated GitHub Releases
Pushing any version tag (e.g. `v0.1.0`) triggers [`.github/workflows/release.yml`](.github/workflows/release.yml), which automatically tests, compiles, and attaches both executables (`keywave-studio-linux-amd64` and `keywave-studio-windows-amd64.exe`) as workflow artifacts and GitHub Release downloads:
```bash
git tag v0.1.0
git push origin v0.1.0
```

---

## ⌨️ CLI & Hotkey Usage

```bash
# Open the native KeyWave Studio desktop GUI
keywave-studio

# Cycle through lighting modes (ideal for a WM hotkey like Super+Alt+K)
keywave-studio --cycle

# Force a manual USB/HID keyboard rescan (also happens automatically on plug/unplug)
keywave-studio --rescan

# Script modes, wave styles, mouse wave gradient styles, custom game presets, palettes, target device, or brightness
keywave-studio --mode music --wave-style line --brightness 85
keywave-studio --mode music --wave-style osc
keywave-studio --mode pulse
keywave-studio --mouse-wave on --mouse-style spectrum
keywave-studio --mouse-colors sync
keywave-studio --mouse-colors "#00E5FF,#EC4899,#F5A93B"
keywave-studio --mouse-style vu
keywave-studio --mouse-wave toggle
keywave-studio --game-preset "Valorant"
keywave-studio --game-preset fps
keywave-studio --mode ambilight
keywave-studio --device "G512 RGB MECHANICAL GAMING KEYBOARD"
```

---

## 📄 License

MIT License — see [LICENSE](LICENSE).
