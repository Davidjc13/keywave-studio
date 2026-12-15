package telemetry

import (
	"sync"
	"time"
)

type Snapshot struct {
	CPUPct  float64 `json:"cpu_pct"`
	RAMPct  float64 `json:"ram_pct"`
	GPUTemp float64 `json:"gpu_temp"`
	GPUPct  float64 `json:"gpu_pct"`
	GPUKind string  `json:"gpu_kind"`
}

type Engine struct {
	mu   sync.Mutex
	snap Snapshot
}

func NewEngine() *Engine {
	te := &Engine{}
	go te.loop()
	return te
}

func (t *Engine) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.snap
}

func (t *Engine) loop() {
	var st platformTelemetryState
	for {
		time.Sleep(1 * time.Second)
		snap := pollSystemTelemetry(&st)
		t.mu.Lock()
		t.snap = snap
		t.mu.Unlock()
	}
}
