//go:build windows

package audio

import (
	"encoding/binary"
	"math"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	modOle32             = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoUninitialize   = modOle32.NewProc("CoUninitialize")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = modOle32.NewProc("CoTaskMemFree")
	procPropVariantClear = modOle32.NewProc("PropVariantClear")
)

type comObject struct {
	vtbl *[20]uintptr
}

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type winPropertyKey struct {
	Fmtid winGUID
	Pid   uint32
}

type winPropVariant struct {
	Vt         uint16
	Reserved1  uint16
	Reserved2  uint16
	Reserved3  uint16
	ValPtr     *uint16
	ValPadding [16]byte
}

var (
	clsidMMDeviceEnumerator   = winGUID{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator    = winGUID{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioClient           = winGUID{0x1CB9AD4C, 0xDBFA, 0x4C32, [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidIAudioCaptureClient    = winGUID{0xC8ADBD64, 0xE71E, 0x48A0, [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
	iidIAudioMeterInformation = winGUID{0xC02216F6, 0x8C67, 0x4B5B, [8]byte{0x9D, 0x00, 0xD0, 0x08, 0xE7, 0x3E, 0x00, 0x64}}

	// PKEY_Device_FriendlyName: {a45c254e-df1c-4efd-8020-67d146a850e0}, 14
	pkeyDeviceFriendlyName = winPropertyKey{
		Fmtid: winGUID{0xA45C254E, 0xDF1C, 0x4EFD, [8]byte{0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0}},
		Pid:   14,
	}
)

const (
	clsctxAll      = 23
	eRender        = 0
	eConsole       = 0
	eMultimedia    = 1
	eComm          = 2
	devStateActive = 0x00000001
	vtLPWSTR       = 31

	audclntStreamFlagsLoopback       = 0x00020000
	audclntStreamFlagsAutoConvertPCM = 0x80000000
	audclntStreamFlagsSRCDefaultQual = 0x08000000
	audclntBufferFlagsSilent         = 0x00000002
)

func hrFailed(hr uintptr) bool {
	return int32(hr) < 0
}

func comPtr(obj *comObject) uintptr {
	return uintptr(unsafe.Pointer(obj))
}

func comRelease(obj *comObject) {
	if obj != nil && obj.vtbl != nil {
		_, _, _ = syscall.SyscallN(obj.vtbl[2], comPtr(obj))
	}
}

func utf16PtrToString(ptr *uint16) string {
	if ptr == nil {
		return ""
	}
	n := 0
	base := unsafe.Pointer(ptr)
	for n < 1024 {
		ch := *(*uint16)(unsafe.Add(base, n*2))
		if ch == 0 {
			break
		}
		n++
	}
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice(ptr, n))
}

func getDeviceID(device *comObject) string {
	if device == nil {
		return ""
	}
	// IMMDevice::GetId(&pwszID) -> vtbl[5]
	var idPtr *uint16
	hr, _, _ := syscall.SyscallN(device.vtbl[5], comPtr(device), uintptr(unsafe.Pointer(&idPtr)))
	if hrFailed(hr) || idPtr == nil {
		return ""
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(idPtr)))
	return utf16PtrToString(idPtr)
}

func getDeviceFriendlyName(device *comObject) string {
	if device == nil {
		return ""
	}
	// IMMDevice::OpenPropertyStore(STGM_READ=0, &propStore) -> vtbl[4]
	var store *comObject
	hr, _, _ := syscall.SyscallN(device.vtbl[4], comPtr(device), 0, uintptr(unsafe.Pointer(&store)))
	if hrFailed(hr) || store == nil {
		return ""
	}
	defer comRelease(store)

	// IPropertyStore::GetValue(&PKEY_Device_FriendlyName, &pv) -> vtbl[5]
	var pv winPropVariant
	hr, _, _ = syscall.SyscallN(
		store.vtbl[5],
		comPtr(store),
		uintptr(unsafe.Pointer(&pkeyDeviceFriendlyName)),
		uintptr(unsafe.Pointer(&pv)),
	)
	if hrFailed(hr) {
		return ""
	}
	defer procPropVariantClear.Call(uintptr(unsafe.Pointer(&pv)))

	if pv.Vt == vtLPWSTR && pv.ValPtr != nil {
		return strings.TrimSpace(utf16PtrToString(pv.ValPtr))
	}
	return ""
}

func getDeviceMeterPeak(device *comObject) float64 {
	if device == nil {
		return 0
	}
	// IMMDevice::Activate(IID_IAudioMeterInformation, CLSCTX_ALL, NULL, &meter) -> vtbl[3]
	var meter *comObject
	hr, _, _ := syscall.SyscallN(
		device.vtbl[3],
		comPtr(device),
		uintptr(unsafe.Pointer(&iidIAudioMeterInformation)),
		clsctxAll,
		0,
		uintptr(unsafe.Pointer(&meter)),
	)
	if hrFailed(hr) || meter == nil {
		return 0
	}
	defer comRelease(meter)

	// IAudioMeterInformation::GetPeakValue(&peak) -> vtbl[3]
	var peak float32
	hr, _, _ = syscall.SyscallN(meter.vtbl[3], comPtr(meter), uintptr(unsafe.Pointer(&peak)))
	if hrFailed(hr) {
		return 0
	}
	p := float64(peak)
	if math.IsNaN(p) || math.IsInf(p, 0) || p < 0 {
		return 0
	}
	return p
}

func getDefaultEndpointID(enumerator *comObject, role uintptr) string {
	// IMMDeviceEnumerator::GetDefaultAudioEndpoint(eRender=0, role, &device) -> vtbl[4]
	var dev *comObject
	hr, _, _ := syscall.SyscallN(enumerator.vtbl[4], comPtr(enumerator), eRender, role, uintptr(unsafe.Pointer(&dev)))
	if hrFailed(hr) || dev == nil {
		return ""
	}
	defer comRelease(dev)
	return getDeviceID(dev)
}

func enumWindowsRenderEndpoints(enumerator *comObject) ([]endpointCandidate, string) {
	multiID := getDefaultEndpointID(enumerator, eMultimedia)
	consoleID := getDefaultEndpointID(enumerator, eConsole)
	commID := getDefaultEndpointID(enumerator, eComm)
	if multiID == "" {
		multiID = consoleID
	}

	// IMMDeviceEnumerator::EnumAudioEndpoints(eRender=0, DEVICE_STATE_ACTIVE=1, &collection) -> vtbl[3]
	var collection *comObject
	hr, _, _ := syscall.SyscallN(
		enumerator.vtbl[3],
		comPtr(enumerator),
		eRender,
		devStateActive,
		uintptr(unsafe.Pointer(&collection)),
	)
	if hrFailed(hr) || collection == nil {
		return nil, multiID
	}
	defer comRelease(collection)

	// IMMDeviceCollection::GetCount(&count) -> vtbl[3]
	var count uint32
	hr, _, _ = syscall.SyscallN(collection.vtbl[3], comPtr(collection), uintptr(unsafe.Pointer(&count)))
	if hrFailed(hr) || count == 0 {
		return nil, multiID
	}
	if count > 64 {
		count = 64
	}

	out := make([]endpointCandidate, 0, count)
	for i := uint32(0); i < count; i++ {
		// IMMDeviceCollection::Item(i, &dev) -> vtbl[4]
		var dev *comObject
		hr, _, _ = syscall.SyscallN(collection.vtbl[4], comPtr(collection), uintptr(i), uintptr(unsafe.Pointer(&dev)))
		if hrFailed(hr) || dev == nil {
			continue
		}
		id := getDeviceID(dev)
		name := getDeviceFriendlyName(dev)
		if name == "" {
			name = "Audio Output"
		}
		peak := getDeviceMeterPeak(dev)
		comRelease(dev)
		if id == "" {
			continue
		}
		out = append(out, endpointCandidate{
			ID:              id,
			Name:            name,
			Peak:            peak,
			IsMultimediaDef: id == multiID,
			IsConsoleDef:    id == consoleID,
			IsCommDef:       id == commID,
		})
	}
	return out, multiID
}

func openRenderDevice(enumerator *comObject, targetID string) *comObject {
	if targetID != "" {
		if wPtr, err := syscall.UTF16PtrFromString(targetID); err == nil {
			// IMMDeviceEnumerator::GetDevice(pwstrId, &device) -> vtbl[5]
			var dev *comObject
			hr, _, _ := syscall.SyscallN(
				enumerator.vtbl[5],
				comPtr(enumerator),
				uintptr(unsafe.Pointer(wPtr)),
				uintptr(unsafe.Pointer(&dev)),
			)
			runtime.KeepAlive(wPtr)
			if !hrFailed(hr) && dev != nil {
				return dev
			}
		}
	}

	for _, role := range []uintptr{eMultimedia, eConsole, eComm} {
		var dev *comObject
		hr, _, _ := syscall.SyscallN(enumerator.vtbl[4], comPtr(enumerator), eRender, role, uintptr(unsafe.Pointer(&dev)))
		if !hrFailed(hr) && dev != nil {
			return dev
		}
	}
	return nil
}

func activateAudioClient(device *comObject) *comObject {
	// IMMDevice::Activate(IID_IAudioClient, CLSCTX_ALL, NULL, &audioClient) -> vtbl[3]
	var audioClient *comObject
	hr, _, _ := syscall.SyscallN(
		device.vtbl[3],
		comPtr(device),
		uintptr(unsafe.Pointer(&iidIAudioClient)),
		clsctxAll,
		0,
		uintptr(unsafe.Pointer(&audioClient)),
	)
	if hrFailed(hr) || audioClient == nil {
		return nil
	}
	return audioClient
}

func initLoopbackAudioClient(device *comObject) (*comObject, waveFormatInfo, bool) {
	ac := activateAudioClient(device)
	if ac == nil {
		return nil, waveFormatInfo{}, false
	}

	// IAudioClient::GetMixFormat(&mixFmt) -> vtbl[8]
	var mixFmt *byte
	hr, _, _ := syscall.SyscallN(ac.vtbl[8], comPtr(ac), uintptr(unsafe.Pointer(&mixFmt)))
	var nativeInfo waveFormatInfo
	nativeOK := false
	fallbackRate := SampleRate

	if !hrFailed(hr) && mixFmt != nil {
		defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(mixFmt)))
		baseHdr := unsafe.Slice(mixFmt, 18)
		cbSize := int(binary.LittleEndian.Uint16(baseHdr[16:18]))
		if cbSize < 0 {
			cbSize = 0
		} else if cbSize > 110 {
			cbSize = 110
		}
		fullHdr := unsafe.Slice(mixFmt, 18+cbSize)
		nativeInfo, nativeOK = parseWaveFormat(fullHdr)
		if r := int(binary.LittleEndian.Uint32(baseHdr[4:8])); r >= 8000 && r <= 384000 {
			fallbackRate = r
		}
	}

	// 1. Try native device mix format with 200ms ring capacity (prevents buffer errors on high-period Bluetooth A2DP drivers, zero added latency).
	if nativeOK && mixFmt != nil {
		for _, bufDur := range []uintptr{2000000, 0} {
			if ac == nil {
				ac = activateAudioClient(device)
				if ac == nil {
					break
				}
			}
			// IAudioClient::Initialize(SHARED=0, LOOPBACK, hnsBufferDuration, 0, mixFmt, NULL) -> vtbl[3]
			hr, _, _ = syscall.SyscallN(ac.vtbl[3], comPtr(ac), 0, audclntStreamFlagsLoopback, bufDur, 0, uintptr(unsafe.Pointer(mixFmt)), 0)
			if !hrFailed(hr) {
				return ac, nativeInfo, true
			}
			comRelease(ac)
			ac = nil
		}
	}

	// 2. Fallback: ask Windows Audio Engine to auto-convert exotic Bluetooth / vendor subformats into clean 32-bit IEEE Float stereo.
	comRelease(ac)
	ac = activateAudioClient(device)
	if ac == nil {
		return nil, waveFormatInfo{}, false
	}
	fbFmt := buildFloat32StereoWaveFormatEx(fallbackRate)
	fbInfo, _ := parseWaveFormat(fbFmt[:])
	autoFlags := uintptr(audclntStreamFlagsLoopback | audclntStreamFlagsAutoConvertPCM | audclntStreamFlagsSRCDefaultQual)
	hr, _, _ = syscall.SyscallN(ac.vtbl[3], comPtr(ac), 0, autoFlags, 2000000, 0, uintptr(unsafe.Pointer(&fbFmt[0])), 0)
	runtime.KeepAlive(&fbFmt)
	if !hrFailed(hr) {
		return ac, fbInfo, true
	}

	comRelease(ac)
	return nil, waveFormatInfo{}, false
}

// streamDesktopAudio captures live Windows 10/11 desktop audio using native WASAPI Loopback,
// automatically following Bluetooth headphones, default endpoint changes, and non-default active audio outputs.
func streamDesktopAudio(
	eng *Engine,
	stopCh <-chan struct{},
	sourceCh <-chan struct{},
	refreshCh <-chan struct{},
	onChunk func(mono []float64, sampleRate int),
) {
	// Pin goroutine to a single OS thread so COM apartment initialization stays valid across every device reconnect.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hrInit, _, _ := procCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED = 0
	if uint32(hrInit) == 0 || uint32(hrInit) == 1 {
		defer procCoUninitialize.Call()
	}

	prevMultiID := ""
	for {
		select {
		case <-stopCh:
			return
		default:
		}

		fastSwitch := runWASAPISession(eng, stopCh, sourceCh, refreshCh, &prevMultiID, onChunk)
		if fastSwitch {
			time.Sleep(25 * time.Millisecond)
		} else {
			select {
			case <-stopCh:
				return
			case <-sourceCh:
			case <-refreshCh:
			case <-time.After(450 * time.Millisecond):
			}
		}
	}
}

func runWASAPISession(
	eng *Engine,
	stopCh <-chan struct{},
	sourceCh <-chan struct{},
	refreshCh <-chan struct{},
	prevMultiID *string,
	onChunk func(mono []float64, sampleRate int),
) bool {
	var enumerator *comObject
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if hrFailed(hr) || enumerator == nil {
		return false
	}
	defer comRelease(enumerator)

	endpoints, multiID := enumWindowsRenderEndpoints(enumerator)
	prefID, prefName := eng.PreferredSourceInfo()
	target, hasTarget := selectAudioEndpoint(endpoints, prefID, "", false, *prevMultiID, prefName)
	if multiID != "" {
		*prevMultiID = multiID
	}

	device := openRenderDevice(enumerator, target.ID)
	if device == nil {
		eng.updateStatus("", "", candidatesToDeviceInfos(endpoints))
		return false
	}
	defer comRelease(device)

	if !hasTarget || target.ID == "" {
		target.ID = getDeviceID(device)
		target.Name = getDeviceFriendlyName(device)
	}
	if target.Name == "" {
		target.Name = "Windows Audio Output"
	}
	eng.updateStatus(target.ID, target.Name, candidatesToDeviceInfos(endpoints))

	audioClient, fmtInfo, ok := initLoopbackAudioClient(device)
	if !ok || audioClient == nil {
		return false
	}
	defer comRelease(audioClient)

	// IAudioClient::GetService(IID_IAudioCaptureClient, &captureClient) -> vtbl[14]
	var captureClient *comObject
	hr, _, _ = syscall.SyscallN(
		audioClient.vtbl[14],
		comPtr(audioClient),
		uintptr(unsafe.Pointer(&iidIAudioCaptureClient)),
		uintptr(unsafe.Pointer(&captureClient)),
	)
	if hrFailed(hr) || captureClient == nil {
		return false
	}
	defer comRelease(captureClient)

	// IAudioClient::Start() -> vtbl[10]
	hr, _, _ = syscall.SyscallN(audioClient.vtbl[10], comPtr(audioClient))
	if hrFailed(hr) {
		return false
	}
	defer syscall.SyscallN(audioClient.vtbl[11], comPtr(audioClient)) // Stop()

	sampleRate := fmtInfo.SampleRate
	targetChunk := max(256, sampleRate/TargetFPS)
	acc := make([]float64, 0, targetChunk*4)
	silenceChunk := make([]float64, targetChunk)

	ticker := time.NewTicker(time.Second / TargetFPS)
	defer ticker.Stop()

	checkTicks := 0
	windowMaxRMS := 0.0

	for {
		forceRefresh := false
		select {
		case <-stopCh:
			return false
		case <-sourceCh:
			return true
		case <-refreshCh:
			forceRefresh = true
		case <-ticker.C:
		}

		prevLen := len(acc)
		gotPackets := false
		for {
			// IAudioCaptureClient::GetNextPacketSize(&pktFrames) -> vtbl[5]
			var pktFrames uint32
			hr, _, _ = syscall.SyscallN(captureClient.vtbl[5], comPtr(captureClient), uintptr(unsafe.Pointer(&pktFrames)))
			if hrFailed(hr) {
				return false
			}
			if pktFrames == 0 {
				break
			}
			gotPackets = true

			// IAudioCaptureClient::GetBuffer(&dataPtr, &numFrames, &flags, &devPos, &qpcPos) -> vtbl[3]
			var dataPtr *byte
			var numFrames uint32
			var flags uint32
			var devPos, qpcPos uint64
			hr, _, _ = syscall.SyscallN(
				captureClient.vtbl[3],
				comPtr(captureClient),
				uintptr(unsafe.Pointer(&dataPtr)),
				uintptr(unsafe.Pointer(&numFrames)),
				uintptr(unsafe.Pointer(&flags)),
				uintptr(unsafe.Pointer(&devPos)),
				uintptr(unsafe.Pointer(&qpcPos)),
			)
			if hrFailed(hr) {
				return false
			}
			if numFrames == 0 {
				_, _, _ = syscall.SyscallN(captureClient.vtbl[4], comPtr(captureClient), 0)
				break
			}

			nF := int(numFrames)
			if flags&audclntBufferFlagsSilent != 0 || dataPtr == nil {
				for i := 0; i < nF; i++ {
					acc = append(acc, 0)
				}
			} else {
				buf := unsafe.Slice(dataPtr, nF*fmtInfo.BlockAlign)
				acc = appendDecodedMonoFrames(acc, buf, nF, fmtInfo)
			}

			// IAudioCaptureClient::ReleaseBuffer(numFrames) -> vtbl[4]
			hr, _, _ = syscall.SyscallN(captureClient.vtbl[4], comPtr(captureClient), uintptr(numFrames))
			if hrFailed(hr) {
				return false
			}
		}

		if added := acc[prevLen:]; len(added) > 0 {
			var sumSq float64
			for _, v := range added {
				sumSq += v * v
			}
			rms := math.Sqrt(sumSq / float64(len(added)))
			if rms > windowMaxRMS {
				windowMaxRMS = rms
			}
		}

		// Every ~1s, check for Bluetooth headphone hotplug, default output transitions, or audio playing on another endpoint
		// even if the old Monitor/NVIDIA endpoint is still emitting silent WASAPI packets!
		checkTicks++
		if forceRefresh || checkTicks >= TargetFPS {
			curHasSignal := windowMaxRMS >= activeStreamRMSThreshold
			if checkTicks >= TargetFPS {
				checkTicks = 0
				windowMaxRMS = 0
			}

			eps, mID := enumWindowsRenderEndpoints(enumerator)
			pID, pName := eng.PreferredSourceInfo()
			nextEp, hasNext := selectAudioEndpoint(eps, pID, target.ID, curHasSignal, *prevMultiID, pName)
			if mID != "" {
				*prevMultiID = mID
			}
			eng.updateStatus(target.ID, target.Name, candidatesToDeviceInfos(eps))

			if hasNext && nextEp.ID != "" && nextEp.ID != target.ID {
				return true
			}
		}

		if !gotPackets && len(acc) == 0 {
			onChunk(silenceChunk, sampleRate)
			continue
		}

		for len(acc) >= targetChunk {
			onChunk(acc[:targetChunk], sampleRate)
			acc = acc[targetChunk:]
		}
	}
}
