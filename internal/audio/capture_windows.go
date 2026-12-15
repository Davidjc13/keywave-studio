//go:build windows

package audio

import (
	"encoding/binary"
	"math"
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
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	clsidMMDeviceEnumerator = winGUID{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator  = winGUID{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioClient         = winGUID{0x1CB9AD4C, 0xDBFA, 0x4C32, [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidIAudioCaptureClient  = winGUID{0xC8ADBD64, 0xE71E, 0x48A0, [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
)

func comVtbl(obj uintptr, idx int) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	return *(*uintptr)(unsafe.Pointer(vtbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
}

func comRelease(obj uintptr) {
	if obj != 0 {
		_, _, _ = syscall.SyscallN(comVtbl(obj, 2), obj)
	}
}

// streamDesktopAudio captures live Windows 10/11 desktop audio using native WASAPI Loopback (zero external drivers/tools).
func streamDesktopAudio(stopCh <-chan struct{}, onChunk func(mono []float64, sampleRate int)) {
	_, _, _ = procCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED = 0
	defer procCoUninitialize.Call()

	for {
		select {
		case <-stopCh:
			return
		default:
		}

		runWASAPISession(stopCh, onChunk)
		time.Sleep(500 * time.Millisecond)
	}
}

func runWASAPISession(stopCh <-chan struct{}, onChunk func(mono []float64, sampleRate int)) {
	var enumerator uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		23, // CLSCTX_ALL
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if hr != 0 || enumerator == 0 {
		time.Sleep(time.Second)
		return
	}
	defer comRelease(enumerator)

	// IMMDeviceEnumerator::GetDefaultAudioEndpoint(eRender=0, eConsole=0, &device) -> vtbl[4]
	var device uintptr
	hr, _, _ = syscall.SyscallN(comVtbl(enumerator, 4), enumerator, 0, 0, uintptr(unsafe.Pointer(&device)))
	if hr != 0 || device == 0 {
		time.Sleep(time.Second)
		return
	}
	defer comRelease(device)

	// IMMDevice::Activate(IID_IAudioClient, CLSCTX_ALL, NULL, &audioClient) -> vtbl[3]
	var audioClient uintptr
	hr, _, _ = syscall.SyscallN(comVtbl(device, 3), device, uintptr(unsafe.Pointer(&iidIAudioClient)), 23, 0, uintptr(unsafe.Pointer(&audioClient)))
	if hr != 0 || audioClient == 0 {
		return
	}
	defer comRelease(audioClient)

	// IAudioClient::GetMixFormat(&mixFmt) -> vtbl[8]
	var mixFmt uintptr
	hr, _, _ = syscall.SyscallN(comVtbl(audioClient, 8), audioClient, uintptr(unsafe.Pointer(&mixFmt)))
	if hr != 0 || mixFmt == 0 {
		return
	}
	defer procCoTaskMemFree.Call(mixFmt)

	hdrBytes := unsafe.Slice((*byte)(unsafe.Pointer(mixFmt)), 40)
	formatTag := binary.LittleEndian.Uint16(hdrBytes[0:2])
	channels := int(binary.LittleEndian.Uint16(hdrBytes[2:4]))
	sampleRate := int(binary.LittleEndian.Uint32(hdrBytes[4:8]))
	blockAlign := int(binary.LittleEndian.Uint16(hdrBytes[12:14]))
	bitsPerSample := int(binary.LittleEndian.Uint16(hdrBytes[14:16]))
	isFloat := formatTag == 3 || (formatTag == 0xFFFE && bitsPerSample == 32 && binary.LittleEndian.Uint32(hdrBytes[24:28]) == 3)

	if channels < 1 || sampleRate < 8000 || blockAlign < 2 {
		return
	}

	// IAudioClient::Initialize(SHARED=0, LOOPBACK=0x00020000, 50ms=500000, 0, mixFmt, NULL) -> vtbl[3]
	hr, _, _ = syscall.SyscallN(comVtbl(audioClient, 3), audioClient, 0, 0x00020000, 500000, 0, mixFmt, 0)
	if hr != 0 {
		return
	}

	// IAudioClient::GetService(IID_IAudioCaptureClient, &captureClient) -> vtbl[14]
	var captureClient uintptr
	hr, _, _ = syscall.SyscallN(comVtbl(audioClient, 14), audioClient, uintptr(unsafe.Pointer(&iidIAudioCaptureClient)), uintptr(unsafe.Pointer(&captureClient)))
	if hr != 0 || captureClient == 0 {
		return
	}
	defer comRelease(captureClient)

	// IAudioClient::Start() -> vtbl[10]
	hr, _, _ = syscall.SyscallN(comVtbl(audioClient, 10), audioClient)
	if hr != 0 {
		return
	}
	defer syscall.SyscallN(comVtbl(audioClient, 11), audioClient) // Stop()

	targetChunk := max(256, sampleRate/TargetFPS)
	acc := make([]float64, 0, targetChunk*2)
	silenceChunk := make([]float64, targetChunk)

	ticker := time.NewTicker(time.Second / TargetFPS)
	defer ticker.Stop()

	recheckTicks := 0
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
		}

		// Periodically reconnect every ~15s while silent in case default audio device changed in Windows
		recheckTicks++

		gotPackets := false
		for {
			var pktFrames uint32
			hr, _, _ = syscall.SyscallN(comVtbl(captureClient, 5), captureClient, uintptr(unsafe.Pointer(&pktFrames)))
			if hr != 0 {
				return
			}
			if pktFrames == 0 {
				break
			}
			gotPackets = true

			var dataPtr uintptr
			var numFrames uint32
			var flags uint32
			var devPos, qpcPos uint64
			hr, _, _ = syscall.SyscallN(
				comVtbl(captureClient, 3),
				captureClient,
				uintptr(unsafe.Pointer(&dataPtr)),
				uintptr(unsafe.Pointer(&numFrames)),
				uintptr(unsafe.Pointer(&flags)),
				uintptr(unsafe.Pointer(&devPos)),
				uintptr(unsafe.Pointer(&qpcPos)),
			)
			if hr != 0 {
				return
			}

			nF := int(numFrames)
			if flags&0x2 != 0 || dataPtr == 0 { // AUDCLNT_BUFFERFLAGS_SILENT
				for i := 0; i < nF; i++ {
					acc = append(acc, 0)
				}
			} else {
				buf := unsafe.Slice((*byte)(unsafe.Pointer(dataPtr)), nF*blockAlign)
				for i := 0; i < nF; i++ {
					frameOff := i * blockAlign
					var m float64
					if isFloat {
						l := math.Float32frombits(binary.LittleEndian.Uint32(buf[frameOff : frameOff+4]))
						r := l
						if channels >= 2 {
							r = math.Float32frombits(binary.LittleEndian.Uint32(buf[frameOff+4 : frameOff+8]))
						}
						m = 0.5 * float64(l+r)
					} else if bitsPerSample == 16 {
						l := int16(binary.LittleEndian.Uint16(buf[frameOff : frameOff+2]))
						r := l
						if channels >= 2 {
							r = int16(binary.LittleEndian.Uint16(buf[frameOff+2 : frameOff+4]))
						}
						m = (float64(l) + float64(r)) / 65536.0
					}
					if math.IsNaN(m) || math.IsInf(m, 0) {
						m = 0
					}
					acc = append(acc, m)
				}
			}

			_, _, _ = syscall.SyscallN(comVtbl(captureClient, 4), captureClient, uintptr(numFrames))
		}

		// When Windows audio engine pauses clock during complete silence, feed zero chunk so idle standby triggers
		if !gotPackets && len(acc) == 0 {
			if recheckTicks >= TargetFPS*12 {
				return
			}
			onChunk(silenceChunk, sampleRate)
			continue
		}

		for len(acc) >= targetChunk {
			onChunk(acc[:targetChunk], sampleRate)
			acc = acc[targetChunk:]
		}
	}
}
