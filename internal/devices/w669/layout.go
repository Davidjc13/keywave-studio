package w669

import (
	"fmt"
	"strings"

	"github.com/Davidjc13/keywave-studio/internal/devices/openrgb"
)

// LayoutKind identifies the physical form factor of an Artery W669 keyboard.
type LayoutKind int

const (
	LayoutTKL LayoutKind = iota
	Layout75
	Layout65
	Layout60
)

func (k LayoutKind) ShortName() string {
	switch k {
	case Layout60:
		return "60%"
	case Layout65:
		return "65%"
	case Layout75:
		return "75%"
	default:
		return "TKL"
	}
}

// DetectLayout infers the physical keyboard form factor from the W669 0x0D product code.
func DetectLayout(product string) LayoutKind {
	up := strings.ToUpper(strings.TrimSpace(product))
	switch {
	case strings.Contains(up, "SI2825"), strings.Contains(up, "AP61"), strings.Contains(up, "60HE"), strings.Contains(up, "61HE"):
		return Layout60
	case strings.Contains(up, "SI2828"), strings.Contains(up, "SI2851"), strings.Contains(up, "68HE"), strings.Contains(up, "65HE"):
		return Layout65
	case strings.Contains(up, "YC75"), strings.Contains(up, "75HE"), strings.Contains(up, "75W"), strings.Contains(up, "84HE"), strings.Contains(up, "82HE"):
		return Layout75
	case strings.Contains(up, "7388"), strings.Contains(up, "87HE"), strings.Contains(up, "88HE"), strings.Contains(up, "TKL"):
		return LayoutTKL
	default:
		return LayoutTKL
	}
}

type keySpec struct {
	Row     int
	Col     int
	ColSpan int
	Label   string
	LEDName string
	Slots   []int // W669 6x22 matrix slot indices (row*22 + col)
}

func k(row, col, colSpan int, label, ledName string, slots ...int) keySpec {
	return keySpec{
		Row:     row,
		Col:     col,
		ColSpan: colSpan,
		Label:   label,
		LEDName: ledName,
		Slots:   slots,
	}
}

// BuildKeyboardLayout creates the OpenRGB-compatible KeyboardInfo and W669 slot mapping tables.
func BuildKeyboardLayout(id Identity) (openrgb.KeyboardInfo, [][]int, [MatrixSlots]int) {
	kind := DetectLayout(id.Product)
	var rows, cols int
	var keys []keySpec
	var tag string

	switch kind {
	case Layout60:
		rows, cols = 5, 15
		keys = win60ANSIKeys()
		tag = fmt.Sprintf("60%% Compact (%d×%d)", rows, cols)
	case Layout65:
		rows, cols = 5, 17
		keys = win68ANSIKeys()
		tag = fmt.Sprintf("65%% Compact (%d×%d)", rows, cols)
	case Layout75:
		rows, cols = 6, 17
		keys = layout75ANSIKeys()
		tag = fmt.Sprintf("75%% Compact (%d×%d)", rows, cols)
	default:
		rows, cols = 6, 18
		keys = tklANSIKeys()
		tag = fmt.Sprintf("TKL / 80%% (%d×%d)", rows, cols)
	}

	numLEDs := len(keys)
	grid := make([]int, rows*cols)
	for i := range grid {
		grid[i] = -1
	}

	ledNames := make([]string, numLEDs)
	cells := make([]openrgb.KeyCell, 0, numLEDs)
	ledSlots := make([][]int, numLEDs)

	var slotOwner [MatrixSlots]int
	for i := range slotOwner {
		slotOwner[i] = -1
	}

	for ledIdx, ks := range keys {
		ledNames[ledIdx] = ks.LEDName
		cSpan := max(1, ks.ColSpan)
		spanCols := make([]int, 0, cSpan)
		for sc := ks.Col; sc < ks.Col+cSpan && sc < cols; sc++ {
			spanCols = append(spanCols, sc)
		}
		if ks.Row >= 0 && ks.Row < rows && ks.Col >= 0 && ks.Col < cols {
			grid[ks.Row*cols+ks.Col] = ledIdx
		}
		cells = append(cells, openrgb.KeyCell{
			Row:     ks.Row,
			Col:     ks.Col,
			RowSpan: 1,
			ColSpan: cSpan,
			LED:     ledIdx,
			Label:   ks.Label,
			Span:    spanCols,
		})
		validSlots := make([]int, 0, len(ks.Slots))
		for _, s := range ks.Slots {
			if s >= 0 && s < MatrixSlots {
				validSlots = append(validSlots, s)
				if slotOwner[s] < 0 {
					slotOwner[s] = ledIdx
				}
			}
		}
		ledSlots[ledIdx] = validSlots
	}

	// Build nearest-neighbor fallback for unmapped gap slots in the 6x22 hardware matrix
	// so minor PCB column shifts across W669 revisions never leave dark keys.
	var gapFallback [MatrixSlots]int
	for i := range gapFallback {
		gapFallback[i] = -1
	}
	for r := 0; r < MatrixRows; r++ {
		lastOwned := -1
		for c := 0; c < MatrixCols; c++ {
			s := r*MatrixCols + c
			if slotOwner[s] >= 0 {
				lastOwned = slotOwner[s]
			} else if lastOwned >= 0 {
				gapFallback[s] = lastOwned
			}
		}
		// Fill leading gaps on a row from the right if needed
		nextOwned := -1
		for c := MatrixCols - 1; c >= 0; c-- {
			s := r*MatrixCols + c
			if slotOwner[s] >= 0 {
				nextOwned = slotOwner[s]
			} else if gapFallback[s] < 0 && nextOwned >= 0 {
				gapFallback[s] = nextOwned
			}
		}
	}

	name := id.DisplayName
	if name == "" {
		name = "W669 Hall-Effect Keyboard"
	}

	info := openrgb.KeyboardInfo{
		DevIdx:      -2,
		Name:        name,
		NumLEDs:     numLEDs,
		Rows:        rows,
		Cols:        cols,
		LayoutTag:   tag,
		HasDirect:   true,
		HasKeyboard: true,
		Grid:        grid,
		LEDNames:    ledNames,
		Cells:       cells,
		Keyboards: []openrgb.DeviceSummary{
			{
				DevIdx:    -2,
				Name:      name,
				Type:      5, // OpenRGB DEVICE_TYPE_KEYBOARD
				NumLEDs:   numLEDs,
				Rows:      rows,
				Cols:      cols,
				HasDirect: true,
				LayoutTag: tag,
			},
		},
		Connected: true,
	}
	return info, ledSlots, gapFallback
}

// tklANSIKeys defines a standard 87-key ANSI TKL layout on the W669 6x22 matrix.
func tklANSIKeys() []keySpec {
	return []keySpec{
		// Row 0: Function row + Print/Scroll/Pause (16 keys)
		k(0, 0, 1, "ESC", "Key: Escape", 0),
		k(0, 2, 1, "F1", "Key: F1", 2),
		k(0, 3, 1, "F2", "Key: F2", 3),
		k(0, 4, 1, "F3", "Key: F3", 4),
		k(0, 5, 1, "F4", "Key: F4", 5),
		k(0, 6, 1, "F5", "Key: F5", 6),
		k(0, 7, 1, "F6", "Key: F6", 7),
		k(0, 8, 1, "F7", "Key: F7", 8),
		k(0, 9, 1, "F8", "Key: F8", 9),
		k(0, 11, 1, "F9", "Key: F9", 11),
		k(0, 12, 1, "F10", "Key: F10", 12),
		k(0, 13, 1, "F11", "Key: F11", 13),
		k(0, 14, 1, "F12", "Key: F12", 14),
		k(0, 15, 1, "PRT", "Key: Print Screen", 15),
		k(0, 16, 1, "SCR", "Key: Scroll Lock", 16),
		k(0, 17, 1, "PAU", "Key: Pause/Break", 17),

		// Row 1: Number row + Ins/Home/PgUp (17 keys)
		k(1, 0, 1, "`", "Key: `", 22),
		k(1, 1, 1, "1", "Key: 1", 23),
		k(1, 2, 1, "2", "Key: 2", 24),
		k(1, 3, 1, "3", "Key: 3", 25),
		k(1, 4, 1, "4", "Key: 4", 26),
		k(1, 5, 1, "5", "Key: 5", 27),
		k(1, 6, 1, "6", "Key: 6", 28),
		k(1, 7, 1, "7", "Key: 7", 29),
		k(1, 8, 1, "8", "Key: 8", 30),
		k(1, 9, 1, "9", "Key: 9", 31),
		k(1, 10, 1, "0", "Key: 0", 32),
		k(1, 11, 1, "-", "Key: -", 33),
		k(1, 12, 1, "=", "Key: =", 34),
		k(1, 13, 2, "BKSP", "Key: Backspace", 36, 35),
		k(1, 15, 1, "INS", "Key: Insert", 37),
		k(1, 16, 1, "HOM", "Key: Home", 38),
		k(1, 17, 1, "PGU", "Key: Page Up", 39),

		// Row 2: QWERTY row + Del/End/PgDn (17 keys)
		k(2, 0, 1, "TAB", "Key: Tab", 44),
		k(2, 1, 1, "Q", "Key: Q", 45),
		k(2, 2, 1, "W", "Key: W", 46),
		k(2, 3, 1, "E", "Key: E", 47),
		k(2, 4, 1, "R", "Key: R", 48),
		k(2, 5, 1, "T", "Key: T", 49),
		k(2, 6, 1, "Y", "Key: Y", 50),
		k(2, 7, 1, "U", "Key: U", 51),
		k(2, 8, 1, "I", "Key: I", 52),
		k(2, 9, 1, "O", "Key: O", 53),
		k(2, 10, 1, "P", "Key: P", 54),
		k(2, 11, 1, "[", "Key: [", 55),
		k(2, 12, 1, "]", "Key: ]", 56),
		k(2, 13, 2, "\\", "Key: \\ (ANSI)", 58, 57),
		k(2, 15, 1, "DEL", "Key: Delete", 59),
		k(2, 16, 1, "END", "Key: End", 60),
		k(2, 17, 1, "PGD", "Key: Page Down", 61),

		// Row 3: Home row (13 keys)
		k(3, 0, 2, "CAPS", "Key: Caps Lock", 66, 67),
		k(3, 2, 1, "A", "Key: A", 68),
		k(3, 3, 1, "S", "Key: S", 69),
		k(3, 4, 1, "D", "Key: D", 70),
		k(3, 5, 1, "F", "Key: F", 71),
		k(3, 6, 1, "G", "Key: G", 72),
		k(3, 7, 1, "H", "Key: H", 73),
		k(3, 8, 1, "J", "Key: J", 74),
		k(3, 9, 1, "K", "Key: K", 75),
		k(3, 10, 1, "L", "Key: L", 76),
		k(3, 11, 1, ";", "Key: ;", 77),
		k(3, 12, 1, "'", "Key: '", 78),
		k(3, 13, 2, "ENTER", "Key: Enter", 80, 79),

		// Row 4: Shift row + Up arrow (13 keys)
		k(4, 0, 2, "SHIFT", "Key: Left Shift", 88, 89),
		k(4, 2, 1, "Z", "Key: Z", 90),
		k(4, 3, 1, "X", "Key: X", 91),
		k(4, 4, 1, "C", "Key: C", 92),
		k(4, 5, 1, "V", "Key: V", 93),
		k(4, 6, 1, "B", "Key: B", 94),
		k(4, 7, 1, "N", "Key: N", 95),
		k(4, 8, 1, "M", "Key: M", 96),
		k(4, 9, 1, ",", "Key: ,", 97),
		k(4, 10, 1, ".", "Key: .", 98),
		k(4, 11, 1, "/", "Key: /", 99),
		k(4, 12, 3, "SHIFT", "Key: Right Shift", 100, 101, 102),
		k(4, 16, 1, "↑", "Key: Up Arrow", 104, 103),

		// Row 5: Bottom modifier row + Arrows (11 keys)
		k(5, 0, 1, "CTRL", "Key: Left Control", 110),
		k(5, 1, 1, "SUPER", "Key: Left Windows", 111),
		k(5, 2, 1, "ALT", "Key: Left Alt", 112),
		k(5, 3, 6, "SPACE", "Key: Space", 116, 113, 114, 115, 117, 118),
		k(5, 9, 1, "ALTGR", "Key: Right Alt", 119),
		k(5, 10, 1, "FN", "Key: Fn", 120),
		k(5, 11, 1, "MENU", "Key: Menu", 121),
		k(5, 12, 3, "CTRL", "Key: Right Control", 122, 123, 124),
		k(5, 15, 1, "←", "Key: Left Arrow", 125),
		k(5, 16, 1, "↓", "Key: Down Arrow", 126),
		k(5, 17, 1, "→", "Key: Right Arrow", 127),
	}
}

// layout75ANSIKeys defines an 84-key compact 75% ANSI layout on the W669 6x22 matrix.
func layout75ANSIKeys() []keySpec {
	return []keySpec{
		// Row 0: F-row + Del/Home
		k(0, 0, 1, "ESC", "Key: Escape", 0),
		k(0, 1, 1, "F1", "Key: F1", 2),
		k(0, 2, 1, "F2", "Key: F2", 3),
		k(0, 3, 1, "F3", "Key: F3", 4),
		k(0, 4, 1, "F4", "Key: F4", 5),
		k(0, 5, 1, "F5", "Key: F5", 6),
		k(0, 6, 1, "F6", "Key: F6", 7),
		k(0, 7, 1, "F7", "Key: F7", 8),
		k(0, 8, 1, "F8", "Key: F8", 9),
		k(0, 9, 1, "F9", "Key: F9", 11),
		k(0, 10, 1, "F10", "Key: F10", 12),
		k(0, 11, 1, "F11", "Key: F11", 13),
		k(0, 12, 1, "F12", "Key: F12", 14),
		k(0, 14, 1, "DEL", "Key: Delete", 15, 16),

		// Row 1
		k(1, 0, 1, "`", "Key: `", 22),
		k(1, 1, 1, "1", "Key: 1", 23),
		k(1, 2, 1, "2", "Key: 2", 24),
		k(1, 3, 1, "3", "Key: 3", 25),
		k(1, 4, 1, "4", "Key: 4", 26),
		k(1, 5, 1, "5", "Key: 5", 27),
		k(1, 6, 1, "6", "Key: 6", 28),
		k(1, 7, 1, "7", "Key: 7", 29),
		k(1, 8, 1, "8", "Key: 8", 30),
		k(1, 9, 1, "9", "Key: 9", 31),
		k(1, 10, 1, "0", "Key: 0", 32),
		k(1, 11, 1, "-", "Key: -", 33),
		k(1, 12, 1, "=", "Key: =", 34),
		k(1, 13, 2, "BKSP", "Key: Backspace", 36, 35),
		k(1, 16, 1, "HOM", "Key: Home", 38, 37),

		// Row 2
		k(2, 0, 1, "TAB", "Key: Tab", 44),
		k(2, 1, 1, "Q", "Key: Q", 45),
		k(2, 2, 1, "W", "Key: W", 46),
		k(2, 3, 1, "E", "Key: E", 47),
		k(2, 4, 1, "R", "Key: R", 48),
		k(2, 5, 1, "T", "Key: T", 49),
		k(2, 6, 1, "Y", "Key: Y", 50),
		k(2, 7, 1, "U", "Key: U", 51),
		k(2, 8, 1, "I", "Key: I", 52),
		k(2, 9, 1, "O", "Key: O", 53),
		k(2, 10, 1, "P", "Key: P", 54),
		k(2, 11, 1, "[", "Key: [", 55),
		k(2, 12, 1, "]", "Key: ]", 56),
		k(2, 13, 2, "\\", "Key: \\ (ANSI)", 58, 57),
		k(2, 16, 1, "PGU", "Key: Page Up", 60, 59),

		// Row 3
		k(3, 0, 2, "CAPS", "Key: Caps Lock", 66, 67),
		k(3, 2, 1, "A", "Key: A", 68),
		k(3, 3, 1, "S", "Key: S", 69),
		k(3, 4, 1, "D", "Key: D", 70),
		k(3, 5, 1, "F", "Key: F", 71),
		k(3, 6, 1, "G", "Key: G", 72),
		k(3, 7, 1, "H", "Key: H", 73),
		k(3, 8, 1, "J", "Key: J", 74),
		k(3, 9, 1, "K", "Key: K", 75),
		k(3, 10, 1, "L", "Key: L", 76),
		k(3, 11, 1, ";", "Key: ;", 77),
		k(3, 12, 1, "'", "Key: '", 78),
		k(3, 13, 2, "ENTER", "Key: Enter", 80, 79),
		k(3, 16, 1, "PGD", "Key: Page Down", 82, 81),

		// Row 4
		k(4, 0, 2, "SHIFT", "Key: Left Shift", 88, 89),
		k(4, 2, 1, "Z", "Key: Z", 90),
		k(4, 3, 1, "X", "Key: X", 91),
		k(4, 4, 1, "C", "Key: C", 92),
		k(4, 5, 1, "V", "Key: V", 93),
		k(4, 6, 1, "B", "Key: B", 94),
		k(4, 7, 1, "N", "Key: N", 95),
		k(4, 8, 1, "M", "Key: M", 96),
		k(4, 9, 1, ",", "Key: ,", 97),
		k(4, 10, 1, ".", "Key: .", 98),
		k(4, 11, 1, "/", "Key: /", 99),
		k(4, 12, 3, "SHIFT", "Key: Right Shift", 101, 100, 102),
		k(4, 15, 1, "↑", "Key: Up Arrow", 103),
		k(4, 16, 1, "END", "Key: End", 104),

		// Row 5
		k(5, 0, 1, "CTRL", "Key: Left Control", 110),
		k(5, 1, 1, "SUPER", "Key: Left Windows", 111),
		k(5, 2, 1, "ALT", "Key: Left Alt", 112),
		k(5, 3, 6, "SPACE", "Key: Space", 116, 113, 114, 115, 117, 118),
		k(5, 9, 1, "ALTGR", "Key: Right Alt", 119),
		k(5, 10, 1, "FN", "Key: Fn", 121, 120),
		k(5, 11, 2, "CTRL", "Key: Right Control", 122, 123),
		k(5, 14, 1, "←", "Key: Left Arrow", 124),
		k(5, 15, 1, "↓", "Key: Down Arrow", 125),
		k(5, 16, 1, "→", "Key: Right Arrow", 126),
	}
}

// win68ANSIKeys matches the verified 68-key ANSI layout (AULA WIN 68 HE / SI2828HEARGB).
func win68ANSIKeys() []keySpec {
	return []keySpec{
		// Row 0 (hardware row 1)
		k(0, 0, 1, "ESC", "Key: Escape", 22),
		k(0, 1, 1, "1", "Key: 1", 23),
		k(0, 2, 1, "2", "Key: 2", 24),
		k(0, 3, 1, "3", "Key: 3", 25),
		k(0, 4, 1, "4", "Key: 4", 26),
		k(0, 5, 1, "5", "Key: 5", 27),
		k(0, 6, 1, "6", "Key: 6", 28),
		k(0, 7, 1, "7", "Key: 7", 29),
		k(0, 8, 1, "8", "Key: 8", 30),
		k(0, 9, 1, "9", "Key: 9", 31),
		k(0, 10, 1, "0", "Key: 0", 32),
		k(0, 11, 1, "-", "Key: -", 33),
		k(0, 12, 1, "=", "Key: =", 34),
		k(0, 13, 2, "BKSP", "Key: Backspace", 36, 35),
		k(0, 16, 1, "INS", "Key: Insert", 38),

		// Row 1 (hardware row 2)
		k(1, 0, 1, "TAB", "Key: Tab", 44),
		k(1, 1, 1, "Q", "Key: Q", 45),
		k(1, 2, 1, "W", "Key: W", 46),
		k(1, 3, 1, "E", "Key: E", 47),
		k(1, 4, 1, "R", "Key: R", 48),
		k(1, 5, 1, "T", "Key: T", 49),
		k(1, 6, 1, "Y", "Key: Y", 50),
		k(1, 7, 1, "U", "Key: U", 51),
		k(1, 8, 1, "I", "Key: I", 52),
		k(1, 9, 1, "O", "Key: O", 53),
		k(1, 10, 1, "P", "Key: P", 54),
		k(1, 11, 1, "[", "Key: [", 55),
		k(1, 12, 1, "]", "Key: ]", 56),
		k(1, 13, 2, "\\", "Key: \\ (ANSI)", 58, 57),
		k(1, 16, 1, "DEL", "Key: Delete", 60),

		// Row 2 (hardware row 3)
		k(2, 0, 2, "CAPS", "Key: Caps Lock", 66, 67),
		k(2, 2, 1, "A", "Key: A", 68),
		k(2, 3, 1, "S", "Key: S", 69),
		k(2, 4, 1, "D", "Key: D", 70),
		k(2, 5, 1, "F", "Key: F", 71),
		k(2, 6, 1, "G", "Key: G", 72),
		k(2, 7, 1, "H", "Key: H", 73),
		k(2, 8, 1, "J", "Key: J", 74),
		k(2, 9, 1, "K", "Key: K", 75),
		k(2, 10, 1, "L", "Key: L", 76),
		k(2, 11, 1, ";", "Key: ;", 77),
		k(2, 12, 1, "'", "Key: '", 78),
		k(2, 13, 2, "ENTER", "Key: Enter", 80, 79),
		k(2, 16, 1, "PGU", "Key: Page Up", 82),

		// Row 3 (hardware row 4)
		k(3, 0, 2, "SHIFT", "Key: Left Shift", 88, 89),
		k(3, 2, 1, "Z", "Key: Z", 90),
		k(3, 3, 1, "X", "Key: X", 91),
		k(3, 4, 1, "C", "Key: C", 92),
		k(3, 5, 1, "V", "Key: V", 93),
		k(3, 6, 1, "B", "Key: B", 94),
		k(3, 7, 1, "N", "Key: N", 95),
		k(3, 8, 1, "M", "Key: M", 96),
		k(3, 9, 1, ",", "Key: ,", 97),
		k(3, 10, 1, ".", "Key: .", 98),
		k(3, 11, 1, "/", "Key: /", 99),
		k(3, 12, 3, "SHIFT", "Key: Right Shift", 101, 100, 102),
		k(3, 15, 1, "↑", "Key: Up Arrow", 103),
		k(3, 16, 1, "PGD", "Key: Page Down", 104),

		// Row 4 (hardware row 5)
		k(4, 0, 1, "CTRL", "Key: Left Control", 110),
		k(4, 1, 1, "SUPER", "Key: Left Windows", 111),
		k(4, 2, 1, "ALT", "Key: Left Alt", 112),
		k(4, 3, 6, "SPACE", "Key: Space", 116, 113, 114, 115, 117, 118),
		k(4, 9, 1, "ALTGR", "Key: Right Alt", 119),
		k(4, 10, 2, "FN", "Key: Fn", 121, 120),
		k(4, 12, 2, "CTRL", "Key: Right Control", 122, 123),
		k(4, 14, 1, "←", "Key: Left Arrow", 124),
		k(4, 15, 1, "↓", "Key: Down Arrow", 125),
		k(4, 16, 1, "→", "Key: Right Arrow", 126),
	}
}

// win60ANSIKeys matches the verified 61-key ANSI layout (AULA WIN 60 HE / SI2825HEARGB).
func win60ANSIKeys() []keySpec {
	return []keySpec{
		// Row 0 (hardware row 1)
		k(0, 0, 1, "ESC", "Key: Escape", 22),
		k(0, 1, 1, "1", "Key: 1", 23),
		k(0, 2, 1, "2", "Key: 2", 24),
		k(0, 3, 1, "3", "Key: 3", 25),
		k(0, 4, 1, "4", "Key: 4", 26),
		k(0, 5, 1, "5", "Key: 5", 27),
		k(0, 6, 1, "6", "Key: 6", 28),
		k(0, 7, 1, "7", "Key: 7", 29),
		k(0, 8, 1, "8", "Key: 8", 30),
		k(0, 9, 1, "9", "Key: 9", 31),
		k(0, 10, 1, "0", "Key: 0", 32),
		k(0, 11, 1, "-", "Key: -", 33),
		k(0, 12, 1, "=", "Key: =", 34),
		k(0, 13, 2, "BKSP", "Key: Backspace", 36, 35),

		// Row 1 (hardware row 2)
		k(1, 0, 1, "TAB", "Key: Tab", 44),
		k(1, 1, 1, "Q", "Key: Q", 45),
		k(1, 2, 1, "W", "Key: W", 46),
		k(1, 3, 1, "E", "Key: E", 47),
		k(1, 4, 1, "R", "Key: R", 48),
		k(1, 5, 1, "T", "Key: T", 49),
		k(1, 6, 1, "Y", "Key: Y", 50),
		k(1, 7, 1, "U", "Key: U", 51),
		k(1, 8, 1, "I", "Key: I", 52),
		k(1, 9, 1, "O", "Key: O", 53),
		k(1, 10, 1, "P", "Key: P", 54),
		k(1, 11, 1, "[", "Key: [", 55),
		k(1, 12, 1, "]", "Key: ]", 56),
		k(1, 13, 2, "\\", "Key: \\ (ANSI)", 58, 57),

		// Row 2 (hardware row 3)
		k(2, 0, 2, "CAPS", "Key: Caps Lock", 66, 67),
		k(2, 2, 1, "A", "Key: A", 68),
		k(2, 3, 1, "S", "Key: S", 69),
		k(2, 4, 1, "D", "Key: D", 70),
		k(2, 5, 1, "F", "Key: F", 71),
		k(2, 6, 1, "G", "Key: G", 72),
		k(2, 7, 1, "H", "Key: H", 73),
		k(2, 8, 1, "J", "Key: J", 74),
		k(2, 9, 1, "K", "Key: K", 75),
		k(2, 10, 1, "L", "Key: L", 76),
		k(2, 11, 1, ";", "Key: ;", 77),
		k(2, 12, 1, "'", "Key: '", 78),
		k(2, 13, 2, "ENTER", "Key: Enter", 80, 79),

		// Row 3 (hardware row 4)
		k(3, 0, 2, "SHIFT", "Key: Left Shift", 88, 89),
		k(3, 2, 1, "Z", "Key: Z", 90),
		k(3, 3, 1, "X", "Key: X", 91),
		k(3, 4, 1, "C", "Key: C", 92),
		k(3, 5, 1, "V", "Key: V", 93),
		k(3, 6, 1, "B", "Key: B", 94),
		k(3, 7, 1, "N", "Key: N", 95),
		k(3, 8, 1, "M", "Key: M", 96),
		k(3, 9, 1, ",", "Key: ,", 97),
		k(3, 10, 1, ".", "Key: .", 98),
		k(3, 11, 1, "/", "Key: /", 99),
		k(3, 12, 3, "SHIFT", "Key: Right Shift", 100, 101, 102),

		// Row 4 (hardware row 5)
		k(4, 0, 1, "CTRL", "Key: Left Control", 110),
		k(4, 1, 1, "SUPER", "Key: Left Windows", 111),
		k(4, 2, 1, "ALT", "Key: Left Alt", 112),
		k(4, 3, 6, "SPACE", "Key: Space", 116, 113, 114, 115, 117, 118),
		k(4, 9, 1, "ALTGR", "Key: Right Alt", 119),
		k(4, 10, 1, "MENU", "Key: Menu", 120),
		k(4, 11, 2, "CTRL", "Key: Right Control", 121),
		k(4, 13, 2, "FN", "Key: Fn", 122),
	}
}
