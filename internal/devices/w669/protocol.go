package w669

import (
	"fmt"
	"strings"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

const (
	VendorID  uint16 = 0x2E3C
	UsagePage uint16 = 0xFF1B
	Usage     uint16 = 0x0091

	ReportID  byte = 0x01
	ReportLen      = 64

	MatrixRows  = 6
	MatrixCols  = 22
	MatrixSlots = MatrixRows * MatrixCols // 132

	CustomLightBytes = MatrixSlots * 3 // 396
	CustomLightChunk = 54              // 18 LEDs * 3 bytes per HID report
	CustomLightPages = 8               // 7 * 54 + 18 = 396

	CmdHeartbeat   byte = 0x01
	CmdLight       byte = 0x07
	CmdSideLight   byte = 0x08
	CmdCustomLight byte = 0x09
	CmdLightList   byte = 0x0A
	CmdDeviceInfo  byte = 0x0D
	CmdMusicRhythm byte = 0x17

	LightModeCustom byte = 10
	LightMaxLevel   byte = 4
)

// IsSupportedPID reports whether a USB Product ID (e.g. "C365" or "0000C365") belongs to an Artery W669 keyboard.
func IsSupportedPID(pidHex string) bool {
	s := strings.ToUpper(strings.TrimLeft(strings.TrimSpace(pidHex), "0"))
	switch s {
	case "C365", "C368":
		return true
	default:
		return false
	}
}

// Identity holds parsed metadata from the W669 0x0D device identity query.
type Identity struct {
	Raw         string
	Platform    string
	Product     string
	Firmware    string
	BuildDate   string
	USBProduct  string
	DisplayName string
}

// ParseIdentity parses a W669 0x0D page-0 string such as "W669,34,KB,FR,7388USHEXYXREHJARGB,V3.13.04".
func ParseIdentity(raw, buildDate, usbProduct string) Identity {
	id := Identity{
		Raw:        strings.TrimSpace(raw),
		BuildDate:  strings.TrimSpace(buildDate),
		USBProduct: strings.TrimSpace(usbProduct),
	}
	parts := strings.Split(id.Raw, ",")
	if len(parts) >= 1 {
		id.Platform = strings.TrimSpace(parts[0])
	}
	if len(parts) >= 5 {
		id.Product = strings.TrimSpace(parts[4])
	}
	if len(parts) >= 6 {
		id.Firmware = strings.TrimSpace(parts[5])
	}
	id.DisplayName = formatDisplayName(id)
	return id
}

func formatDisplayName(id Identity) string {
	up := strings.ToUpper(id.Product)
	switch {
	case strings.Contains(up, "SI2825"):
		return "AULA WIN 60 HE (W669)"
	case strings.Contains(up, "SI2828"):
		return "AULA WIN 68 HE (W669)"
	case strings.Contains(up, "SI2851"):
		return "AULA KP-TE153 (W669)"
	case strings.Contains(up, "AP61"):
		return "Wraith W60 HE (W669)"
	case strings.Contains(up, "YC75"):
		return "W669 75% Hall-Effect Keyboard"
	case id.Product != "":
		kind := DetectLayout(id.Product)
		return fmt.Sprintf("W669 Hall-Effect %s (%s)", kind.ShortName(), trimProductTag(id.Product))
	case id.USBProduct != "" && !strings.EqualFold(id.USBProduct, "Gaming Keyboard"):
		return id.USBProduct + " (W669)"
	default:
		return "W669 Hall-Effect Keyboard (2e3c:c365)"
	}
}

func trimProductTag(prod string) string {
	if len(prod) <= 10 {
		return prod
	}
	return prod[:10]
}

// BuildDeviceInfoQuery builds the 0x0D device identity request report.
func BuildDeviceInfoQuery() [ReportLen]byte {
	var pkt [ReportLen]byte
	pkt[0] = ReportID
	pkt[1] = CmdDeviceInfo
	return pkt
}

// BuildMusicRhythm builds the 0x17 lighting helper report (off before mode switch).
func BuildMusicRhythm(on bool) [ReportLen]byte {
	var pkt [ReportLen]byte
	pkt[0] = ReportID
	pkt[1] = CmdMusicRhythm
	pkt[5] = 0x02
	if on {
		pkt[6] = 1
		pkt[7] = 1
	}
	return pkt
}

// BuildSetCustomMode builds the 0x07 lighting command switching the keyboard into Custom per-key mode (mode 10).
// Both byte 6 and byte 7 are set to brightness/max level (4) so firmware variants with swapped speed/brightness
// fields both render at full LED range while KeyWave Studio scales brightness smoothly in software.
func BuildSetCustomMode(brightness byte) [ReportLen]byte {
	if brightness > LightMaxLevel {
		brightness = LightMaxLevel
	}
	var pkt [ReportLen]byte
	pkt[0] = ReportID
	pkt[1] = CmdLight
	pkt[5] = 0x0E
	pkt[6] = LightModeCustom
	pkt[7] = brightness
	pkt[8] = brightness
	pkt[9] = 0xFF
	pkt[10] = 0xFF
	pkt[11] = 0xFF
	// bg = 0,0,0; direction = 0; full_color = 0; power_off = 0 (on)
	return pkt
}

// BuildCustomLightPackets encodes all 132 matrix RGB slots into the 8 paged 0x09 HID output reports.
func BuildCustomLightPackets(slots [MatrixSlots]colorutil.RGB, bank byte) [CustomLightPages][ReportLen]byte {
	var flat [CustomLightBytes]byte
	for i, c := range slots {
		off := i * 3
		flat[off] = c.R
		flat[off+1] = c.G
		flat[off+2] = c.B
	}

	var pkts [CustomLightPages][ReportLen]byte
	for page := 0; page < CustomLightPages; page++ {
		off := page * CustomLightChunk
		n := CustomLightChunk
		if off+n > CustomLightBytes {
			n = CustomLightBytes - off
		}
		pkts[page][0] = ReportID
		pkts[page][1] = CmdCustomLight
		pkts[page][2] = bank & 0x01
		pkts[page][3] = byte((page >> 8) & 0xFF)
		pkts[page][4] = byte(page & 0xFF)
		pkts[page][5] = byte(n)
		copy(pkts[page][6:6+n], flat[off:off+n])
	}
	return pkts
}

// ParseDeviceInfoChunk extracts the page index and ASCII text from a 0x0D input report.
func ParseDeviceInfoChunk(raw []byte) (index byte, text string, ok bool) {
	body := stripReportID(raw)
	if len(body) < 6 || body[0] != CmdDeviceInfo {
		return 0, "", false
	}
	n := int(body[4])
	if n > len(body)-5 {
		n = len(body) - 5
	}
	slice := body[5 : 5+n]
	end := len(slice)
	for i, b := range slice {
		if b == 0 {
			end = i
			break
		}
	}
	return body[3], strings.TrimSpace(string(slice[:end])), true
}

func stripReportID(raw []byte) []byte {
	if len(raw) >= ReportLen && raw[0] == ReportID {
		return raw[1:ReportLen]
	}
	if len(raw) == ReportLen-1 {
		return raw
	}
	if len(raw) > 1 && raw[0] == ReportID {
		return raw[1:]
	}
	return nil
}
