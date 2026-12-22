#!/usr/bin/env bash
# ==============================================================================
# KeyWave Studio — Universal Cross-Distro Installer (Arch/CachyOS, Debian/Ubuntu, Fedora)
# ==============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
UDEV_RULES="$REPO_DIR/packaging/linux/udev/60-keywave-mouse.rules"
SKIP_DEPS=false

while [[ $# -gt 0 ]]; do
    case "$1" in
        --no-deps) SKIP_DEPS=true; shift ;;
        *) shift ;;
    esac
done

log() { printf '\033[1;36m[keywave]\033[0m %s\n' "$*"; }
ok()  { printf '\033[1;32m  [ok]\033[0m %s\n' "$*"; }

if [[ "$SKIP_DEPS" == false ]]; then
    if command -v pacman >/dev/null 2>&1; then
        log "Installing dependencies via pacman (Arch / CachyOS)..."
        sudo pacman -S --needed go gcc pkgconf openrgb wayland libx11 libxkbcommon libxkbcommon-x11 libxcursor libxfixes mesa vulkan-headers libpulse grim
    elif command -v apt-get >/dev/null 2>&1; then
        log "Installing dependencies via apt (Ubuntu / Debian)..."
        sudo apt-get update
        sudo apt-get install -y golang-go build-essential pkg-config openrgb libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-dev libxkbcommon-x11-dev libxcursor-dev libxfixes-dev libegl1-mesa-dev libgles2-mesa-dev libvulkan-dev pulseaudio-utils grim
    elif command -v dnf >/dev/null 2>&1; then
        log "Installing dependencies via dnf (Fedora)..."
        sudo dnf install -y golang gcc pkgconf-pkg-config openrgb wayland-devel libX11-devel libxkbcommon-devel libxkbcommon-x11-devel libXcursor-devel libXfixes-devel mesa-libEGL-devel mesa-libGLES-devel vulkan-headers pulseaudio-utils grim
    else
        log "Unknown package manager — ensure Go, OpenRGB, Wayland/X11/EGL/xkbcommon headers, and parecord are installed."
    fi

    sudo udevadm control --reload-rules || true
    sudo udevadm trigger --subsystem-match=hidraw --subsystem-match=usb || true
fi

if [[ -f "$UDEV_RULES" ]] && ! cmp -s "$UDEV_RULES" /etc/udev/rules.d/60-keywave-mouse.rules 2>/dev/null; then
    log "Installing/updating udev permissions for supported USB HID keyboards & gaming mice..."
    sudo install -Dm644 "$UDEV_RULES" /etc/udev/rules.d/60-keywave-mouse.rules || true
    sudo udevadm control --reload-rules || true
    sudo udevadm trigger --subsystem-match=hidraw --subsystem-match=usb || true
fi

log "Building & installing KeyWave Studio..."
make -C "$REPO_DIR" install
ok "Installed binary to $HOME/.local/bin/keywave-studio and enabled background services!"
echo "Run 'keywave-studio' from your launcher or terminal to open the Studio UI."
