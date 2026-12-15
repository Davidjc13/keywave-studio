package config

import (
	"encoding/json"
	"testing"
)

func TestLegacyConfigNormalization(t *testing.T) {
	legacyJSON := `{"mode":"music","palette":"sunset-twilight","brightness":90}`
	cfg := Default()
	cfg.WaveStyle = ""
	cfg.WaveColorMode = ""
	cfg.WaveLineHex = ""
	cfg.WaveBgHex = ""
	cfg.GamePresets = nil
	if err := json.Unmarshal([]byte(legacyJSON), &cfg); err != nil {
		t.Fatal(err)
	}
	Normalize(&cfg)
	if cfg.WaveStyle != "area" || cfg.WaveColorMode != "palette" || cfg.WaveLineHex != "#38BDF8" || cfg.WaveBgHex != "#000000" || cfg.GamePresets == nil {
		t.Fatalf("unexpected normalized config: %+v", cfg)
	}
}
