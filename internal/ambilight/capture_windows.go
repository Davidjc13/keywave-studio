//go:build windows

package ambilight

import (
	"syscall"
	"unsafe"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

var (
	modUser32 = syscall.NewLazyDLL("user32.dll")
	modGdi32  = syscall.NewLazyDLL("gdi32.dll")

	procGetDC                  = modUser32.NewProc("GetDC")
	procReleaseDC              = modUser32.NewProc("ReleaseDC")
	procGetSystemMetrics       = modUser32.NewProc("GetSystemMetrics")
	procCreateCompatibleDC     = modGdi32.NewProc("CreateCompatibleDC")
	procDeleteDC               = modGdi32.NewProc("DeleteDC")
	procCreateCompatibleBitmap = modGdi32.NewProc("CreateCompatibleBitmap")
	procDeleteObject           = modGdi32.NewProc("DeleteObject")
	procSelectObject           = modGdi32.NewProc("SelectObject")
	procSetStretchBltMode      = modGdi32.NewProc("SetStretchBltMode")
	procStretchBlt             = modGdi32.NewProc("StretchBlt")
	procGetDIBits              = modGdi32.NewProc("GetDIBits")
)

type winBitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// captureScreenGrid captures a 64x36 GDI desktop thumbnail in <3ms on Windows 10/11.
func captureScreenGrid(rows, cols int) ([][]colorutil.RGB, bool) {
	sw, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	sh, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	if sw == 0 || sh == 0 {
		return nil, false
	}

	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, false
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, false
	}
	defer procDeleteDC.Call(hdcMem)

	const tw, th = 64, 36
	hbmp, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, tw, th)
	if hbmp == 0 {
		return nil, false
	}
	defer procDeleteObject.Call(hbmp)

	oldObj, _, _ := procSelectObject.Call(hdcMem, hbmp)
	defer procSelectObject.Call(hdcMem, oldObj)

	_, _, _ = procSetStretchBltMode.Call(hdcMem, 3) // COLORONCOLOR
	okBlt, _, _ := procStretchBlt.Call(hdcMem, 0, 0, tw, th, hdcScreen, 0, 0, sw, sh, 0x00CC0020)
	if okBlt == 0 {
		return nil, false
	}

	bmi := winBitmapInfoHeader{
		Size:     uint32(unsafe.Sizeof(winBitmapInfoHeader{})),
		Width:    tw,
		Height:   -th, // top-down DIB
		Planes:   1,
		BitCount: 32,
	}
	pix := make([]byte, tw*th*4)
	lines, _, _ := procGetDIBits.Call(
		hdcMem, hbmp, 0, th,
		uintptr(unsafe.Pointer(&pix[0])),
		uintptr(unsafe.Pointer(&bmi)),
		0,
	)
	if lines == 0 {
		return nil, false
	}

	res := make([][]colorutil.RGB, rows)
	for r := 0; r < rows; r++ {
		res[r] = make([]colorutil.RGB, cols)
		y0 := r * th / rows
		y1 := max(y0+1, (r+1)*th/rows)
		for c := 0; c < cols; c++ {
			x0 := c * tw / cols
			x1 := max(x0+1, (c+1)*tw/cols)
			var sr, sg, sb, cnt int
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					off := (y*tw + x) * 4
					sb += int(pix[off])
					sg += int(pix[off+1])
					sr += int(pix[off+2])
					cnt++
				}
			}
			if cnt > 0 {
				res[r][c] = colorutil.BoostSaturation(colorutil.RGB{
					R: uint8(sr / cnt),
					G: uint8(sg / cnt),
					B: uint8(sb / cnt),
				}, 1.45)
			}
		}
	}
	return res, true
}
