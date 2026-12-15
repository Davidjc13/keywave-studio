//go:build linux

package audio

import (
	"encoding/binary"
	"io"
	"math"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

func streamDesktopAudio(
	eng *Engine,
	stopCh <-chan struct{},
	sourceCh <-chan struct{},
	refreshCh <-chan struct{},
	onChunk func(mono []float64, sampleRate int),
) {
	bytesPerChunk := ChunkFrames * Channels * 4
	rawBuf := make([]byte, bytesPerChunk)
	monoBuf := make([]float64, ChunkFrames)
	prevDefID := ""

	for {
		select {
		case <-stopCh:
			return
		default:
		}

		sinks, defSink := listPulseSinks()
		prefID, prefName := eng.PreferredSourceInfo()
		target, hasTarget := selectAudioEndpoint(sinks, prefID, "", false, prevDefID, prefName)
		if defSink != "" {
			prevDefID = defSink
		}

		curSink := target.ID
		curName := target.Name
		monitor := "@DEFAULT_MONITOR@"
		if hasTarget && curSink != "" {
			monitor = curSink + ".monitor"
		} else if defSink != "" {
			curSink = defSink
			curName = defSink
			monitor = defSink + ".monitor"
		}
		if curName == "" {
			curName = "Default Audio Output"
		}
		eng.updateStatus(curSink, curName, candidatesToDeviceInfos(sinks))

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

		var recentSignal atomic.Bool
		abortDone := make(chan struct{})
		go func(activeSink, activeName string) {
			watchTicker := time.NewTicker(1500 * time.Millisecond)
			defer watchTicker.Stop()

			checkSwitch := func() bool {
				hasSig := recentSignal.Swap(false)
				nextSinks, nextDef := listPulseSinks()
				pID, pName := eng.PreferredSourceInfo()
				nextTarget, ok := selectAudioEndpoint(nextSinks, pID, activeSink, hasSig, prevDefID, pName)
				if nextDef != "" {
					prevDefID = nextDef
				}
				eng.updateStatus(activeSink, activeName, candidatesToDeviceInfos(nextSinks))
				return ok && nextTarget.ID != "" && nextTarget.ID != activeSink
			}

			for {
				select {
				case <-stopCh:
					_ = cmd.Process.Kill()
					return
				case <-sourceCh:
					_ = cmd.Process.Kill()
					return
				case <-refreshCh:
					if checkSwitch() {
						_ = cmd.Process.Kill()
						return
					}
				case <-watchTicker.C:
					if checkSwitch() {
						_ = cmd.Process.Kill()
						return
					}
				case <-abortDone:
					return
				}
			}
		}(curSink, curName)

		for {
			if _, err := io.ReadFull(stdout, rawBuf); err != nil {
				break
			}
			var sumSq float64
			for i := 0; i < ChunkFrames; i++ {
				off := i * 8
				l := math.Float32frombits(binary.LittleEndian.Uint32(rawBuf[off : off+4]))
				r := math.Float32frombits(binary.LittleEndian.Uint32(rawBuf[off+4 : off+8]))
				m := 0.5 * float64(l+r)
				if math.IsNaN(m) || math.IsInf(m, 0) {
					m = 0
				}
				monoBuf[i] = m
				sumSq += m * m
			}
			rms := math.Sqrt(sumSq / float64(ChunkFrames))
			if rms >= activeStreamRMSThreshold {
				recentSignal.Store(true)
			}
			onChunk(monoBuf, SampleRate)
		}

		close(abortDone)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		time.Sleep(100 * time.Millisecond)
	}
}

func defaultPulseSink() string {
	out, err := exec.Command("pactl", "get-default-sink").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func listPulseSinks() ([]endpointCandidate, string) {
	defSink := defaultPulseSink()
	out, err := exec.Command("pactl", "list", "sinks").Output()
	if err != nil {
		if defSink != "" {
			return []endpointCandidate{{
				ID:              defSink,
				Name:            defSink,
				IsMultimediaDef: true,
				IsConsoleDef:    true,
			}}, defSink
		}
		return nil, ""
	}

	var res []endpointCandidate
	var cur endpointCandidate
	inSink := false
	flush := func() {
		if inSink && cur.ID != "" {
			if cur.Name == "" {
				cur.Name = cur.ID
			}
			cur.IsMultimediaDef = cur.ID == defSink
			cur.IsConsoleDef = cur.ID == defSink
			res = append(res, cur)
		}
		cur = endpointCandidate{}
	}

	for _, rawLine := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.HasPrefix(line, "Sink #") {
			flush()
			inSink = true
			continue
		}
		if !inSink {
			continue
		}
		if v, ok := strings.CutPrefix(line, "State:"); ok {
			st := strings.TrimSpace(v)
			cur.Running = strings.EqualFold(st, "RUNNING")
		} else if v, ok := strings.CutPrefix(line, "Name:"); ok && cur.ID == "" {
			cur.ID = strings.TrimSpace(v)
		} else if v, ok := strings.CutPrefix(line, "Description:"); ok && cur.Name == "" {
			cur.Name = strings.TrimSpace(v)
		}
	}
	flush()
	return res, defSink
}
