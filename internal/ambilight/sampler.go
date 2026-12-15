package ambilight

import (
	"strconv"
	"sync"
	"time"

	"github.com/Davidjc13/keywave-studio/internal/colorutil"
)

type Sampler struct {
	mu     sync.Mutex
	active bool
	grid   [][]colorutil.RGB
	rows   int
	cols   int
}

func NewSampler(rows, cols int) *Sampler {
	as := &Sampler{}
	as.SetDimensions(rows, cols)
	go as.loop()
	return as
}

func (as *Sampler) SetDimensions(rows, cols int) {
	if rows < 1 {
		rows = 1
	}
	if cols < 1 {
		cols = 1
	}
	as.mu.Lock()
	if as.rows != rows || as.cols != cols {
		as.rows = rows
		as.cols = cols
		as.grid = make([][]colorutil.RGB, rows)
		for r := 0; r < rows; r++ {
			as.grid[r] = make([]colorutil.RGB, cols)
		}
	}
	as.mu.Unlock()
}

func (as *Sampler) SetActive(on bool) {
	as.mu.Lock()
	as.active = on
	as.mu.Unlock()
}

func (as *Sampler) Grid() [][]colorutil.RGB {
	as.mu.Lock()
	defer as.mu.Unlock()
	out := make([][]colorutil.RGB, as.rows)
	for r := 0; r < as.rows; r++ {
		out[r] = append([]colorutil.RGB(nil), as.grid[r]...)
	}
	return out
}

func parsePPMGrid(ppm []byte, rows, cols int) ([][]colorutil.RGB, bool) {
	if len(ppm) < 16 || string(ppm[0:2]) != "P6" {
		return nil, false
	}
	idx := 2
	nextToken := func() string {
		for idx < len(ppm) {
			if ppm[idx] == '#' {
				for idx < len(ppm) && ppm[idx] != '\n' {
					idx++
				}
			} else if ppm[idx] <= ' ' {
				idx++
			} else {
				break
			}
		}
		start := idx
		for idx < len(ppm) && ppm[idx] > ' ' {
			idx++
		}
		return string(ppm[start:idx])
	}
	w, err1 := strconv.Atoi(nextToken())
	h, err2 := strconv.Atoi(nextToken())
	maxv, err3 := strconv.Atoi(nextToken())
	if err1 != nil || err2 != nil || err3 != nil || w <= 0 || h <= 0 || maxv <= 0 {
		return nil, false
	}
	if idx < len(ppm) && ppm[idx] <= ' ' {
		idx++
	}
	pix := ppm[idx:]
	if len(pix) < w*h*3 {
		return nil, false
	}

	res := make([][]colorutil.RGB, rows)
	for r := 0; r < rows; r++ {
		res[r] = make([]colorutil.RGB, cols)
		y0 := r * h / rows
		y1 := max(y0+1, (r+1)*h/rows)
		for c := 0; c < cols; c++ {
			x0 := c * w / cols
			x1 := max(x0+1, (c+1)*w/cols)
			var sr, sg, sb, cnt int
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					p := (y*w + x) * 3
					sr += int(pix[p])
					sg += int(pix[p+1])
					sb += int(pix[p+2])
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

func (as *Sampler) loop() {
	for {
		as.mu.Lock()
		act := as.active
		rows, cols := as.rows, as.cols
		as.mu.Unlock()
		if !act {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		if sample, ok := captureScreenGrid(rows, cols); ok {
			as.mu.Lock()
			if len(as.grid) == rows && (rows == 0 || len(as.grid[0]) == cols) {
				for r := 0; r < rows; r++ {
					for c := 0; c < cols; c++ {
						as.grid[r][c] = colorutil.Lerp(as.grid[r][c], sample[r][c], 0.42)
					}
				}
			}
			as.mu.Unlock()
		}
		time.Sleep(60 * time.Millisecond)
	}
}
