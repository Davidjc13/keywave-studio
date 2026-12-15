//go:build windows

package mouse

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modHid      = syscall.NewLazyDLL("hid.dll")
	modSetupApi = syscall.NewLazyDLL("setupapi.dll")

	procHidDGetHidGuid               = modHid.NewProc("HidD_GetHidGuid")
	procHidDGetPreparsedData         = modHid.NewProc("HidD_GetPreparsedData")
	procHidDFreePreparsedData        = modHid.NewProc("HidD_FreePreparsedData")
	procHidPGetCaps                  = modHid.NewProc("HidP_GetCaps")
	procHidDSetFeature               = modHid.NewProc("HidD_SetFeature")
	procHidDGetProductString         = modHid.NewProc("HidD_GetProductString")
	procSetupDiGetClassDevsW         = modSetupApi.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces  = modSetupApi.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceIfDetailW    = modSetupApi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList = modSetupApi.NewProc("SetupDiDestroyDeviceInfoList")
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type winHoltekHID struct {
	h syscall.Handle
}

func (w *winHoltekHID) SendFeature16(pkt [16]byte) error {
	r1, _, err := procHidDSetFeature.Call(
		uintptr(w.h),
		uintptr(unsafe.Pointer(&pkt[0])),
		16,
	)
	runtime.KeepAlive(&pkt)
	if r1 == 0 {
		if err != nil {
			return err
		}
		return fmt.Errorf("HidD_SetFeature failed")
	}
	return nil
}

func (w *winHoltekHID) Close() error {
	if w.h != 0 && w.h != syscall.InvalidHandle {
		return syscall.CloseHandle(w.h)
	}
	return nil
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

func openPlatformHoltekMouse() (hidDevice, bool, string, string) {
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
		if !strings.Contains(lowPath, "vid_04d9") || !strings.Contains(lowPath, "pid_fc61") {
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
			0,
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
		// HIDP_STATUS_SUCCESS = 0x00110000
		st, _, _ := procHidPGetCaps.Call(ppData, uintptr(unsafe.Pointer(&caps)))
		_, _, _ = procHidDFreePreparsedData.Call(ppData)

		if uint32(st) != 0x00110000 || caps.UsagePage != 0xFFA0 || caps.FeatureReportByteLength < 16 {
			_ = syscall.CloseHandle(h)
			continue
		}

		prodBuf := make([]uint16, 128)
		prodName := "USB Gaming Mouse"
		if rStr, _, _ := procHidDGetProductString.Call(uintptr(h), uintptr(unsafe.Pointer(&prodBuf[0])), uintptr(len(prodBuf)*2)); rStr != 0 {
			if s := strings.TrimSpace(syscall.UTF16ToString(prodBuf)); s != "" {
				prodName = s
			}
		}
		return &winHoltekHID{h: h}, true, fmt.Sprintf("%s (04d9:fc61)", prodName), ""
	}

	return nil, false, "", ""
}
