//go:build linux

package ambilight

import (
	"bytes"
	"os"
	"os/exec"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

func captureScreenGrid(rows, cols int) ([][]colorutil.RGB, bool) {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("grim"); err == nil {
			var out bytes.Buffer
			cmd := exec.Command("grim", "-s", "0.04", "-t", "ppm", "-")
			cmd.Stdout = &out
			if err := cmd.Run(); err == nil {
				return parsePPMGrid(out.Bytes(), rows, cols)
			}
		}
	}
	if disp := os.Getenv("DISPLAY"); disp != "" {
		if _, err := exec.LookPath("ffmpeg"); err == nil {
			var out bytes.Buffer
			cmd := exec.Command(
				"ffmpeg", "-loglevel", "quiet",
				"-f", "x11grab", "-frames:v", "1", "-i", disp,
				"-vf", "scale=64:36", "-f", "image2pipe", "-vcodec", "ppm", "-",
			)
			cmd.Stdout = &out
			if err := cmd.Run(); err == nil {
				return parsePPMGrid(out.Bytes(), rows, cols)
			}
		}
	}
	return nil, false
}
