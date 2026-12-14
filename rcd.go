package rawdevelop

import (
	"context"
	"fmt"
	"image"
	"math"
)

// RCD follows the four stages in Luis Sanz Rodríguez's published algorithm
// description at https://github.com/LuisSR/RCD-Demosaicing.
type rcdFrame struct {
	cfa, green, opposite []float32
	stride               int
	bounds               image.Rectangle
	pattern              [4]int
}

func (f rcdFrame) index(x, y int) int {
	return mirror(y, f.bounds.Min.Y, f.bounds.Max.Y)*f.stride + mirror(x, f.bounds.Min.X, f.bounds.Max.X)
}

func (f rcdFrame) sample(x, y int) float64 {
	return float64(f.cfa[f.index(x, y)])
}

func (f rcdFrame) lowPass(x, y int) float64 {
	return (4*f.sample(x, y) +
		2*(f.sample(x-1, y)+f.sample(x+1, y)+f.sample(x, y-1)+f.sample(x, y+1)) +
		f.sample(x-1, y-1) + f.sample(x+1, y-1) + f.sample(x-1, y+1) + f.sample(x+1, y+1)) / 16
}

// Same-phase second differences suppress the alternating color term.
func (f rcdFrame) roughness(x, y, dx, dy int) float64 {
	var energy float64
	for phase := -1; phase <= 1; phase++ {
		cx, cy := x+phase*dx, y+phase*dy
		d := f.sample(cx-2*dx, cy-2*dy) - 2*f.sample(cx, cy) + f.sample(cx+2*dx, cy+2*dy)
		energy += d * d
	}
	return energy
}

func (f rcdFrame) axisWeight(x, y, dx, dy, ex, ey int) float64 {
	discriminate := func(x, y int) float64 {
		a := 1e-10 + f.roughness(x, y, dx, dy)
		b := 1e-10 + f.roughness(x, y, ex, ey)
		return b / (a + b)
	}
	center := discriminate(x, y)
	near := (discriminate(x-2, y) + discriminate(x+2, y) +
		discriminate(x, y-2) + discriminate(x, y+2)) / 4
	if math.Abs(near-0.5) > math.Abs(center-0.5) {
		return near
	}
	return center
}

func (f rcdFrame) greenAxis(x, y, dx, dy int, low float64) float64 {
	var total, weight float64
	for sign := -1; sign <= 1; sign += 2 {
		sx, sy := sign*dx, sign*dy
		far := f.lowPass(x+2*sx, y+2*sy)
		near := f.sample(x+sx, y+sy)
		estimate := near * (1 + (low-far)/max(1e-5, low+far))
		gradient := math.Abs(f.sample(x, y)-f.sample(x+2*sx, y+2*sy)) +
			math.Abs(near-f.sample(x+3*sx, y+3*sy))
		w := 1 / (1e-5 + gradient)
		total += estimate * w
		weight += w
	}
	return total / weight
}

func (f rcdFrame) diagonalDifference(x, y, dx, dy int) float64 {
	var total, weight float64
	center := float64(f.green[f.index(x, y)])
	for sign := -1; sign <= 1; sign += 2 {
		sx, sy := sign*dx, sign*dy
		near := float64(f.green[f.index(x+sx, y+sy)])
		far := float64(f.green[f.index(x+2*sx, y+2*sy)])
		w := 1 / (1e-5 + math.Abs(center-near) + math.Abs(center-far) +
			math.Abs(f.sample(x, y)-f.sample(x+2*sx, y+2*sy)))
		total += w * (f.sample(x+sx, y+sy) - near)
		weight += w
	}
	return total / weight
}

func prepareRCD(ctx context.Context, mosaic []float32, stride int, bounds image.Rectangle, pattern [4]int) (rcdFrame, error) {
	f := rcdFrame{mosaic, make([]float32, len(mosaic)), make([]float32, len(mosaic)), stride, bounds, pattern}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return f, err
		}
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			i := y*stride + x
			if pattern[cfaSite(x, y)] == 1 {
				f.green[i] = mosaic[i]
				continue
			}
			low := f.lowPass(x, y)
			w := f.axisWeight(x, y, 1, 0, 0, 1)
			value := w*f.greenAxis(x, y, 1, 0, low) + (1-w)*f.greenAxis(x, y, 0, 1, low)
			if value > math.MaxFloat32 {
				return f, fmt.Errorf("%w: RCD green at (%d,%d)", ErrNumerical, x, y)
			}
			f.green[i] = float32(value)
		}
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return f, err
		}
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if pattern[cfaSite(x, y)] == 1 {
				continue
			}
			i := y*stride + x
			w := f.axisWeight(x, y, 1, 1, 1, -1)
			value := float64(f.green[i]) + w*f.diagonalDifference(x, y, 1, 1) + (1-w)*f.diagonalDifference(x, y, 1, -1)
			if math.Abs(value) > math.MaxFloat32 {
				return f, fmt.Errorf("%w: RCD chroma at (%d,%d)", ErrNumerical, x, y)
			}
			f.opposite[i] = float32(value)
		}
	}
	return f, nil
}

func (f rcdFrame) pixel(x, y int) [3]float64 {
	i := y*f.stride + x
	channel := f.pattern[cfaSite(x, y)]
	green := float64(f.green[i])
	rgb := [3]float64{0, green, 0}
	if channel != 1 {
		rgb[channel], rgb[2-channel] = float64(f.cfa[i]), float64(f.opposite[i])
		return rgb
	}
	var red, blue, weight float64
	for _, step := range [...]image.Point{{X: -1}, {X: 1}, {Y: -1}, {Y: 1}} {
		nx, ny := x+step.X, y+step.Y
		neighbor := f.index(nx, ny)
		ng := float64(f.green[neighbor])
		far := float64(f.green[f.index(nx+step.X, ny+step.Y)])
		w := 1 / (1e-5 + math.Abs(green-ng) + math.Abs(green-far))
		r, b := float64(f.cfa[neighbor]), float64(f.opposite[neighbor])
		if f.pattern[cfaSite(nx, ny)] == 2 {
			r, b = b, r
		}
		red += w * (r - ng)
		blue += w * (b - ng)
		weight += w
	}
	rgb[0], rgb[2] = green+red/weight, green+blue/weight
	return rgb
}
