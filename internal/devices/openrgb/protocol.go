package openrgb

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

const (
	PktRequestControllerCount = 0
	PktRequestControllerData  = 1
	PktRequestProtocolVersion = 40
	PktSetClientName          = 50
	PktDeviceListUpdated      = 100
	PktRequestRescanDevices   = 140
	PktUpdateLEDs             = 1050
	PktSetCustomMode          = 1100
	PktUpdateMode             = 1101
)

type ModeMeta struct {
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

func SendPacket(conn net.Conn, devIdx uint32, pktID uint32, payload []byte) error {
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

func RecvPacketTimeout(conn net.Conn, timeout time.Duration) (uint32, uint32, []byte, error) {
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
		devIdx, pktID, data, err := RecvPacketTimeout(conn, rem)
		if err != nil {
			return 0, nil, err
		}
		if pktID == PktDeviceListUpdated && expectedID != PktDeviceListUpdated {
			continue
		}
		return devIdx, data, nil
	}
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

func buildUpdateModePayload(m *ModeMeta, col colorutil.RGB) []byte {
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
