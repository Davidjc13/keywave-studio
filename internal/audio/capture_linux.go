//go:build linux

package audio

import (
	"encoding/binary"
	"io"
	"math"
	"os/exec"
	"strings"
	"time"
)

func streamDesktopAudio(stopCh <-chan struct{}, onChunk func(mono []float64, sampleRate int)) {
	bytesPerChunk := ChunkFrames * Channels * 4
	rawBuf := make([]byte, bytesPerChunk)
	monoBuf := make([]float64, ChunkFrames)

	for {
		select {
		case <-stopCh:
			return
		default:
		}

		curSink := defaultPulseSink()
		monitor := "@DEFAULT_MONITOR@"
		if curSink != "" {
			monitor = curSink + ".monitor"
		}

		cmd := exec.Command(
			"parecord",
			"--device="+monitor,
			"--raw",
			"--format=float32le",
			"--rate=48000",
			"--channels=2",
			"--latency-msec=30",
		)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		if err := cmd.Start(); err != nil {
			time.Sleep(time.Second)
			continue
		}

		sinkCheck := 0
		for {
			if _, err := io.ReadFull(stdout, rawBuf); err != nil {
				break
			}
			sinkCheck++
			if sinkCheck >= TargetFPS*3 {
				sinkCheck = 0
				if ns := defaultPulseSink(); ns != "" && ns != curSink {
					break
				}
			}
			for i := 0; i < ChunkFrames; i++ {
				off := i * 8
				l := math.Float32frombits(binary.LittleEndian.Uint32(rawBuf[off : off+4]))
				r := math.Float32frombits(binary.LittleEndian.Uint32(rawBuf[off+4 : off+8]))
				m := 0.5 * float64(l+r)
				if math.IsNaN(m) || math.IsInf(m, 0) {
					m = 0
				}
				monoBuf[i] = m
			}
			onChunk(monoBuf, SampleRate)
		}

		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		time.Sleep(250 * time.Millisecond)
	}
}

func defaultPulseSink() string {
	out, err := exec.Command("pactl", "get-default-sink").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
