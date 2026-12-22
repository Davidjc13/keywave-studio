package audio

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestParseAndDecodeWaveFormats(t *testing.T) {
	// 1. Standard 18-byte WAVE_FORMAT_PCM (16-bit 44.1kHz stereo — common Bluetooth A2DP mix format)
	var pcm16Hdr [18]byte
	binary.LittleEndian.PutUint16(pcm16Hdr[0:2], waveFormatPCM)
	binary.LittleEndian.PutUint16(pcm16Hdr[2:4], 2)
	binary.LittleEndian.PutUint32(pcm16Hdr[4:8], 44100)
	binary.LittleEndian.PutUint32(pcm16Hdr[8:12], 44100*4)
	binary.LittleEndian.PutUint16(pcm16Hdr[12:14], 4)
	binary.LittleEndian.PutUint16(pcm16Hdr[14:16], 16)
	binary.LittleEndian.PutUint16(pcm16Hdr[16:18], 0)

	info16, ok := parseWaveFormat(pcm16Hdr[:])
	if !ok || info16.Encoding != encPCM16 || info16.Channels != 2 || info16.SampleRate != 44100 {
		t.Fatalf("unexpected PCM16 parse: ok=%v info=%+v", ok, info16)
	}

	var frame16 [4]byte
	l16 := int16(16384)
	r16 := int16(16384)
	binary.LittleEndian.PutUint16(frame16[0:2], uint16(l16))
	binary.LittleEndian.PutUint16(frame16[2:4], uint16(r16))
	out16 := appendDecodedMonoFrames(nil, frame16[:], 1, info16)
	if len(out16) != 1 || math.Abs(out16[0]-0.5) > 1e-4 {
		t.Fatalf("expected PCM16 mono=0.5, got %v", out16)
	}

	// 2. 40-byte WAVEFORMATEXTENSIBLE 24-bit & 32-bit integer PCM (Bluetooth / USB DAC APOs)
	var ext24 [40]byte
	binary.LittleEndian.PutUint16(ext24[0:2], waveFormatExtensible)
	binary.LittleEndian.PutUint16(ext24[2:4], 2)
	binary.LittleEndian.PutUint32(ext24[4:8], 48000)
	binary.LittleEndian.PutUint16(ext24[12:14], 6)
	binary.LittleEndian.PutUint16(ext24[14:16], 24)
	binary.LittleEndian.PutUint16(ext24[16:18], 22)
	binary.LittleEndian.PutUint32(ext24[24:28], waveFormatPCM)

	info24, ok := parseWaveFormat(ext24[:])
	if !ok || info24.Encoding != encPCM24 {
		t.Fatalf("expected extensible PCM24 parse, got ok=%v info=%+v", ok, info24)
	}
	// +0x400000 in 24-bit signed = +0.5, -0x400000 (0xC00000) = -0.5
	frame24Pos := []byte{0x00, 0x00, 0x40, 0x00, 0x00, 0x40}
	frame24Neg := []byte{0x00, 0x00, 0xC0, 0x00, 0x00, 0xC0}
	out24 := appendDecodedMonoFrames(nil, append(frame24Pos, frame24Neg...), 2, info24)
	if len(out24) != 2 || math.Abs(out24[0]-0.5) > 1e-4 || math.Abs(out24[1]+0.5) > 1e-4 {
		t.Fatalf("expected PCM24 [+0.5, -0.5], got %v", out24)
	}

	var ext32PCM [40]byte
	copy(ext32PCM[:], ext24[:])
	binary.LittleEndian.PutUint16(ext32PCM[12:14], 8)
	binary.LittleEndian.PutUint16(ext32PCM[14:16], 32)
	info32PCM, ok := parseWaveFormat(ext32PCM[:])
	if !ok || info32PCM.Encoding != encPCM32 {
		t.Fatalf("expected extensible PCM32 parse, got ok=%v info=%+v", ok, info32PCM)
	}
	var frame32PCM [8]byte
	s32 := int32(1073741824) // 0.5 * 2^31
	binary.LittleEndian.PutUint32(frame32PCM[0:4], uint32(s32))
	binary.LittleEndian.PutUint32(frame32PCM[4:8], uint32(s32))
	out32PCM := appendDecodedMonoFrames(nil, frame32PCM[:], 1, info32PCM)
	if len(out32PCM) != 1 || math.Abs(out32PCM[0]-0.5) > 1e-4 {
		t.Fatalf("expected PCM32 mono=0.5, got %v", out32PCM)
	}

	// 3. 7.1 Surround Float32 (8 channels): verify stereo FL/FR keeps full gain and LFE bass is mixed in
	var ext71 [40]byte
	binary.LittleEndian.PutUint16(ext71[0:2], waveFormatExtensible)
	binary.LittleEndian.PutUint16(ext71[2:4], 8)
	binary.LittleEndian.PutUint32(ext71[4:8], 48000)
	binary.LittleEndian.PutUint16(ext71[12:14], 32)
	binary.LittleEndian.PutUint16(ext71[14:16], 32)
	binary.LittleEndian.PutUint16(ext71[16:18], 22)
	binary.LittleEndian.PutUint32(ext71[24:28], waveFormatIEEEFloat)

	info71, ok := parseWaveFormat(ext71[:])
	if !ok || info71.Encoding != encFloat32 || info71.Channels != 8 {
		t.Fatalf("expected 7.1 float32 parse, got ok=%v info=%+v", ok, info71)
	}
	var frame71 [32]byte
	binary.LittleEndian.PutUint32(frame71[0:4], math.Float32bits(0.4))   // FL
	binary.LittleEndian.PutUint32(frame71[4:8], math.Float32bits(0.4))   // FR
	binary.LittleEndian.PutUint32(frame71[12:16], math.Float32bits(0.2)) // LFE subwoofer
	out71 := appendDecodedMonoFrames(nil, frame71[:], 1, info71)
	want71 := 0.4 + 0.707*0.2
	if len(out71) != 1 || math.Abs(out71[0]-want71) > 1e-4 {
		t.Fatalf("expected 7.1 downmix=%.4f, got %v", want71, out71)
	}
}

func TestSelectAudioEndpointBluetoothSwitching(t *testing.T) {
	nvidia := endpointCandidate{
		ID:              "{nvidia-hdmi}",
		Name:            "LG UltraGear (NVIDIA High Definition Audio)",
		Peak:            0.0,
		IsMultimediaDef: true,
		IsConsoleDef:    true,
	}
	btHeadphones := endpointCandidate{
		ID:   "{bt-a2dp}",
		Name: "Headphones (WH-1000XM5 Stereo)",
		Peak: 0.0,
	}

	// Case 1: Only Monitor/NVIDIA active initially -> selects NVIDIA
	ep, ok := selectAudioEndpoint([]endpointCandidate{nvidia}, "", "", false, "")
	if !ok || ep.ID != nvidia.ID {
		t.Fatalf("expected initial NVIDIA default, got %+v", ep)
	}

	// Case 2: User connects BT headphones and Windows changes Default Multimedia device to BT headphones
	// while KeyWave was previously capturing NVIDIA (even if NVIDIA still had signal or silent packets).
	nvOld := nvidia
	nvOld.IsMultimediaDef = false
	nvOld.IsConsoleDef = false
	btDef := btHeadphones
	btDef.IsMultimediaDef = true
	btDef.IsConsoleDef = true

	ep, ok = selectAudioEndpoint([]endpointCandidate{nvOld, btDef}, "", nvidia.ID, true, nvidia.ID)
	if !ok || ep.ID != btDef.ID {
		t.Fatalf("expected immediate switch to newly connected BT default device, got %+v", ep)
	}

	// Case 3: Windows leaves Monitor/NVIDIA as Default Output (silent!), while music plays on BT headphones
	// (e.g. Spotify/Browser/Volume Mixer per-app output or BT Hands-Free Communications device).
	btPlaying := btHeadphones
	btPlaying.Peak = 0.24
	ep, ok = selectAudioEndpoint([]endpointCandidate{nvidia, btPlaying}, "", nvidia.ID, false, nvidia.ID)
	if !ok || ep.ID != btPlaying.ID {
		t.Fatalf("expected auto-hop from silent NVIDIA default to active BT headphones, got %+v", ep)
	}

	// Once hopped onto BT headphones, stay locked onto BT headphones while music plays (don't bounce back to silent NVIDIA default!)
	btQuietPassage := btHeadphones
	btQuietPassage.Peak = 0.0005 // momentary dip between beats, but stream curHasSignal is true
	ep, ok = selectAudioEndpoint([]endpointCandidate{nvidia, btQuietPassage}, "", btHeadphones.ID, true, nvidia.ID)
	if !ok || ep.ID != btHeadphones.ID {
		t.Fatalf("expected to stay locked on active BT headphones stream, got %+v", ep)
	}

	// Case 4: User explicitly picks BT headphones in UI dropdown ("Headphones (WH-1000XM5 Stereo)")
	// even while NVIDIA ALSO has audio playing simultaneously.
	nvLoud := nvidia
	nvLoud.Peak = 0.35
	ep, ok = selectAudioEndpoint([]endpointCandidate{nvLoud, btHeadphones}, "WH-1000XM5", nvidia.ID, true, nvidia.ID)
	if !ok || ep.ID != btHeadphones.ID {
		t.Fatalf("expected manual preference to lock onto BT headphones, got %+v", ep)
	}

	// Case 5: BT headphones were re-paired on Windows (assigned a new endpoint GUID), verify saved friendly name fallback still matches!
	btRepaired := endpointCandidate{
		ID:   "{bt-a2dp-new-guid}",
		Name: "Headphones (WH-1000XM5 Stereo)",
		Peak: 0.0,
	}
	ep, ok = selectAudioEndpoint([]endpointCandidate{nvLoud, btRepaired}, "{old-stale-guid}", nvidia.ID, true, nvidia.ID, "Headphones (WH-1000XM5 Stereo)")
	if !ok || ep.ID != btRepaired.ID {
		t.Fatalf("expected friendly name fallback to match re-paired BT headphones, got %+v", ep)
	}
}

func TestParsePulseSinkInputsAndAppSelection(t *testing.T) {
	sample := `
Sink Input #3998
	Driver: PipeWire
	Corked: no
	Mute: no
	Volume: front-left: 65536 / 100% / 0,00 dB,   front-right: 65536 / 100% / 0,00 dB
	Properties:
		node.name = "spotifast.soloist.647c294a3171210d.output"
		media.name = "Soloist output"

Sink Input #4551
	Driver: PipeWire
	Corked: no
	Mute: no
	Volume: aux0: 0 /   0% / -inf dB,   aux1: 0 /   0% / -inf dB
	Properties:
		media.name = "Spotify"
		node.name = "spotify"
		application.name = "Spotify"

Sink Input #4656
	Driver: PipeWire
	Corked: no
	Mute: no
	Volume: front-left: 65536 / 100% / 0,00 dB,   front-right: 65536 / 100% / 0,00 dB
	Properties:
		application.name = "Wwise"
		application.process.binary = "bg3"
		media.name = "bluez_output.88_0E_85_BB_B3_A7.1"
`
	apps := parsePulseSinkInputs(sample)
	if len(apps) != 3 {
		t.Fatalf("expected 3 app streams, got %d: %+v", len(apps), apps)
	}
	if apps[0].Name != "Soloist output" || apps[0].StreamIndex != "3998" || apps[0].Kind != "app" {
		t.Fatalf("unexpected soloist entry: %+v", apps[0])
	}
	if apps[1].ID != "app:spotify" || apps[1].Name != "Spotify" || apps[1].StreamIndex != "4551" {
		t.Fatalf("unexpected spotify entry: %+v", apps[1])
	}
	if apps[2].ID != "app:bg3" || apps[2].Name != "Wwise (bg3)" || apps[2].StreamIndex != "4656" {
		t.Fatalf("unexpected bg3 entry: %+v", apps[2])
	}

	// Smart Auto must pick output devices, NOT individual apps
	dev := endpointCandidate{
		ID:              "bluez_output.88",
		Name:            "BT Headphones",
		Kind:            "device",
		IsMultimediaDef: true,
		IsConsoleDef:    true,
	}
	all := append([]endpointCandidate{dev}, apps...)
	chosen, ok := selectAudioEndpoint(all, "", "", false, "")
	if !ok || chosen.ID != dev.ID {
		t.Fatalf("expected Smart Auto to select device %q, got %+v", dev.ID, chosen)
	}

	// Manual app selection locks onto Spotify stream
	chosen, ok = selectAudioEndpoint(all, "app:spotify", dev.ID, true, dev.ID, "Spotify")
	if !ok || chosen.ID != "app:spotify" || chosen.StreamIndex != "4551" {
		t.Fatalf("expected manual selection to lock onto app:spotify, got %+v", chosen)
	}

	// When chosen app is closed/offline, gracefully fall back to Smart Auto device
	chosen, ok = selectAudioEndpoint([]endpointCandidate{dev}, "app:spotify", dev.ID, false, dev.ID, "Spotify")
	if !ok || chosen.ID != dev.ID {
		t.Fatalf("expected offline app fallback to device %q, got %+v", dev.ID, chosen)
	}
}
