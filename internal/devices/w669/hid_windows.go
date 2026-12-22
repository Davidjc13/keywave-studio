//go:build windows

package w669

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	winFileFlagOverlapped = 0x40000000
	winErrorIOPending     = 997
	winWaitObject0        = 0x00000000
	winWaitTimeout        = 0x00000102
)

var (
	modHid      = syscall.NewLazyDLL("hid.dll")
	modSetupApi = syscall.NewLazyDLL("setupapi.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procHidDGetHidGuid               = modHid.NewProc("HidD_GetHidGuid")
	procHidDGetPreparsedData         = modHid.NewProc("HidD_GetPreparsedData")
	procHidDFreePreparsedData        = modHid.NewProc("HidD_FreePreparsedData")
	procHidPGetCaps                  = modHid.NewProc("HidP_GetCaps")
	procHidDGetProductString         = modHid.NewProc("HidD_GetProductString")
	procSetupDiGetClassDevsW         = modSetupApi.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces  = modSetupApi.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceIfDetailW    = modSetupApi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList = modSetupApi.NewProc("SetupDiDestroyDeviceInfoList")

	procCreateEventW        = modKernel32.NewProc("CreateEventW")
	procResetEvent          = modKernel32.NewProc("ResetEvent")
	procWaitForSingleObject = modKernel32.NewProc("WaitForSingleObject")
	procGetOverlappedResult = modKernel32.NewProc("GetOverlappedResult")
	procCancelIoEx          = modKernel32.NewProc("CancelIoEx")
	procWriteFile           = modKernel32.NewProc("WriteFile")
	procReadFile            = modKernel32.NewProc("ReadFile")
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type winSpDeviceInterfaceData struct {
	CbSize             uint32
	InterfaceClassGuid winGUID
	Flags              uint32
	Reserved           uintptr
}

type winHidPCaps struct {
	Usage                     uint16
	UsagePage                 uint16
	InputReportByteLength     uint16
	OutputReportByteLength    uint16
	FeatureReportByteLength   uint16
	Reserved                  [17]uint16
	NumberLinkCollectionNodes uint16
	NumberInputButtonCaps     uint16
	NumberInputValueCaps      uint16
	NumberInputDataIndices    uint16
	NumberOutputButtonCaps    uint16
	NumberOutputValueCaps     uint16
	NumberOutputDataIndices   uint16
	NumberFeatureButtonCaps   uint16
	NumberFeatureValueCaps    uint16
	NumberFeatureDataIndices  uint16
}

type winW669HID struct {
	h        syscall.Handle
	readEv   syscall.Handle
	writeEv  syscall.Handle
	readBuf  [ReportLen]byte
	writeBuf [ReportLen]byte
}

func createManualResetEvent() (syscall.Handle, error) {
	r, _, err := procCreateEventW.Call(0, 1, 0, 0)
	if r == 0 {
		return 0, err
	}
	return syscall.Handle(r), nil
}

func (w *winW669HID) WriteReport(pkt [ReportLen]byte) error {
	if w.h == 0 || w.h == syscall.InvalidHandle {
		return fmt.Errorf("w669 HID handle closed")
	}
	w.writeBuf = pkt
	_, _, _ = procResetEvent.Call(uintptr(w.writeEv))
	var ov syscall.Overlapped
	ov.HEvent = w.writeEv

	var written uint32
	r1, _, err := procWriteFile.Call(
		uintptr(w.h),
		uintptr(unsafe.Pointer(&w.writeBuf[0])),
		uintptr(ReportLen),
		uintptr(unsafe.Pointer(&written)),
		uintptr(unsafe.Pointer(&ov)),
	)
	if r1 == 0 {
		if errno, ok := err.(syscall.Errno); !ok || errno != winErrorIOPending {
			return err
		}
		waitRes, _, _ := procWaitForSingleObject.Call(uintptr(w.writeEv), 250)
		if waitRes != winWaitObject0 {
			_, _, _ = procCancelIoEx.Call(uintptr(w.h), uintptr(unsafe.Pointer(&ov)))
			_, _, _ = procGetOverlappedResult.Call(uintptr(w.h), uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&written)), 1)
			return fmt.Errorf("w669 HID write timeout")
		}
		r2, _, err2 := procGetOverlappedResult.Call(uintptr(w.h), uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&written)), 0)
		if r2 == 0 {
			return err2
		}
	}
	runtime.KeepAlive(&ov)
	runtime.KeepAlive(w)
	return nil
}

func (w *winW669HID) ReadReport(timeoutMs int) ([ReportLen]byte, bool, error) {
	var out [ReportLen]byte
	if w.h == 0 || w.h == syscall.InvalidHandle {
		return out, false, fmt.Errorf("w669 HID handle closed")
	}
	_, _, _ = procResetEvent.Call(uintptr(w.readEv))
	var ov syscall.Overlapped
	ov.HEvent = w.readEv

	var got uint32
	r1, _, err := procReadFile.Call(
		uintptr(w.h),
		uintptr(unsafe.Pointer(&w.readBuf[0])),
		uintptr(ReportLen),
		uintptr(unsafe.Pointer(&got)),
		uintptr(unsafe.Pointer(&ov)),
	)
	if r1 == 0 {
		if errno, ok := err.(syscall.Errno); !ok || errno != winErrorIOPending {
			return out, false, err
		}
		waitMs := uint32(0)
		if timeoutMs > 0 {
			waitMs = uint32(timeoutMs)
		}
		waitRes, _, _ := procWaitForSingleObject.Call(uintptr(w.readEv), uintptr(waitMs))
		if waitRes == winWaitTimeout {
			_, _, _ = procCancelIoEx.Call(uintptr(w.h), uintptr(unsafe.Pointer(&ov)))
			_, _, _ = procGetOverlappedResult.Call(uintptr(w.h), uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&got)), 1)
			runtime.KeepAlive(&ov)
			runtime.KeepAlive(w)
			return out, false, nil
		}
		if waitRes != winWaitObject0 {
			_, _, _ = procCancelIoEx.Call(uintptr(w.h), uintptr(unsafe.Pointer(&ov)))
			_, _, _ = procGetOverlappedResult.Call(uintptr(w.h), uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&got)), 1)
			return out, false, fmt.Errorf("w669 HID read wait failed")
		}
		r2, _, err2 := procGetOverlappedResult.Call(uintptr(w.h), uintptr(unsafe.Pointer(&ov)), uintptr(unsafe.Pointer(&got)), 0)
		if r2 == 0 {
			return out, false, err2
		}
	}
	out = w.readBuf
	runtime.KeepAlive(&ov)
	runtime.KeepAlive(w)
	return out, got > 0, nil
}

func (w *winW669HID) Drain() {
	for i := 0; i < 32; i++ {
		_, ok, err := w.ReadReport(0)
		if err != nil || !ok {
			return
		}
	}
}

func (w *winW669HID) Close() error {
	if w.readEv != 0 {
		_ = syscall.CloseHandle(w.readEv)
		w.readEv = 0
	}
	if w.writeEv != 0 {
		_ = syscall.CloseHandle(w.writeEv)
		w.writeEv = 0
	}
	if w.h != 0 && w.h != syscall.InvalidHandle {
		err := syscall.CloseHandle(w.h)
		w.h = syscall.InvalidHandle
		return err
	}
	return nil
}

func openPlatformW669() (hidDevice, bool, string, string) {
	var hidGUID winGUID
	_, _, _ = procHidDGetHidGuid.Call(uintptr(unsafe.Pointer(&hidGUID)))

	// DIGCF_PRESENT (0x02) | DIGCF_DEVICEINTERFACE (0x10) = 0x12
	devInfo, _, _ := procSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&hidGUID)),
		0,
		0,
		0x12,
	)
	if devInfo == 0 || devInfo == ^uintptr(0) {
		return nil, false, "", ""
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devInfo)

	detailCbSize := uint32(8)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		detailCbSize = 6
	}

	for idx := uint32(0); idx < 256; idx++ {
		var ifData winSpDeviceInterfaceData
		ifData.CbSize = uint32(unsafe.Sizeof(ifData))
		ok, _, _ := procSetupDiEnumDeviceInterfaces.Call(
			devInfo,
			0,
			uintptr(unsafe.Pointer(&hidGUID)),
			uintptr(idx),
			uintptr(unsafe.Pointer(&ifData)),
		)
		if ok == 0 {
			break
		}

		var reqSize uint32
		_, _, _ = procSetupDiGetDeviceIfDetailW.Call(
			devInfo,
			uintptr(unsafe.Pointer(&ifData)),
			0,
			0,
			uintptr(unsafe.Pointer(&reqSize)),
			0,
		)
		if reqSize < 8 || reqSize > 4096 {
			continue
		}

		buf := make([]byte, reqSize+8)
		binary.LittleEndian.PutUint32(buf[0:4], detailCbSize)
		ok2, _, _ := procSetupDiGetDeviceIfDetailW.Call(
			devInfo,
			uintptr(unsafe.Pointer(&ifData)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(reqSize),
			0,
			0,
		)
		if ok2 == 0 {
			continue
		}

		u16Count := (len(buf) - 4) / 2
		u16Slice := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[4])), u16Count)
		devPath := syscall.UTF16ToString(u16Slice)
		lowPath := strings.ToLower(devPath)
		if !strings.Contains(lowPath, "vid_2e3c") || (!strings.Contains(lowPath, "pid_c365") && !strings.Contains(lowPath, "pid_c368")) {
			continue
		}

		pathPtr, err := syscall.UTF16PtrFromString(devPath)
		if err != nil {
			continue
		}
		h, err := syscall.CreateFile(
			pathPtr,
			syscall.GENERIC_READ|syscall.GENERIC_WRITE,
			syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
			nil,
			syscall.OPEN_EXISTING,
			winFileFlagOverlapped,
			0,
		)
		if err != nil || h == syscall.InvalidHandle {
			continue
		}

		var ppData uintptr
		rPrep, _, _ := procHidDGetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&ppData)))
		if rPrep == 0 || ppData == 0 {
			_ = syscall.CloseHandle(h)
			continue
		}
		var caps winHidPCaps
		st, _, _ := procHidPGetCaps.Call(ppData, uintptr(unsafe.Pointer(&caps)))
		_, _, _ = procHidDFreePreparsedData.Call(ppData)

		if uint32(st) != 0x00110000 || caps.UsagePage != UsagePage || caps.Usage != Usage || caps.OutputReportByteLength < ReportLen {
			_ = syscall.CloseHandle(h)
			continue
		}

		prodBuf := make([]uint16, 128)
		prodName := "Gaming Keyboard"
		if rStr, _, _ := procHidDGetProductString.Call(uintptr(h), uintptr(unsafe.Pointer(&prodBuf[0])), uintptr(len(prodBuf)*2)); rStr != 0 {
			if s := strings.TrimSpace(syscall.UTF16ToString(prodBuf)); s != "" {
				prodName = s
			}
		}

		readEv, err1 := createManualResetEvent()
		writeEv, err2 := createManualResetEvent()
		if err1 != nil || err2 != nil {
			if readEv != 0 {
				_ = syscall.CloseHandle(readEv)
			}
			if writeEv != 0 {
				_ = syscall.CloseHandle(writeEv)
			}
			_ = syscall.CloseHandle(h)
			continue
		}

		return &winW669HID{
			h:       h,
			readEv:  readEv,
			writeEv: writeEv,
		}, true, prodName, ""
	}

	return nil, false, "", ""
}
