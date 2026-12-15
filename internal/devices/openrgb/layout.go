package openrgb

import (
	"fmt"
	"math"
	"strings"
)

type KeyCell struct {
	Row     int    `json:"row"`
	Col     int    `json:"col"`
	RowSpan int    `json:"row_span"`
	ColSpan int    `json:"col_span"`
	LED     int    `json:"led"`
	Label   string `json:"label"`
	Span    []int  `json:"span"`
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
