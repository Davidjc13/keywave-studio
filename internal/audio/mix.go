package audio

import (
	"encoding/binary"
	"math"
	"strings"
)

type sampleEncoding uint8

const (
	encUnsupported sampleEncoding = iota
	encFloat32
	encFloat64
	encPCM16
	encPCM24
	encPCM32
	encPCM8
)

type waveFormatInfo struct {
	Encoding      sampleEncoding
	Channels      int
	SampleRate    int
	BlockAlign    int
	BitsPerSample int
}

const (
	waveFormatPCM        = 0x0001
	waveFormatIEEEFloat  = 0x0003
	waveFormatExtensible = 0xFFFE

	activeMeterPeakThreshold = 0.0012
	activeStreamRMSThreshold = 0.00025
)

// parseWaveFormat safely parses a Windows WAVEFORMATEX (18 bytes) or WAVEFORMATEXTENSIBLE (40 bytes) buffer.
func parseWaveFormat(hdr []byte) (waveFormatInfo, bool) {
	if len(hdr) < 18 {
		return waveFormatInfo{}, false
	}
	formatTag := binary.LittleEndian.Uint16(hdr[0:2])
	channels := int(binary.LittleEndian.Uint16(hdr[2:4]))
	sampleRate := int(binary.LittleEndian.Uint32(hdr[4:8]))
	blockAlign := int(binary.LittleEndian.Uint16(hdr[12:14]))
	bitsPerSample := int(binary.LittleEndian.Uint16(hdr[14:16]))
	cbSize := int(binary.LittleEndian.Uint16(hdr[16:18]))

	if channels < 1 || channels > 32 || sampleRate < 4000 || sampleRate > 384000 || blockAlign < 1 {
		return waveFormatInfo{}, false
	}

	subFormat := uint32(formatTag)
	if formatTag == waveFormatExtensible {
		if cbSize < 22 || len(hdr) < 40 {
			return waveFormatInfo{}, false
		}
		// Verify KSDATAFORMAT_SUBTYPE_PCM / IEEE_FLOAT base GUID tail: 0000-0010-8000-00AA00389B71
		subFormat = binary.LittleEndian.Uint32(hdr[24:28])
	}

	var enc sampleEncoding
	switch subFormat {
	case waveFormatIEEEFloat:
		switch bitsPerSample {
		case 32:
			enc = encFloat32
		case 64:
			enc = encFloat64
		}
	case waveFormatPCM:
		switch bitsPerSample {
		case 8:
			enc = encPCM8
		case 16:
			enc = encPCM16
		case 24:
			enc = encPCM24
		case 32:
			enc = encPCM32
		}
	}

	bytesPerSample := bitsPerSample / 8
	if enc == encUnsupported || bytesPerSample < 1 || blockAlign < channels*bytesPerSample {
		return waveFormatInfo{}, false
	}

	return waveFormatInfo{
		Encoding:      enc,
		Channels:      channels,
		SampleRate:    sampleRate,
		BlockAlign:    blockAlign,
		BitsPerSample: bitsPerSample,
	}, true
}

func buildFloat32StereoWaveFormatEx(sampleRate int) [18]byte {
	if sampleRate < 8000 {
		sampleRate = SampleRate
	}
	const channels = 2
	const bitsPerSample = 32
	const blockAlign = channels * (bitsPerSample / 8)
	avgBytes := uint32(sampleRate * blockAlign)

	var b [18]byte
	binary.LittleEndian.PutUint16(b[0:2], waveFormatIEEEFloat)
	binary.LittleEndian.PutUint16(b[2:4], channels)
	binary.LittleEndian.PutUint32(b[4:8], uint32(sampleRate))
	binary.LittleEndian.PutUint32(b[8:12], avgBytes)
	binary.LittleEndian.PutUint16(b[12:14], blockAlign)
	binary.LittleEndian.PutUint16(b[14:16], bitsPerSample)
	binary.LittleEndian.PutUint16(b[16:18], 0)
	return b
}

func readChannelSample(frame []byte, ch int, info waveFormatInfo) float64 {
	bps := info.BitsPerSample / 8
	off := ch * bps
	if off+bps > len(frame) {
		return 0
	}
	var v float64
	switch info.Encoding {
	case encFloat32:
		v = float64(math.Float32frombits(binary.LittleEndian.Uint32(frame[off : off+4])))
	case encFloat64:
		v = math.Float64frombits(binary.LittleEndian.Uint64(frame[off : off+8]))
	case encPCM16:
		s := int16(binary.LittleEndian.Uint16(frame[off : off+2]))
		v = float64(s) / 32768.0
	case encPCM24:
		// Sign-extend 24-bit little-endian integer into int32
		u := uint32(frame[off]) | (uint32(frame[off+1]) << 8) | (uint32(frame[off+2]) << 16)
		s := int32(u<<8) >> 8
		v = float64(s) / 8388608.0
	case encPCM32:
		s := int32(binary.LittleEndian.Uint32(frame[off : off+4]))
		v = float64(s) / 2147483648.0
	case encPCM8:
		v = (float64(frame[off]) - 128.0) / 128.0
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

// appendDecodedMonoFrames decodes multi-channel PCM/Float WASAPI frames into mono samples [-1..1].
// For 5.1/7.1 spatial/headphone surround formats, it preserves full stereo FL/FR gain while mixing
// Center (FC), Subwoofer (LFE), and surround channels so bass and vocals are never lost.
func appendDecodedMonoFrames(dst []float64, buf []byte, numFrames int, info waveFormatInfo) []float64 {
	if numFrames <= 0 || info.BlockAlign <= 0 || len(buf) < numFrames*info.BlockAlign {
		return dst
	}
	ch := info.Channels
	for i := 0; i < numFrames; i++ {
		off := i * info.BlockAlign
		frame := buf[off : off+info.BlockAlign]
		var m float64
		switch {
		case ch == 1:
			m = readChannelSample(frame, 0, info)
		case ch == 2:
			l := readChannelSample(frame, 0, info)
			r := readChannelSample(frame, 1, info)
			m = 0.5 * (l + r)
		case ch == 3:
			l := readChannelSample(frame, 0, info)
			r := readChannelSample(frame, 1, info)
			c := readChannelSample(frame, 2, info)
			m = 0.5*(l+r) + 0.707*c
		default:
			// 4.0 / 5.1 / 7.1 surround: FL(0), FR(1), FC(2), LFE(3), Rear/Side(4+)
			l := readChannelSample(frame, 0, info)
			r := readChannelSample(frame, 1, info)
			c := readChannelSample(frame, 2, info)
			lfe := readChannelSample(frame, 3, info)
			m = 0.5*(l+r) + 0.707*c + 0.707*lfe
			for extra := 4; extra < ch; extra++ {
				m += 0.35 * readChannelSample(frame, extra, info)
			}
		}
		if math.IsNaN(m) || math.IsInf(m, 0) {
			m = 0
		} else if m > 1.5 {
			m = 1.5
		} else if m < -1.5 {
			m = -1.5
		}
		dst = append(dst, m)
	}
	return dst
}

type endpointCandidate struct {
	ID              string
	Name            string
	Kind            string // "device" (default/empty) or "app"
	Detail          string
	StreamIndex     string // Linux PulseAudio/PipeWire sink-input index when Kind == "app"
	AppName         string
	Binary          string
	MediaName       string
	Peak            float64
	Running         bool // e.g. PulseAudio/PipeWire RUNNING state when Peak isn't metered
	IsMultimediaDef bool
	IsConsoleDef    bool
	IsCommDef       bool
}

func normalizeSourcePref(src string) string {
	s := strings.TrimSpace(src)
	if strings.EqualFold(s, "auto") || strings.EqualFold(s, "default") {
		return ""
	}
	return s
}

func matchEndpointPref(endpoints []endpointCandidate, pref string) (endpointCandidate, bool) {
	p := normalizeSourcePref(pref)
	if p == "" {
		return endpointCandidate{}, false
	}
	for _, ep := range endpoints {
		if ep.ID == p {
			return ep, true
		}
	}
	for _, ep := range endpoints {
		if strings.EqualFold(ep.Name, p) {
			return ep, true
		}
	}
	lowPref := strings.ToLower(p)
	for _, ep := range endpoints {
		if strings.Contains(strings.ToLower(ep.Name), lowPref) || strings.Contains(strings.ToLower(ep.ID), lowPref) {
			return ep, true
		}
	}
	return endpointCandidate{}, false
}

// selectAudioEndpoint picks the best render endpoint to capture.
//   - If preferred (or preferredName fallback) is set, locks onto that manual channel whenever it is connected.
//     If the preferred device is currently unplugged/offline, falls back gracefully to Smart Auto until it reconnects.
//   - In Smart Auto (""):
//     1. Immediately follows a newly changed Windows/Linux default multimedia output (e.g. plugging in BT headphones).
//     2. If the default output is silent (e.g. Monitor/NVIDIA HDMI) while another active output (e.g. BT headphones
//        via per-app routing, Volume Mixer, or Communications role) is actively playing audio, automatically switches
//        to the endpoint that is actually outputting audio.
func selectAudioEndpoint(
	endpoints []endpointCandidate,
	preferred string,
	curID string,
	curHasSignal bool,
	prevMultimediaDefID string,
	preferredName ...string,
) (endpointCandidate, bool) {
	if len(endpoints) == 0 {
		return endpointCandidate{}, false
	}

	if ep, ok := matchEndpointPref(endpoints, preferred); ok {
		return ep, true
	}
	if len(preferredName) > 0 {
		if ep, ok := matchEndpointPref(endpoints, preferredName[0]); ok {
			return ep, true
		}
	}

	var multiDef, consoleDef, commDef, curEp *endpointCandidate
	var loudest *endpointCandidate
	var firstDevice *endpointCandidate
	for i := range endpoints {
		ep := &endpoints[i]
		// Smart Auto only selects output devices, never individual app streams unless explicitly chosen.
		if ep.Kind == "app" {
			continue
		}
		if firstDevice == nil {
			firstDevice = ep
		}
		if ep.IsMultimediaDef && multiDef == nil {
			multiDef = ep
		}
		if ep.IsConsoleDef && consoleDef == nil {
			consoleDef = ep
		}
		if ep.IsCommDef && commDef == nil {
			commDef = ep
		}
		if curID != "" && ep.ID == curID {
			curEp = ep
		}
		if loudest == nil || ep.Peak > loudest.Peak || (ep.Running && !loudest.Running && ep.Peak == loudest.Peak) {
			loudest = ep
		}
	}

	defEp := multiDef
	if defEp == nil {
		defEp = consoleDef
	}
	if defEp == nil {
		defEp = commDef
	}
	if defEp == nil {
		defEp = firstDevice
	}
	if defEp == nil {
		return endpointCandidate{}, false
	}

	// 1. If OS default multimedia device just transitioned (e.g. user connected BT headphones), follow it immediately.
	if multiDef != nil && prevMultimediaDefID != "" && multiDef.ID != prevMultimediaDefID {
		return *multiDef, true
	}

	epIsAudible := func(ep *endpointCandidate) bool {
		if ep == nil {
			return false
		}
		return ep.Peak >= activeMeterPeakThreshold || ep.Running
	}

	// 2. If the OS default device itself is actively playing audio, prefer it.
	if epIsAudible(defEp) {
		return *defEp, true
	}

	// 3. If our currently captured device is actively playing audio (while default is silent), stay locked onto it.
	if curEp != nil && (curHasSignal || epIsAudible(curEp)) {
		return *curEp, true
	}

	// 4. If another endpoint (e.g. BT headphones routed per-app or on Communications role) has live audio while default is silent, hop to it!
	if epIsAudible(loudest) {
		return *loudest, true
	}

	// 5. All endpoints are currently silent: park on the OS default multimedia endpoint so startup latency is zero when playback starts.
	return *defEp, true
}

func parsePulseProp(line string) (string, string, bool) {
	eq := strings.IndexByte(line, '=')
	if eq <= 0 {
		return "", "", false
	}
	k := strings.TrimSpace(line[:eq])
	v := strings.TrimSpace(line[eq+1:])
	v = strings.Trim(v, `"`)
	return k, v, true
}

// parsePulseSinkInputs parses `pactl list sink-inputs` output into deduplicated per-program audio candidates.
func parsePulseSinkInputs(out string) []endpointCandidate {
	type rawStream struct {
		idx       string
		corked    bool
		muted     bool
		zeroVol   bool
		appName   string
		binary    string
		nodeName  string
		mediaName string
	}

	var streams []rawStream
	var cur rawStream
	inStream := false
	inProps := false

	flush := func() {
		if inStream && cur.idx != "" {
			streams = append(streams, cur)
		}
		cur = rawStream{}
		inProps = false
	}

	for _, rawLine := range strings.Split(out, "\n") {
		line := strings.TrimSpace(rawLine)
		if v, ok := strings.CutPrefix(line, "Sink Input #"); ok {
			flush()
			inStream = true
			cur.idx = strings.TrimSpace(v)
			continue
		}
		if !inStream {
			continue
		}
		if line == "Properties:" {
			inProps = true
			continue
		}
		if !inProps {
			if v, ok := strings.CutPrefix(line, "Corked:"); ok {
				cur.corked = strings.EqualFold(strings.TrimSpace(v), "yes")
			} else if v, ok := strings.CutPrefix(line, "Mute:"); ok {
				cur.muted = strings.EqualFold(strings.TrimSpace(v), "yes")
			} else if v, ok := strings.CutPrefix(line, "Volume:"); ok {
				// Mark zero volume only if every reported percentage is 0%
				cur.zeroVol = strings.Contains(v, "/   0%") || strings.Contains(v, "/ 0%")
				if cur.zeroVol {
					// If any channel is non-zero (e.g. "100%" or "50%"), clear zeroVol
					for _, part := range strings.Split(v, ",") {
						if pIdx := strings.IndexByte(part, '%'); pIdx > 0 {
							sub := strings.TrimSpace(part[:pIdx])
							if slash := strings.LastIndexByte(sub, '/'); slash >= 0 {
								sub = strings.TrimSpace(sub[slash+1:])
							}
							if sub != "0" && sub != "" {
								cur.zeroVol = false
								break
							}
						}
					}
				}
			}
			continue
		}
		k, v, ok := parsePulseProp(line)
		if !ok || v == "" {
			continue
		}
		switch k {
		case "application.name":
			cur.appName = v
		case "application.process.binary":
			cur.binary = v
		case "node.name":
			cur.nodeName = v
		case "media.name":
			cur.mediaName = v
		}
	}
	flush()

	scoreOf := func(s rawStream) int {
		sc := 0
		if !s.corked {
			sc += 4
		}
		if !s.muted {
			sc += 2
		}
		if !s.zeroVol {
			sc += 1
		}
		return sc
	}

	type bestEntry struct {
		cand  endpointCandidate
		score int
	}
	byID := make(map[string]bestEntry, len(streams))
	order := make([]string, 0, len(streams))

	for _, s := range streams {
		// Ignore KeyWave's own capture processes if they ever show up
		lowBin := strings.ToLower(s.binary)
		lowApp := strings.ToLower(s.appName)
		if strings.Contains(lowBin, "parecord") || strings.Contains(lowBin, "keywave") || strings.Contains(lowApp, "keywave") {
			continue
		}

		// Stable key: prefer binary, then application.name, then node.name, then media.name
		keySrc := s.binary
		if keySrc == "" {
			keySrc = s.appName
		}
		if keySrc == "" {
			keySrc = s.nodeName
		}
		if keySrc == "" {
			keySrc = s.mediaName
		}
		if keySrc == "" {
			continue
		}
		id := "app:" + strings.ToLower(strings.TrimSpace(keySrc))

		// Human-readable display name
		name := s.appName
		if name != "" && s.binary != "" &&
			!strings.EqualFold(name, s.binary) &&
			!strings.Contains(strings.ToLower(name), strings.ToLower(s.binary)) {
			name = name + " (" + s.binary + ")"
		}
		if name == "" {
			if s.mediaName != "" {
				name = s.mediaName
			} else if s.binary != "" {
				name = s.binary
			} else {
				name = s.nodeName
			}
		}

		detail := ""
		if s.mediaName != "" && !strings.EqualFold(s.mediaName, name) && !strings.HasPrefix(s.mediaName, "bluez_output.") && !strings.HasPrefix(s.mediaName, "alsa_output.") {
			detail = s.mediaName
		} else if s.binary != "" && !strings.EqualFold(s.binary, name) {
			detail = s.binary
		}

		cand := endpointCandidate{
			ID:          id,
			Name:        name,
			Kind:        "app",
			Detail:      detail,
			StreamIndex: s.idx,
			AppName:     s.appName,
			Binary:      s.binary,
			MediaName:   s.mediaName,
			Running:     !s.corked && !s.muted,
		}
		sc := scoreOf(s)
		if prev, exists := byID[id]; exists {
			if sc >= prev.score {
				byID[id] = bestEntry{cand: cand, score: sc}
			}
		} else {
			byID[id] = bestEntry{cand: cand, score: sc}
			order = append(order, id)
		}
	}

	res := make([]endpointCandidate, 0, len(order))
	for _, id := range order {
		res = append(res, byID[id].cand)
	}
	return res
}
