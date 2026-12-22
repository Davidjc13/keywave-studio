package openrgb

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
	"github.com/Davidjc13/keywave-studio/internal/config"
	"github.com/Davidjc13/keywave-studio/internal/devices/mouse"
	"github.com/Davidjc13/keywave-studio/internal/platform"
)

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
	StaticMode *ModeMeta
}

type KeyboardInfo struct {
	DevIdx      int             `json:"dev_idx"`
	Name        string          `json:"name"`
	NumLEDs     int             `json:"num_leds"`
	Rows        int             `json:"rows"`
	Cols        int             `json:"cols"`
	LayoutTag   string          `json:"layout_tag"`
	HasDirect   bool            `json:"has_direct"`
	HasKeyboard bool            `json:"has_keyboard"`
	StaticMode  *ModeMeta       `json:"-"`
	Grid        []int           `json:"grid"`
	LEDNames    []string        `json:"led_names"`
	Cells       []KeyCell       `json:"cells"`
	Keyboards   []DeviceSummary `json:"keyboards"`
	SyncDevices []string        `json:"sync_devices"`
	Connected   bool            `json:"connected"`
}

type Client struct {
	mu              sync.Mutex
	conn            net.Conn
	info            KeyboardInfo
	syncTargets     []SyncTarget
	mouseTargets    []SyncTarget
	mouseInfo       mouse.Info
	mouseStaticGate mouse.RateGate
	preferredKB     string
	preferredMouse  string
	knownKBs        map[string]bool
	hasSeenScan     bool
	listUpdatedAt   time.Time
}

func NewClient() *Client {
	return &Client{
		info:     KeyboardInfo{DevIdx: -1},
		knownKBs: make(map[string]bool),
	}
}

// SetInfoForTest injects a mock KeyboardInfo in unit tests without opening a live TCP socket.
func (c *Client) SetInfoForTest(kb KeyboardInfo) {
	c.mu.Lock()
	c.info = kb
	c.mu.Unlock()
}

func (c *Client) SetPreferredKeyboard(name string) {
	c.mu.Lock()
	changed := c.preferredKB != name
	c.preferredKB = name
	if changed && c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
		c.info.Connected = false
		c.mouseInfo.Connected = false
	}
	c.mu.Unlock()
}

func (c *Client) SetPreferredMouse(name string) {
	c.mu.Lock()
	changed := c.preferredMouse != name
	c.preferredMouse = name
	if changed && c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
		c.info.Connected = false
		c.mouseInfo.Connected = false
	}
	c.mu.Unlock()
}

func (c *Client) Info() KeyboardInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.info
}

func (c *Client) MouseInfo() mouse.Info {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mouseInfo
}

func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	c.info.Connected = false
	c.mouseInfo.Connected = false
	c.mouseStaticGate.Reset()
	c.listUpdatedAt = time.Time{}
}

// ConsumeDeviceListUpdate returns true once OpenRGB's asynchronous NET_PACKET_ID_DEVICE_LIST_UPDATED
// notifications have settled for at least 450ms (e.g. after an external rescan in the OpenRGB GUI).
func (c *Client) ConsumeDeviceListUpdate() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.listUpdatedAt.IsZero() || time.Since(c.listUpdatedAt) < 450*time.Millisecond {
		return false
	}
	c.listUpdatedAt = time.Time{}
	return true
}

func (c *Client) watchConn(conn net.Conn) {
	hdr := make([]byte, 16)
	for {
		_ = conn.SetReadDeadline(time.Time{})
		if _, err := io.ReadFull(conn, hdr); err != nil {
			c.mu.Lock()
			if c.conn == conn {
				_ = conn.Close()
				c.conn = nil
				c.info.Connected = false
				c.mouseInfo.Connected = false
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
				c.mouseInfo.Connected = false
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
				c.mouseInfo.Connected = false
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
		if pktID == PktDeviceListUpdated {
			c.mu.Lock()
			if c.conn == conn {
				c.listUpdatedAt = time.Now()
			}
			c.mu.Unlock()
		}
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

	if err := SendPacket(conn, 0, PktSetClientName, append([]byte("KeyWave-Studio-Wait"), 0)); err != nil {
		return err
	}
	vbuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(vbuf, 4)
	if err := SendPacket(conn, 0, PktRequestProtocolVersion, vbuf); err != nil {
		return err
	}
	if _, _, err := recvExpectedPkt(conn, PktRequestProtocolVersion, 3*time.Second); err != nil {
		return err
	}

	for time.Now().Before(deadline) {
		if err := SendPacket(conn, 0, PktRequestControllerCount, nil); err != nil {
			return nil
		}
		_, crsp, cerr := recvExpectedPkt(conn, PktRequestControllerCount, 1200*time.Millisecond)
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
		_, pktID, _, rerr := RecvPacketTimeout(conn, wait)
		if rerr == nil && pktID == PktDeviceListUpdated {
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
func (c *Client) RequestRescan(addr string) error {
	c.Close()

	if addr == config.DefaultORGBAddr && platform.RescanOpenRGB() {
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

	if err := SendPacket(conn, 0, PktSetClientName, append([]byte("KeyWave-Studio-Rescan"), 0)); err != nil {
		return err
	}
	vbuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(vbuf, 5)
	if err := SendPacket(conn, 0, PktRequestProtocolVersion, vbuf); err != nil {
		return err
	}
	_, vrsp, err := recvExpectedPkt(conn, PktRequestProtocolVersion, 3*time.Second)
	if err != nil || len(vrsp) < 4 {
		return fmt.Errorf("rescan handshake failed: %w", err)
	}
	serverProto := binary.LittleEndian.Uint32(vrsp)
	if serverProto < 5 {
		return errors.New("OpenRGB server protocol < 5 does not support SDK rescan")
	}

	if err := SendPacket(conn, 0, PktRequestRescanDevices, nil); err != nil {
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

		_, pktID, _, rerr := RecvPacketTimeout(conn, wait)
		if rerr == nil {
			if pktID == PktDeviceListUpdated {
				sawUpdate = true
			}
			continue
		}

		// Quiet window reached: verify OpenRGB isn't still mid-scan with 0 controllers
		if err := SendPacket(conn, 0, PktRequestControllerCount, nil); err != nil {
			break
		}
		_, crsp, cerr := recvExpectedPkt(conn, PktRequestControllerCount, 1200*time.Millisecond)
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

type parsedDevice struct {
	idx        int
	devType    int
	name       string
	numLEDs    int
	matH       int
	matW       int
	hasMatrix  bool
	hasDirect  bool
	staticMode *ModeMeta
	grid       []int
	ledNames   []string
}

func (c *Client) Connect(addr string) error {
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

	if err := SendPacket(conn, 0, PktSetClientName, append([]byte("KeyWave-Studio"), 0)); err != nil {
		_ = conn.Close()
		return err
	}
	vbuf := make([]byte, 4)
	binary.LittleEndian.PutUint32(vbuf, 4)
	if err := SendPacket(conn, 0, PktRequestProtocolVersion, vbuf); err != nil {
		_ = conn.Close()
		return err
	}
	_, vrsp, err := recvExpectedPkt(conn, PktRequestProtocolVersion, 3*time.Second)
	if err != nil || len(vrsp) < 4 {
		_ = conn.Close()
		return fmt.Errorf("protocol handshake failed: %w", err)
	}
	proto := binary.LittleEndian.Uint32(vrsp)
	if proto > 4 {
		proto = 4
	}

	if err := SendPacket(conn, 0, PktRequestControllerCount, nil); err != nil {
		_ = conn.Close()
		return err
	}
	_, crsp, err := recvExpectedPkt(conn, PktRequestControllerCount, 3*time.Second)
	if err != nil || len(crsp) < 4 {
		_ = conn.Close()
		return fmt.Errorf("controller count failed: %w", err)
	}
	count := int(binary.LittleEndian.Uint32(crsp))

	var devices []parsedDevice
	for idx := 0; idx < count; idx++ {
		pbuf := make([]byte, 4)
		binary.LittleEndian.PutUint32(pbuf, proto)
		if err := SendPacket(conn, uint32(idx), PktRequestControllerData, pbuf); err != nil {
			_ = conn.Close()
			return err
		}
		_, buf, err := recvExpectedPkt(conn, PktRequestControllerData, 3*time.Second)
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
		var staticMeta *ModeMeta
		for m := 0; m < numModes; m++ {
			mname, nextOff, err := readORGBStr(buf, off)
			if err != nil || nextOff+50 > len(buf) {
				off = len(buf)
				break
			}
			off = nextOff
			meta := &ModeMeta{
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
	var allMice []SyncTarget
	var mouseNames []string
	for i := range devices {
		d := &devices[i]
		if d.idx == chosen.idx {
			continue
		}
		if d.hasDirect || d.staticMode != nil {
			tgt := SyncTarget{
				DevIdx:     d.idx,
				Name:       d.name,
				NumLEDs:    d.numLEDs,
				HasDirect:  d.hasDirect,
				StaticMode: d.staticMode,
			}
			if isOpenRGBMouse(d.devType, d.name) {
				allMice = append(allMice, tgt)
				mouseNames = append(mouseNames, d.name)
			} else {
				syncTargets = append(syncTargets, tgt)
				syncNames = append(syncNames, d.name)
			}
			if d.hasDirect {
				_ = SendPacket(conn, uint32(d.idx), PktSetCustomMode, nil)
			}
		}
	}

	var chosenMouse *SyncTarget
	for i := range allMice {
		m := &allMice[i]
		if c.preferredMouse != "" && strings.EqualFold(m.Name, c.preferredMouse) {
			chosenMouse = m
			break
		}
		if chosenMouse == nil || (!chosenMouse.HasDirect && m.HasDirect) {
			chosenMouse = m
		}
	}
	if chosenMouse != nil {
		c.mouseTargets = []SyncTarget{*chosenMouse}
		c.mouseInfo = mouse.Info{
			Connected:      true,
			Detected:       true,
			Name:           chosenMouse.Name,
			Backend:        "openrgb",
			NumLEDs:        max(1, chosenMouse.NumLEDs),
			HasDirect:      chosenMouse.HasDirect,
			SupportsHWGrad: false,
			Mice:           mouseNames,
		}
	} else {
		c.mouseTargets = nil
		c.mouseInfo = mouse.Info{}
	}
	c.mouseStaticGate.Reset()

	if chosen.hasDirect {
		if err := SendPacket(conn, uint32(chosen.idx), PktSetCustomMode, nil); err != nil {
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

func (c *Client) UpdateKeyboardLEDs(leds []colorutil.RGB, syncColor *colorutil.RGB) error {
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
		if err := SendPacket(c.conn, uint32(c.info.DevIdx), PktUpdateLEDs, buf); err != nil {
			_ = c.conn.Close()
			c.conn = nil
			c.info.Connected = false
			return err
		}
	} else if c.info.StaticMode != nil && len(leds) > 0 {
		// Hardware Static fallback for budget single-zone keyboards without Direct mode
		payload := buildUpdateModePayload(c.info.StaticMode, leds[0])
		if err := SendPacket(c.conn, uint32(c.info.DevIdx), PktUpdateMode, payload); err != nil {
			_ = c.conn.Close()
			c.conn = nil
			c.info.Connected = false
			return err
		}
	}

	if syncColor != nil {
		c.sendSyncTargetsLocked(*syncColor, false)
	}
	return nil
}

// SyncDeviceNamesForExternalKB returns all non-mouse OpenRGB devices available for Peripheral/Aura Sync
// when a direct-HID keyboard (such as Artery W669) is acting as the primary keyboard.
func (c *Client) SyncDeviceNamesForExternalKB() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.info.Connected {
		return nil
	}
	names := make([]string, 0, len(c.info.SyncDevices)+1)
	if !c.info.HasKeyboard && c.info.Name != "" && (c.info.HasDirect || c.info.StaticMode != nil) {
		names = append(names, c.info.Name)
	}
	names = append(names, c.info.SyncDevices...)
	return names
}

// UpdateSyncOnly updates secondary OpenRGB peripheral devices (plus any non-keyboard fallback controller
// such as an ASUS/MSI/Gigabyte motherboard) when an external direct-HID keyboard is active.
func (c *Client) UpdateSyncOnly(syncColor colorutil.RGB) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil || !c.info.Connected {
		return nil
	}
	c.sendSyncTargetsLocked(syncColor, !c.info.HasKeyboard)
	return nil
}

func (c *Client) sendSyncTargetsLocked(syncColor colorutil.RGB, includeNonKBPrimary bool) {
	sendOne := func(devIdx int, numLEDs int, hasDirect bool, staticMode *ModeMeta) {
		if hasDirect && numLEDs > 0 {
			abuf := make([]byte, 6+4*numLEDs)
			binary.LittleEndian.PutUint32(abuf[0:4], uint32(6+4*numLEDs))
			binary.LittleEndian.PutUint16(abuf[4:6], uint16(numLEDs))
			for i := 0; i < numLEDs; i++ {
				off := 6 + i*4
				abuf[off] = syncColor.R
				abuf[off+1] = syncColor.G
				abuf[off+2] = syncColor.B
			}
			_ = SendPacket(c.conn, uint32(devIdx), PktUpdateLEDs, abuf)
		} else if staticMode != nil {
			_ = SendPacket(c.conn, uint32(devIdx), PktUpdateMode, buildUpdateModePayload(staticMode, syncColor))
		}
	}
	if includeNonKBPrimary && c.info.DevIdx >= 0 {
		sendOne(c.info.DevIdx, c.info.NumLEDs, c.info.HasDirect, c.info.StaticMode)
	}
	for _, tgt := range c.syncTargets {
		sendOne(tgt.DevIdx, tgt.NumLEDs, tgt.HasDirect, tgt.StaticMode)
	}
}

func isOpenRGBMouse(devType int, name string) bool {
	if devType == 6 { // OpenRGB DEVICE_TYPE_MOUSE
		return true
	}
	if devType == 7 { // OpenRGB DEVICE_TYPE_MOUSEMAT -> stays in Peripheral/Aura Sync
		return false
	}
	low := strings.ToLower(name)
	return strings.Contains(low, "mouse") && !strings.Contains(low, "mat") && !strings.Contains(low, "pad")
}

// UpdateMouseLEDs streams multi-LED spatial gradients to OpenRGB Direct-mode mice at 30 FPS
// (or rate-limited Static updates to non-Direct OpenRGB mice), decoupled from AuraSync.
func (c *Client) UpdateMouseLEDs(zones []colorutil.RGB, fallbackCol colorutil.RGB, parked bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil || !c.info.Connected || len(c.mouseTargets) == 0 {
		return nil
	}

	for _, tgt := range c.mouseTargets {
		if tgt.HasDirect && tgt.NumLEDs > 0 {
			mapped := colorutil.ResampleZones(zones, tgt.NumLEDs, fallbackCol)
			an := len(mapped)
			abuf := make([]byte, 6+4*an)
			binary.LittleEndian.PutUint32(abuf[0:4], uint32(6+4*an))
			binary.LittleEndian.PutUint16(abuf[4:6], uint16(an))
			for i, col := range mapped {
				off := 6 + i*4
				abuf[off] = col.R
				abuf[off+1] = col.G
				abuf[off+2] = col.B
			}
			if err := SendPacket(c.conn, uint32(tgt.DevIdx), PktUpdateLEDs, abuf); err != nil {
				_ = c.conn.Close()
				c.conn = nil
				c.info.Connected = false
				c.mouseInfo.Connected = false
				return err
			}
		} else if tgt.StaticMode != nil {
			send, _, _ := c.mouseStaticGate.Evaluate(time.Now(), fallbackCol, false, parked)
			if send {
				_ = SendPacket(c.conn, uint32(tgt.DevIdx), PktUpdateMode, buildUpdateModePayload(tgt.StaticMode, fallbackCol))
			}
		}
	}
	return nil
}
