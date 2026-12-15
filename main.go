package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

const (
	DefaultORGBAddr   = "127.0.0.1:6742"
	DefaultStudioAddr = "127.0.0.1:18742"
)

func daemonAlive(baseURL string) bool {
	client := &http.Client{Timeout: 350 * time.Millisecond}
	resp, err := client.Get(baseURL + "/api/state")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func ensureDaemonRunning(baseURL, orgbAddr, listenAddr string) {
	if daemonAlive(baseURL) {
		return
	}
	exe, _ := os.Executable()
	startPlatformServices(exe, orgbAddr, listenAddr)
	for i := 0; i < 30; i++ {
		if daemonAlive(baseURL) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func postJSON(baseURL, path string, payload any) error {
	return postJSONTimeout(baseURL, path, payload, 2*time.Second)
}

func postJSONTimeout(baseURL, path string, payload any, timeout time.Duration) error {
	body, _ := json.Marshal(payload)
	client := &http.Client{Timeout: timeout}
	resp, err := client.Post(baseURL+path, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}

func main() {
	daemonFlag := flag.Bool("daemon", false, "Run headless RGB DSP & HTTP engine")
	stopFlag := flag.Bool("stop", false, "Stop the running background daemon")
	rescanFlag := flag.Bool("rescan", false, "Rescan USB/HID buses for newly connected keyboards")
	cycleFlag := flag.Bool("cycle", false, "Cycle to the next lighting mode")
	deviceFlag := flag.String("device", "", "Select target OpenRGB keyboard name")
	modeFlag := flag.String("mode", "", "Set lighting mode (music, ambilight, aurora, matrix, ember, telemetry, gradient, custom, static)")
	paletteFlag := flag.String("palette", "", "Set palette (sunset-twilight, cyberpunk, aurora, baldurs-gate, synthwave, cachy-emerald)")
	waveStyleFlag := flag.String("wave-style", "", "Set music wave style (area, line, osc)")
	gamePresetFlag := flag.String("game-preset", "", "Load a custom game preset or built-in template (fps, bg3, coder)")
	brightFlag := flag.Float64("brightness", -1, "Set master brightness / intensity (0-100)")
	orgbAddr := flag.String("openrgb", DefaultORGBAddr, "OpenRGB SDK server address")
	listenAddr := flag.String("listen", DefaultStudioAddr, "KeyWave Studio local HTTP/SSE listen address")
	flag.Parse()

	if *daemonFlag {
		daemon := NewStudioDaemon(*orgbAddr, *listenAddr)
		if err := daemon.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "keywave-studio daemon error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	baseURL := "http://" + *listenAddr
	if *stopFlag {
		if daemonAlive(baseURL) {
			_ = postJSON(baseURL, "/api/quit", map[string]any{})
		}
		return
	}

	ensureDaemonRunning(baseURL, *orgbAddr, *listenAddr)

	if *rescanFlag {
		if err := postJSONTimeout(baseURL, "/api/rescan", map[string]any{}, 20*time.Second); err != nil {
			fmt.Fprintf(os.Stderr, "rescan failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *cycleFlag {
		if err := postJSON(baseURL, "/api/cycle", map[string]any{}); err != nil {
			fmt.Fprintf(os.Stderr, "cycle failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *gamePresetFlag != "" {
		if err := postJSON(baseURL, "/api/game-preset", map[string]any{"action": "load", "name": *gamePresetFlag}); err != nil {
			fmt.Fprintf(os.Stderr, "game preset load failed: %v\n", err)
			os.Exit(1)
		}
		if *deviceFlag == "" && *modeFlag == "" && *paletteFlag == "" && *waveStyleFlag == "" && *brightFlag < 0 {
			return
		}
	}

	if *deviceFlag != "" || *modeFlag != "" || *paletteFlag != "" || *waveStyleFlag != "" || *brightFlag >= 0 {
		patch := map[string]any{}
		if *deviceFlag != "" {
			patch["device_name"] = *deviceFlag
		}
		if *modeFlag != "" {
			patch["mode"] = *modeFlag
		}
		if *paletteFlag != "" {
			patch["palette"] = *paletteFlag
		}
		if *waveStyleFlag != "" {
			patch["wave_style"] = *waveStyleFlag
		}
		if *brightFlag >= 0 {
			patch["brightness"] = *brightFlag
		}
		if err := postJSON(baseURL, "/api/config", patch); err != nil {
			fmt.Fprintf(os.Stderr, "config update failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	OpenNativeWindow(baseURL + "/")
}
