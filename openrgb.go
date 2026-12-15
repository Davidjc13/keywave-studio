package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

type RGB struct {
	R uint8 `json:"r"`
	G uint8 `json:"g"`
	B uint8 `json:"b"`
}

type KeyCell struct {
	Row     int    `json:"row"`
	Col     int    `json:"col"`
	RowSpan int    `json:"row_span"`
	ColSpan int    `json:"col_span"`
	LED     int    `json:"led"`
	Label   string `json:"label"`
	Span    []int  `json:"span"`
}

type DeviceSummary struct {
	DevIdx    int    `json:"dev_idx"`
	Name      string `json:"name"`
	Type      int    `json:"type"`
	NumLEDs   int    `json:"num_leds"`
	Rows      int    `json:"rows"`
	Cols      int    `json:"cols"`
	HasDirect bool   `json:"has_direct"`
	LayoutTag string `json:"layout_tag"` // e.g. "Full-Size (6×21)", "TKL (6×18)", "60% (5×15)", "5-Zone", "Single-Zone"
}

type SyncTarget struct {
	DevIdx     int
	Name       string
	NumLEDs    int
	HasDirect  bool
	StaticMode *modeMeta
}

type modeMeta struct {
	Index      int
	Value      int32
	Flags      uint32
	SpeedMin   uint32
	SpeedMax   uint32
	BrightMin  uint32
	BrightMax  uint32
	ColorsMin  uint32
	ColorsMax  uint32
	Speed      uint32
	Brightness uint32
	Direction  uint32
	ColorMode  uint32
	NumColors  int
}

const (
	orgbPktRequestControllerCount = 0
	orgbPktRequestControllerData  = 1
	orgbPktRequestProtocolVersion = 40
	orgbPktSetClientName          = 50
	orgbPktDeviceListUpdated      = 100
	orgbPktRequestRescanDevices   = 140
	orgbPktUpdateLEDs             = 1050
	orgbPktSetCustomMode          = 1100
	orgbPktUpdateMode             = 1101
)

type KeyboardInfo struct {
	DevIdx      int             `json:"dev_idx"`
	Name        string          `json:"name"`
	NumLEDs     int             `json:"num_leds"`
	Rows        int             `json:"rows"`
	Cols        int             `json:"cols"`
	LayoutTag   string          `json:"layout_tag"`
	HasDirect   bool            `json:"has_direct"`
	HasKeyboard bool            `json:"has_keyboard"`
	StaticMode  *modeMeta       `json:"-"`
	Grid        []int           `json:"grid"`
	LEDNames    []string        `json:"led_names"`
	Cells       []KeyCell       `json:"cells"`
	Keyboards   []DeviceSummary `json:"keyboards"`
	SyncDevices []string        `json:"sync_devices"`
	Connected   bool            `json:"connected"`
}

type OpenRGBClient struct {
	mu            sync.Mutex
	conn          net.Conn
	info          KeyboardInfo
	syncTargets   []SyncTarget
	preferredKB   string
	knownKBs      map[string]bool
	hasSeenScan   bool
	listUpdatedAt time.Time
}

func NewOpenRGBClient() *OpenRGBClient {
	return &OpenRGBClient{
		info:     KeyboardInfo{DevIdx: -1},
		knownKBs: make(map[string]bool),
	}
}

func (c *OpenRGBClient) SetPreferredKeyboard(name string) {
	c.mu.Lock()
	changed := c.preferredKB != name
	c.preferredKB = name
	if changed && c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
		c.info.Connected = false
	}
	c.mu.Unlock()
}

func (c *OpenRGBClient) Info() KeyboardInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.info
}

func (c *OpenRGBClient) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	c.info.Connected = false
	c.listUpdatedAt = time.Time{}
}

// ConsumeDeviceListUpdate returns true once OpenRGB's asynchronous NET_PACKET_ID_DEVICE_LIST_UPDATED
// notifications have settled for at least 450ms (e.g. after an external rescan in the OpenRGB GUI).
func (c *OpenRGBClient) ConsumeDeviceListUpdate() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.listUpdatedAt.IsZero() || time.Since(c.listUpdatedAt) < 450*time.Millisecond {
		return false
	}
	c.listUpdatedAt = time.Time{}
	return true
}

func (c *OpenRGBClient) watchConn(conn net.Conn) {
	hdr := make([]byte, 16)
	for {
		_ = conn.SetReadDeadline(time.Time{})
		if _, err := io.ReadFull(conn, hdr); err != nil {
			c.mu.Lock()
			if c.conn == conn {
				_ = conn.Close()
				c.conn = nil
				c.info.Connected = false
			}
			c.mu.Unlock()
			return
		}
		if string(hdr[0:4]) != "ORGB" {
			c.mu.Lock()
			if c.conn == conn {
				_ = conn.Close()
				c.conn = nil
				c.info.Connected = false
			}
			c.mu.Unlock()
			return
		}
		pktID := binary.LittleEndian.Uint32(hdr[8:12])
		dlen := binary.LittleEndian.Uint32(hdr[12:16])
		if dlen > 16*1024*1024 {
			c.mu.Lock()
			if c.conn == conn {
				_ = conn.Close()
				c.conn = nil
				c.info.Connected = false
			}
			c.mu.Unlock()
			return
		}
		if dlen > 0 {
			_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			if _, err := io.CopyN(io.Discard, conn, int64(dlen)); err != nil {
				c.mu.Lock()
				if c.conn == conn {
					_ = conn.Close()
					c.conn = nil
					c.info.Connected = false
				}
				c.mu.Unlock()
				return
			}
		}
		if pktID == orgbPktDeviceListUpdated {
			c.mu.Lock()
			if c.conn == conn {
				c.listUpdatedAt = time.Now()
			}
			c.mu.Unlock()
		}
	}
}

func sendPkt(conn net.Conn, devIdx uint32, pktID uint32, payload []byte) error {
	hdr := make([]byte, 16+len(payload))
	copy(hdr[0:4], "ORGB")
	binary.LittleEndian.PutUint32(hdr[4:8], devIdx)
	binary.LittleEndian.PutUint32(hdr[8:12], pktID)
	binary.LittleEndian.PutUint32(hdr[12:16], uint32(len(payload)))
	copy(hdr[16:], payload)
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, err := conn.Write(hdr)
	return err
}

func recvPktTimeout(conn net.Conn, timeout time.Duration) (uint32, uint32, []byte, error) {
	hdr := make([]byte, 16)
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	if _, err := io.ReadFull(conn, hdr); err != nil {
		return 0, 0, nil, err
	}
	if string(hdr[0:4]) != "ORGB" {
		return 0, 0, nil, errors.New("invalid ORGB magic")
	}
	devIdx := binary.LittleEndian.Uint32(hdr[4:8])
	pktID := binary.LittleEndian.Uint32(hdr[8:12])
	dlen := binary.LittleEndian.Uint32(hdr[12:16])
	if dlen > 16*1024*1024 {
		return 0, 0, nil, errors.New("oversized ORGB packet")
	}
	data := make([]byte, dlen)
	if dlen > 0 {
		if _, err := io.ReadFull(conn, data); err != nil {
			return 0, 0, nil, err
		}
	}
	return devIdx, pktID, data, nil
}

func recvExpectedPkt(conn net.Conn, expectedID uint32, timeout time.Duration) (uint32, []byte, error) {
	deadline := time.Now().Add(timeout)
	for {
		rem := time.Until(deadline)
		if rem <= 0 {
			return 0, nil, io.ErrUnexpectedEOF
		}
		devIdx, pktID, data, err := recvPktTimeout(conn, rem)
		if err != nil {
			return 0, nil, err
		}
		if pktID == orgbPktDeviceListUpdated && expectedID != orgbPktDeviceListUpdated {
			continue
		}
		return devIdx, data, nil
	}
}

func waitForOpenRGBReady(addr string, maxWait time.Duration) error {
	deadline := time.Now().Add(maxWait)
	var conn net.Conn
	var err error
	for time.Now().Before(deadline) {
		conn, err = net.DialTimeout("tcp", addr, 1*time.Second)
		if err == nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if conn == nil {
		if err != nil {
			return err
		}
		return errors.New("timeout waiting for OpenRGB server")
	}
	defer conn.Close()
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}

	if err := sendPkt(conn, 0, orgbPktSetClientName, append([]byte("KeyWave-Studio-Wait"), 0)); err != nil {
		return err
	}
	vbuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(vbuf, 4)
	if err := sendPkt(conn, 0, orgbPktRequestProtocolVersion, vbuf); err != nil {
		return err
	}
	if _, _, err := recvExpectedPkt(conn, orgbPktRequestProtocolVersion, 3*time.Second); err != nil {
		return err
	}

	for time.Now().Before(deadline) {
		if err := sendPkt(conn, 0, orgbPktRequestControllerCount, nil); err != nil {
			return nil
		}
		_, crsp, cerr := recvExpectedPkt(conn, orgbPktRequestControllerCount, 1200*time.Millisecond)
		if cerr != nil || len(crsp) < 4 {
			return nil
		}
		count := binary.LittleEndian.Uint32(crsp)

		wait := 750 * time.Millisecond
		if rem := time.Until(deadline); rem < wait {
			wait = rem
		}
		if wait <= 0 {
			break
		}
		_, pktID, _, rerr := recvPktTimeout(conn, wait)
		if rerr == nil && pktID == orgbPktDeviceListUpdated {
			continue
		}
		if count > 0 {
			break
		}
	}
	return nil
}

// RequestRescan refreshes OpenRGB's hardware device list (restarting openrgb.service cleanly on Linux systemd
// to drop stale deleted hidraw handles immediately without leaking I2C FDs, or sending SDK v5 packet 140
// NET_PACKET_ID_REQUEST_RESCAN_DEVICES) and waits for controller registration to finish.
func (c *OpenRGBClient) RequestRescan(addr string) error {
	c.Close()

	if addr == DefaultORGBAddr && rescanPlatformOpenRGB() {
		return waitForOpenRGBReady(addr, 10*time.Second)
	}

	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}

	if err := sendPkt(conn, 0, orgbPktSetClientName, append([]byte("KeyWave-Studio-Rescan"), 0)); err != nil {
		return err
	}
	vbuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(vbuf, 5)
	if err := sendPkt(conn, 0, orgbPktRequestProtocolVersion, vbuf); err != nil {
		return err
	}
	_, vrsp, err := recvExpectedPkt(conn, orgbPktRequestProtocolVersion, 3*time.Second)
	if err != nil || len(vrsp) < 4 {
		return fmt.Errorf("rescan handshake failed: %w", err)
	}
	serverProto := binary.LittleEndian.Uint32(vrsp)
	if serverProto < 5 {
		return errors.New("OpenRGB server protocol < 5 does not support SDK rescan")
	}

	if err := sendPkt(conn, 0, orgbPktRequestRescanDevices, nil); err != nil {
		return err
	}

	start := time.Now()
	maxDeadline := start.Add(14 * time.Second)
	sawUpdate := false

	for time.Now().Before(maxDeadline) {
		wait := 750 * time.Millisecond
		if !sawUpdate {
			// Tearing down an unplugged HID++ controller inside OpenRGB can take ~7s before scan starts
			wait = 9 * time.Second
		}
		if rem := time.Until(maxDeadline); rem < wait {
			wait = rem
		}
		if wait <= 0 {
			break
		}

		_, pktID, _, rerr := recvPktTimeout(conn, wait)
		if rerr == nil {
			if pktID == orgbPktDeviceListUpdated {
				sawUpdate = true
			}
			continue
		}

		// Quiet window reached: verify OpenRGB isn't still mid-scan with 0 controllers
		if err := sendPkt(conn, 0, orgbPktRequestControllerCount, nil); err != nil {
			break
		}
		_, crsp, cerr := recvExpectedPkt(conn, orgbPktRequestControllerCount, 1200*time.Millisecond)
		if cerr != nil || len(crsp) < 4 {
			break
		}
		count := binary.LittleEndian.Uint32(crsp)
		if count > 0 || !sawUpdate || time.Since(start) >= 11*time.Second {
			break
		}
	}

	return nil
}

func readORGBStr(buf []byte, off int) (string, int, error) {
	if off+2 > len(buf) {
		return "", off, io.ErrUnexpectedEOF
	}
	slen := int(binary.LittleEndian.Uint16(buf[off : off+2]))
	off += 2
	if off+slen > len(buf) {
		return "", off, io.ErrUnexpectedEOF
	}
	s := ""
	if slen > 1 {
		s = string(buf[off : off+slen-1])
	}
	return s, off + slen, nil
}

func shortKeyLabel(raw string) string {
	s := strings.TrimPrefix(raw, "Key: ")
	repl := map[string]string{
		"Escape":              "ESC",
		"Print Screen":        "PRT",
		"Scroll Lock":         "SCR",
		"Pause/Break":         "PAU",
		"Caps Lock Indicator": "CAP•",
		"Game Mode Indicator": "GAM•",
		"Backspace":           "BKSP",
		"Insert":              "INS",
		"Home":                "HOM",
		"Page Up":             "PGU",
		"Page Down":           "PGD",
		"Delete":              "DEL",
		"End":                 "END",
		"Num Lock":            "NUM",
		"Number Pad /":        "/",
		"Number Pad *":        "*",
		"Number Pad -":        "-",
		"Number Pad +":        "+",
		"Number Pad Enter":    "ENT",
		"Number Pad .":        ".",
		"Number Pad 0":        "0",
		"Number Pad 1":        "1",
		"Number Pad 2":        "2",
		"Number Pad 3":        "3",
		"Number Pad 4":        "4",
		"Number Pad 5":        "5",
		"Number Pad 6":        "6",
		"Number Pad 7":        "7",
		"Number Pad 8":        "8",
		"Number Pad 9":        "9",
		"Caps Lock":           "CAPS",
		"Left Shift":          "SHIFT",
		"Right Shift":         "SHIFT",
		"Left Control":        "CTRL",
		"Right Control":       "CTRL",
		"Left Windows":        "SUPER",
		"Right Windows":       "SUPER",
		"Left Alt":            "ALT",
		"Right Alt":           "ALTGR",
		"Right Fn":            "FN",
		"Fn":                  "FN",
		"Menu":                "MENU",
		"Space":               "SPACE",
		"Enter":               "ENTER",
		"ISO Enter":           "ENTER",
		"ANSI Enter":          "ENTER",
		"Tab":                 "TAB",
		"\\ (ISO)":            "\\",
		"\\ (ANSI)":           "\\",
		"Up Arrow":            "↑",
		"Down Arrow":          "↓",
		"Left Arrow":          "←",
		"Right Arrow":         "→",
	}
	if v, ok := repl[s]; ok {
		return v
	}
	if len(s) > 6 {
		return strings.ToUpper(s[:6])
	}
	return strings.ToUpper(s)
}

func classifyLayout(rows, cols, numLEDs int, hasMatrix, hasDirect bool) string {
	if !hasDirect {
		return fmt.Sprintf("Hardware Static (%d LED)", max(1, numLEDs))
	}
	if !hasMatrix {
		if numLEDs <= 1 {
			return "Single-Zone RGB"
		}
		if numLEDs <= 12 {
			return fmt.Sprintf("%d-Zone RGB", numLEDs)
		}
		return fmt.Sprintf("Linear Array (%d×%d)", rows, cols)
	}
	switch {
	case cols >= 20:
		return fmt.Sprintf("Full-Size (%d×%d)", rows, cols)
	case cols >= 18:
		return fmt.Sprintf("TKL / 1800 (%d×%d)", rows, cols)
	case cols >= 16 && rows >= 6:
		return fmt.Sprintf("75%% Compact (%d×%d)", rows, cols)
	case rows == 5 && cols >= 15:
		if cols >= 16 {
			return fmt.Sprintf("65%% Compact (%d×%d)", rows, cols)
		}
		return fmt.Sprintf("60%% Compact (%d×%d)", rows, cols)
	case rows <= 4:
		return fmt.Sprintf("40%% / Ortho (%d×%d)", rows, cols)
	default:
		return fmt.Sprintf("Matrix (%d×%d)", rows, cols)
	}
}

// buildUniversalCells derives multi-unit physical keycap spans automatically from any OpenRGB matrix_map,
// or synthesizes a clean virtual grid when a keyboard lacks a 2D matrix_map (multi-zone / single-zone boards).
func buildUniversalCells(matH, matW, numLEDs int, grid []int, ledNames []string) (int, int, []int, []KeyCell) {
	if len(grid) == 0 || matH <= 0 || matW <= 0 {
		// Synthesize virtual grid for zone-based or single-zone keyboards
		n := max(1, numLEDs)
		if n <= 10 {
			matH = 1
			matW = n
		} else {
			matW = min(21, max(8, int(math.Ceil(math.Sqrt(float64(n)*3.2)))))
			matH = int(math.Ceil(float64(n) / float64(matW)))
		}
		grid = make([]int, matH*matW)
		for i := range grid {
			if i < n {
				grid[i] = i
			} else {
				grid[i] = -1
			}
		}
	}

	var cells []KeyCell
	claimed := make([]bool, matH*matW)

	for r := 0; r < matH; r++ {
		for col := 0; col < matW; col++ {
			led := grid[r*matW+col]
			if led < 0 || led >= max(1, numLEDs) {
				continue
			}
			lbl := ""
			if led < len(ledNames) {
				lbl = shortKeyLabel(ledNames[led])
			} else if numLEDs <= 10 {
				lbl = fmt.Sprintf("Z%d", led+1)
			}

			cStart := col
			cSpan := 1
			rStart := r
			rSpan := 1

			// Auto-detect wide horizontal keys (Spacebar, Shifts, Backspace, Numpad 0) from adjacent empty (-1) slots
			if lbl == "SPACE" {
				left := col
				for left > 0 && grid[r*matW+left-1] == -1 && !claimed[r*matW+left-1] {
					left--
				}
				right := col
				for right+1 < matW && grid[r*matW+right+1] == -1 && !claimed[r*matW+right+1] {
					right++
				}
				// Clamp spacebar to reasonable physical width (max 7u)
				if col-left > 3 {
					left = col - 3
				}
				if right-col > 3 {
					right = col + 3
				}
				cStart = left
				cSpan = max(1, right-left+1)
			} else if lbl == "SHIFT" || lbl == "BKSP" || lbl == "CAPS" || lbl == "TAB" || (r == matH-1 && lbl == "0" && col >= matW-5) {
				if col+1 < matW && grid[r*matW+col+1] == -1 && !claimed[r*matW+col+1] {
					cSpan = 2
				} else if lbl == "SHIFT" && col > 0 && grid[r*matW+col-1] == -1 && !claimed[r*matW+col-1] {
					cStart = col - 1
					cSpan = 2
				}
			} else if (lbl == "+" || lbl == "ENT") && col == matW-1 && r+1 < matH && grid[(r+1)*matW+col] == -1 && !claimed[(r+1)*matW+col] {
				// Tall 2u Numpad '+' and 'Enter' keys
				rSpan = 2
			} else if lbl == "ENTER" && r > 0 && grid[(r-1)*matW+col] == -1 && !claimed[(r-1)*matW+col] {
				// Tall 2u ISO Enter key
				rStart = r - 1
				rSpan = 2
			}

			for rr := rStart; rr < rStart+rSpan; rr++ {
				for cc := cStart; cc < cStart+cSpan; cc++ {
					claimed[rr*matW+cc] = true
				}
			}

			spanCols := make([]int, 0, cSpan)
			for sc := cStart; sc < cStart+cSpan; sc++ {
				spanCols = append(spanCols, sc)
			}

			cells = append(cells, KeyCell{
				Row:     rStart,
				Col:     cStart,
				RowSpan: rSpan,
				ColSpan: cSpan,
				LED:     led,
				Label:   lbl,
				Span:    spanCols,
			})
		}
	}

	return matH, matW, grid, cells
}

type parsedDevice struct {
	idx        int
	devType    int
	name       string
	numLEDs    int
	matH       int
	matW       int
	hasMatrix  bool
	hasDirect  bool
	staticMode *modeMeta
	grid       []int
	ledNames   []string
}

func (c *OpenRGBClient) Connect(addr string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}

	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		c.info.Connected = false
		return err
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}

	if err := sendPkt(conn, 0, orgbPktSetClientName, append([]byte("KeyWave-Studio"), 0)); err != nil {
		_ = conn.Close()
		return err
	}
	vbuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(vbuf, 4)
	if err := sendPkt(conn, 0, orgbPktRequestProtocolVersion, vbuf); err != nil {
		_ = conn.Close()
		return err
	}
	_, vrsp, err := recvExpectedPkt(conn, orgbPktRequestProtocolVersion, 3*time.Second)
	if err != nil || len(vrsp) < 4 {
		_ = conn.Close()
		return fmt.Errorf("protocol handshake failed: %w", err)
	}
	proto := binary.LittleEndian.Uint32(vrsp)
	if proto > 4 {
		proto = 4
	}

	if err := sendPkt(conn, 0, orgbPktRequestControllerCount, nil); err != nil {
		_ = conn.Close()
		return err
	}
	_, crsp, err := recvExpectedPkt(conn, orgbPktRequestControllerCount, 3*time.Second)
	if err != nil || len(crsp) < 4 {
		_ = conn.Close()
		return fmt.Errorf("controller count failed: %w", err)
	}
	count := int(binary.LittleEndian.Uint32(crsp))

	var devices []parsedDevice
	for idx := 0; idx < count; idx++ {
		pbuf := make([]byte, 4)
		binary.LittleEndian.PutUint32(pbuf, proto)
		if err := sendPkt(conn, uint32(idx), orgbPktRequestControllerData, pbuf); err != nil {
			_ = conn.Close()
			return err
		}
		_, buf, err := recvExpectedPkt(conn, orgbPktRequestControllerData, 3*time.Second)
		if err != nil || len(buf) < 16 {
			continue
		}
		off := 4
		devType := int(int32(binary.LittleEndian.Uint32(buf[off : off+4])))
		off += 4
		name, off, err := readORGBStr(buf, off)
		if err != nil {
			continue
		}
		var location string
		for skip := 0; skip < 5; skip++ {
			var s string
			s, off, err = readORGBStr(buf, off)
			if err != nil {
				break
			}
			if skip == 4 {
				location = s
			}
		}
		if strings.HasPrefix(location, "HID: /dev/hidraw") {
			hidPath := strings.TrimSpace(strings.TrimPrefix(location, "HID:"))
			if _, statErr := os.Stat(hidPath); errors.Is(statErr, os.ErrNotExist) {
				continue
			}
		}
		if off+6 > len(buf) {
			continue
		}
		numModes := int(binary.LittleEndian.Uint16(buf[off : off+2]))
		off += 6
		hasDirect := false
		var staticMeta *modeMeta
		for m := 0; m < numModes; m++ {
			mname, nextOff, err := readORGBStr(buf, off)
			if err != nil || nextOff+50 > len(buf) {
				off = len(buf)
				break
			}
			off = nextOff
			meta := &modeMeta{
				Index:      m,
				Value:      int32(binary.LittleEndian.Uint32(buf[off : off+4])),
				Flags:      binary.LittleEndian.Uint32(buf[off+4 : off+8]),
				SpeedMin:   binary.LittleEndian.Uint32(buf[off+8 : off+12]),
				SpeedMax:   binary.LittleEndian.Uint32(buf[off+12 : off+16]),
				BrightMin:  binary.LittleEndian.Uint32(buf[off+16 : off+20]),
				BrightMax:  binary.LittleEndian.Uint32(buf[off+20 : off+24]),
				ColorsMin:  binary.LittleEndian.Uint32(buf[off+24 : off+28]),
				ColorsMax:  binary.LittleEndian.Uint32(buf[off+28 : off+32]),
				Speed:      binary.LittleEndian.Uint32(buf[off+32 : off+36]),
				Brightness: binary.LittleEndian.Uint32(buf[off+36 : off+40]),
				Direction:  binary.LittleEndian.Uint32(buf[off+40 : off+44]),
				ColorMode:  binary.LittleEndian.Uint32(buf[off+44 : off+48]),
			}
			off += 48
			numMCols := int(binary.LittleEndian.Uint16(buf[off : off+2]))
			meta.NumColors = numMCols
			off += 2 + 4*numMCols

			if strings.EqualFold(mname, "Direct") || strings.EqualFold(mname, "Custom") {
				hasDirect = true
			} else if staticMeta == nil && (strings.EqualFold(mname, "Static") || strings.EqualFold(mname, "Fixed")) {
				staticMeta = meta
			}
		}
		if off+2 > len(buf) {
			continue
		}
		numZones := int(binary.LittleEndian.Uint16(buf[off : off+2]))
		off += 2

		var matH, matW int
		var grid []int
		for z := 0; z < numZones; z++ {
			_, nextOff, err := readORGBStr(buf, off)
			if err != nil || nextOff+18 > len(buf) {
				off = len(buf)
				break
			}
			off = nextOff + 16
			matLen := int(binary.LittleEndian.Uint16(buf[off : off+2]))
			off += 2
			if matLen >= 8 && len(grid) == 0 && off+matLen <= len(buf) {
				matH = int(binary.LittleEndian.Uint32(buf[off : off+4]))
				matW = int(binary.LittleEndian.Uint32(buf[off+4 : off+8]))
				if matH > 0 && matW > 0 && 8+matH*matW*4 <= matLen {
					grid = make([]int, matH*matW)
					for k := 0; k < matH*matW; k++ {
						v := binary.LittleEndian.Uint32(buf[off+8+k*4 : off+12+k*4])
						if v == 0xFFFFFFFF {
							grid[k] = -1
						} else {
							grid[k] = int(v)
						}
					}
				}
			}
			off += matLen
			if proto >= 4 && off+2 <= len(buf) {
				numSegs := int(binary.LittleEndian.Uint16(buf[off : off+2]))
				off += 2
				for sg := 0; sg < numSegs; sg++ {
					_, nextSeg, err := readORGBStr(buf, off)
					if err != nil {
						off = len(buf)
						break
					}
					off = nextSeg + 12
				}
			}
		}
		if off+2 > len(buf) {
			continue
		}
		numLEDs := int(binary.LittleEndian.Uint16(buf[off : off+2]))
		off += 2
		ledNames := make([]string, 0, numLEDs)
		for l := 0; l < numLEDs; l++ {
			lname, nextOff, err := readORGBStr(buf, off)
			if err != nil {
				break
			}
			ledNames = append(ledNames, lname)
			off = nextOff + 4
		}

		if numLEDs > 0 || staticMeta != nil {
			devices = append(devices, parsedDevice{
				idx:        idx,
				devType:    devType,
				name:       name,
				numLEDs:    max(1, numLEDs),
				matH:       matH,
				matW:       matW,
				hasMatrix:  len(grid) > 0,
				hasDirect:  hasDirect,
				staticMode: staticMeta,
				grid:       grid,
				ledNames:   ledNames,
			})
		}
	}

	var kbList []DeviceSummary
	var chosen *parsedDevice
	var hotplugNewKB *parsedDevice
	chosenIsHardwareKB := false
	currentKBs := make(map[string]bool)
	if c.knownKBs == nil {
		c.knownKBs = make(map[string]bool)
	}

	hasAnyKB := false
	for i := range devices {
		d := &devices[i]
		if d.devType == 5 || strings.Contains(strings.ToLower(d.name), "keyboard") {
			hasAnyKB = true
			break
		}
	}

	for i := range devices {
		d := &devices[i]
		isKB := d.devType == 5 || strings.Contains(strings.ToLower(d.name), "keyboard")
		if isKB {
			key := strings.ToLower(d.name)
			currentKBs[key] = true
			if c.hasSeenScan && !c.knownKBs[key] {
				if hotplugNewKB == nil || (!hotplugNewKB.hasDirect && d.hasDirect) {
					hotplugNewKB = d
				}
			}
		}
		if isKB || (!hasAnyKB && d.hasMatrix) {
			rows, cols, _, _ := buildUniversalCells(d.matH, d.matW, d.numLEDs, d.grid, d.ledNames)
			tag := classifyLayout(rows, cols, d.numLEDs, d.hasMatrix, d.hasDirect)
			kbList = append(kbList, DeviceSummary{
				DevIdx:    d.idx,
				Name:      d.name,
				Type:      d.devType,
				NumLEDs:   d.numLEDs,
				Rows:      rows,
				Cols:      cols,
				HasDirect: d.hasDirect,
				LayoutTag: tag,
			})
			if c.preferredKB != "" && strings.EqualFold(d.name, c.preferredKB) {
				chosen = d
				chosenIsHardwareKB = isKB
			} else if chosen == nil || (!chosenIsHardwareKB && isKB) || (!chosen.hasDirect && d.hasDirect && (isKB || !chosenIsHardwareKB)) {
				if c.preferredKB == "" || !strings.EqualFold(chosen.name, c.preferredKB) {
					chosen = d
					chosenIsHardwareKB = isKB
				}
			}
		}
	}

	// If no preferred keyboard is pinned and a brand-new keyboard was just hotplugged, auto-focus it
	if c.preferredKB == "" && hotplugNewKB != nil && (hotplugNewKB.hasDirect || chosen == nil || !chosen.hasDirect) {
		chosen = hotplugNewKB
		chosenIsHardwareKB = true
	}
	c.knownKBs = currentKBs
	c.hasSeenScan = true

	// Fallback if user has no keyboard controller at all (e.g., LED strip or mousepad only)
	if chosen == nil && len(devices) > 0 {
		chosen = &devices[0]
		chosenIsHardwareKB = false
		rows, cols, _, _ := buildUniversalCells(chosen.matH, chosen.matW, chosen.numLEDs, chosen.grid, chosen.ledNames)
		kbList = append(kbList, DeviceSummary{
			DevIdx:    chosen.idx,
			Name:      chosen.name,
			Type:      chosen.devType,
			NumLEDs:   chosen.numLEDs,
			Rows:      rows,
			Cols:      cols,
			HasDirect: chosen.hasDirect,
			LayoutTag: classifyLayout(rows, cols, chosen.numLEDs, chosen.hasMatrix, chosen.hasDirect),
		})
	}

	if chosen == nil {
		_ = conn.Close()
		c.info.Connected = false
		c.info.HasKeyboard = false
		return errors.New("no RGB controllers detected on OpenRGB server")
	}

	rows, cols, grid, cells := buildUniversalCells(chosen.matH, chosen.matW, chosen.numLEDs, chosen.grid, chosen.ledNames)
	tag := classifyLayout(rows, cols, chosen.numLEDs, chosen.hasMatrix, chosen.hasDirect)

	var syncTargets []SyncTarget
	var syncNames []string
	for i := range devices {
		d := &devices[i]
		if d.idx == chosen.idx {
			continue
		}
		if d.hasDirect || d.staticMode != nil {
			syncTargets = append(syncTargets, SyncTarget{
				DevIdx:     d.idx,
				Name:       d.name,
				NumLEDs:    d.numLEDs,
				HasDirect:  d.hasDirect,
				StaticMode: d.staticMode,
			})
			syncNames = append(syncNames, d.name)
			if d.hasDirect {
				_ = sendPkt(conn, uint32(d.idx), orgbPktSetCustomMode, nil)
			}
		}
	}

	if chosen.hasDirect {
		if err := sendPkt(conn, uint32(chosen.idx), orgbPktSetCustomMode, nil); err != nil {
			_ = conn.Close()
			return err
		}
		// Give OpenRGB's asynchronous DeviceCallThread time to finish switching HID++ / USB firmware into Direct mode
		time.Sleep(45 * time.Millisecond)
	}

	c.syncTargets = syncTargets
	c.info = KeyboardInfo{
		DevIdx:      chosen.idx,
		Name:        chosen.name,
		NumLEDs:     chosen.numLEDs,
		Rows:        rows,
		Cols:        cols,
		LayoutTag:   tag,
		HasDirect:   chosen.hasDirect,
		HasKeyboard: chosenIsHardwareKB,
		StaticMode:  chosen.staticMode,
		Grid:        grid,
		LEDNames:    chosen.ledNames,
		Cells:       cells,
		Keyboards:   kbList,
		SyncDevices: syncNames,
		Connected:   true,
	}
	c.listUpdatedAt = time.Time{}
	c.conn = conn
	go c.watchConn(conn)
	return nil
}

func buildUpdateModePayload(m *modeMeta, col RGB) []byte {
	nameBytes := []byte("Static\x00")
	numCols := max(1, m.NumColors)
	if m.ColorMode != 2 {
		numCols = 0
	}
	totalLen := 4 + 4 + 2 + len(nameBytes) + 48 + 2 + 4*numCols
	buf := make([]byte, totalLen)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(totalLen))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(m.Index))
	binary.LittleEndian.PutUint16(buf[8:10], uint16(len(nameBytes)))
	copy(buf[10:10+len(nameBytes)], nameBytes)
	off := 10 + len(nameBytes)
	binary.LittleEndian.PutUint32(buf[off:off+4], uint32(m.Value))
	binary.LittleEndian.PutUint32(buf[off+4:off+8], m.Flags)
	binary.LittleEndian.PutUint32(buf[off+8:off+12], m.SpeedMin)
	binary.LittleEndian.PutUint32(buf[off+12:off+16], m.SpeedMax)
	binary.LittleEndian.PutUint32(buf[off+16:off+20], m.BrightMin)
	binary.LittleEndian.PutUint32(buf[off+20:off+24], m.BrightMax)
	binary.LittleEndian.PutUint32(buf[off+24:off+28], m.ColorsMin)
	binary.LittleEndian.PutUint32(buf[off+28:off+32], m.ColorsMax)
	binary.LittleEndian.PutUint32(buf[off+32:off+36], m.Speed)
	binary.LittleEndian.PutUint32(buf[off+36:off+40], m.Brightness)
	binary.LittleEndian.PutUint32(buf[off+40:off+44], m.Direction)
	binary.LittleEndian.PutUint32(buf[off+44:off+48], m.ColorMode)
	off += 48
	binary.LittleEndian.PutUint16(buf[off:off+2], uint16(numCols))
	off += 2
	for i := 0; i < numCols; i++ {
		buf[off+i*4] = col.R
		buf[off+i*4+1] = col.G
		buf[off+i*4+2] = col.B
		buf[off+i*4+3] = 0
	}
	return buf
}

func (c *OpenRGBClient) UpdateKeyboardLEDs(leds []RGB, syncColor *RGB) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil || !c.info.Connected || c.info.DevIdx < 0 {
		return errors.New("not connected")
	}

	if c.info.HasDirect {
		n := len(leds)
		buf := make([]byte, 6+4*n)
		binary.LittleEndian.PutUint32(buf[0:4], uint32(6+4*n))
		binary.LittleEndian.PutUint16(buf[4:6], uint16(n))
		for i, col := range leds {
			off := 6 + i*4
			buf[off] = col.R
			buf[off+1] = col.G
			buf[off+2] = col.B
			buf[off+3] = 0
		}
		if err := sendPkt(c.conn, uint32(c.info.DevIdx), 1050, buf); err != nil {
			_ = c.conn.Close()
			c.conn = nil
			c.info.Connected = false
			return err
		}
	} else if c.info.StaticMode != nil && len(leds) > 0 {
		// Hardware Static fallback for budget single-zone keyboards without Direct mode
		payload := buildUpdateModePayload(c.info.StaticMode, leds[0])
		if err := sendPkt(c.conn, uint32(c.info.DevIdx), 1101, payload); err != nil {
			_ = c.conn.Close()
			c.conn = nil
			c.info.Connected = false
			return err
		}
	}

	if syncColor != nil {
		for _, tgt := range c.syncTargets {
			if tgt.HasDirect && tgt.NumLEDs > 0 {
				an := tgt.NumLEDs
				abuf := make([]byte, 6+4*an)
				binary.LittleEndian.PutUint32(abuf[0:4], uint32(6+4*an))
				binary.LittleEndian.PutUint16(abuf[4:6], uint16(an))
				for i := 0; i < an; i++ {
					off := 6 + i*4
					abuf[off] = syncColor.R
					abuf[off+1] = syncColor.G
					abuf[off+2] = syncColor.B
				}
				_ = sendPkt(c.conn, uint32(tgt.DevIdx), 1050, abuf)
			} else if tgt.StaticMode != nil {
				_ = sendPkt(c.conn, uint32(tgt.DevIdx), 1101, buildUpdateModePayload(tgt.StaticMode, *syncColor))
			}
		}
	}
	return nil
}
