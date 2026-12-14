# KeyWave Studio 🎹✨

**KeyWave Studio** is a lightweight, zero-dependency **Go** RGB lighting engine and native Linux desktop studio built on top of the [OpenRGB](https://openrgb.org/) SDK protocol.

It compiles into a **single ~7 MB self-contained binary** (`keywave-studio`) that acts as both:
1. A **30 FPS headless audio/lighting daemon** (`keywave-studio --daemon`) with an in-place Cooley-Tukey Radix-2 FFT audio analyzer, live screen Ambilight sampler, and multi-GPU hardware telemetry monitor (~0.05% CPU, zero USB traffic when idle).
2. A **native dark Wayland/X11 GUI window** (`WebKit2GTK-4.1` via `cgo` — 0 MB GUI overhead when closed) featuring a real-time interactive mirror of your keyboard's physical layout and per-key brush painter.

---

## ✨ Universal Hardware Support

- **1,000+ OpenRGB Keyboards Supported Automatically:**
  - **Per-Key 2D Matrix Boards:** Auto-detects **40%**, **60%**, **65%**, **75%**, **TKL**, **1800 / 96%**, and **Full-Size (ISO & ANSI)** keyboards from Logitech, Razer, Corsair, Keychron, Wooting, SteelSeries, ASUS ROG, HyperX, Ducky, Glorious, QMK/VIA, and more — automatically computing physical multi-unit keycap spans (`Space`, `Shift`, `ISO/ANSI Enter`, `Backspace`, `Numpad + / Enter / 0`) from OpenRGB's matrix map.
  - **Multi-Zone & Single-Zone Fallbacks:** Synthesizes virtual grids for 4/5-zone keyboards and falls back to hardware `Static` mode updates for budget single-zone keyboards without `Direct` mode.
  - **Multi-Keyboard & Peripheral Sync:** Live device selector when multiple keyboards are plugged in, plus 1-click **Peripheral RGB Sync** to synchronize motherboards (ASUS Aura, MSI Mystic Light, Gigabyte RGB Fusion), mice, mousepads, and ARGB LED strips to the live music beat or active palette.
- **Multi-Vendor GPU & Thermal Telemetry:** Supports **NVIDIA** (`nvidia-smi`), **AMD Radeon** (`amdgpu` sysfs), **Intel Arc/iGPU** (`i915`/`xe` sysfs), and laptop CPU thermal zones.
- **Audio & Display Servers:** Works out-of-the-box with **PipeWire** & **PulseAudio** (`parecord`), and supports **Wayland** (`grim`) + **X11** (`ffmpeg x11grab`) for live Screen Ambilight.

---

## 🎨 9 Real-Time Lighting Modes

| Mode | ID | Description |
| :--- | :--- | :--- |
| 🎵 **Music Wave** | `music` | Adaptive *N*-band logarithmic FFT audio spectrum (`42 Hz – 13.5 kHz`) with psychoacoustic tilt, Automatic Gain Control, floating peak-hold caps, sub-bass shockwave ripple, and smart silence standby |
| 🖥️ **Screen Ambilight** | `ambilight` | Projects live on-screen display colors onto your keyboard's physical rows & columns in real time |
| 📊 **Telemetry HUD** | `telemetry` | Turns your keyboard into a live hardware dashboard: CPU usage bar (top row), RAM usage bar (second row), and live GPU/CPU °C thermal glow |
| 🌌 **Aurora Plasma** | `aurora` | Multi-octave 2D Northern Borealis plasma waves flowing across the matrix |
| 🔥 **Campfire Embers** | `ember` | Rising thermal ember simulation with flickering golden sparks |
| 💻 **Cyber Rain** | `matrix` | Cascading digital droplets with bright heads and fading trails |
| 🌈 **Wave Gradient** | `gradient` | Smooth 3-stop diagonal color sweep |
| ☀️ **Solid Glow** | `static` | Clean uniform illumination in your chosen color and intensity |
| 🖌️ **Per-Key Paint** | `custom` | Click & drag across the live virtual keyboard to paint individual keys (`right-click` to erase) + 1-click templates (**FPS WASD**, **RPG Hotbar**, **Coder/Vim**) |

Includes **6 built-in palettes** (*Sunset-Twilight*, *Night City Neon*, *Northern Borealis*, *Avernus Hellfire*, *Outrun 1986*, *CachyOS Emerald*), 4 live color pickers, sliders for **Master Intensity**, **Speed**, **Audio Sensitivity**, and **Dark-Room Backdrop**, plus **Custom Profile saving/loading** (`~/.config/keywave-studio/config.json`).

---

## 🚀 Quick Install

### One-Command Install (Arch / CachyOS, Ubuntu / Debian, Fedora)
```bash
git clone https://github.com/Davidjc13/keywave-studio.git
cd keywave-studio
./install.sh
```

### Manual Build
```bash
make build
make install
```

---

## ⌨️ CLI & Hotkey Usage

```bash
# Open the native KeyWave Studio desktop GUI
keywave-studio

# Cycle through lighting modes (ideal for a WM hotkey like Super+Alt+K)
keywave-studio --cycle

# Script modes, palettes, target device, or brightness directly from terminal/scripts
keywave-studio --mode music --palette cyberpunk --brightness 85
keywave-studio --mode ambilight
keywave-studio --device "G512 RGB MECHANICAL GAMING KEYBOARD"
```

---

## 📄 License

MIT License — see [LICENSE](LICENSE).
