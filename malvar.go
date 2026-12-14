package rawdevelop

import "image"

// mirror preserves absolute Bayer parity at even and odd crop boundaries.
func mirror(v, low, high int) int {
	for v < low || v >= high {
		if v < low {
			v = 2*low - v
		} else {
			v = 2*(high-1) - v
		}
	}
	return v
}

// malvar implements the four filters in Malvar, He and Cutler (2004), Figure 2.
func malvar(mosaic []float32, stride int, bounds image.Rectangle, cfa [4]int, x, y int) [3]float64 {
	x0, x4 := x-2, x+2
	x1, x3 := x-1, x+1
	y0, y4 := y-2, y+2
	y1, y3 := y-1, y+1
	if x0 < bounds.Min.X || x4 >= bounds.Max.X {
		x0, x1 = mirror(x0, bounds.Min.X, bounds.Max.X), mirror(x1, bounds.Min.X, bounds.Max.X)
		x3, x4 = mirror(x3, bounds.Min.X, bounds.Max.X), mirror(x4, bounds.Min.X, bounds.Max.X)
	}
	if y0 < bounds.Min.Y || y4 >= bounds.Max.Y {
		y0, y1 = mirror(y0, bounds.Min.Y, bounds.Max.Y), mirror(y1, bounds.Min.Y, bounds.Max.Y)
		y3, y4 = mirror(y3, bounds.Min.Y, bounds.Max.Y), mirror(y4, bounds.Min.Y, bounds.Max.Y)
	}
	north, middle, south := y1*stride, y*stride, y3*stride
	center := float64(mosaic[middle+x])
	nearX := float64(mosaic[middle+x1]) + float64(mosaic[middle+x3])
	nearY := float64(mosaic[north+x]) + float64(mosaic[south+x])
	farX := float64(mosaic[middle+x0]) + float64(mosaic[middle+x4])
	farY := float64(mosaic[y0*stride+x]) + float64(mosaic[y4*stride+x])
	diag := float64(mosaic[north+x1]) + float64(mosaic[north+x3]) +
		float64(mosaic[south+x1]) + float64(mosaic[south+x3])
	var rgb [3]float64
	channel := cfa[cfaSite(x, y)]
	rgb[channel] = center
	if channel == 1 {
		horizontal := cfa[cfaSite(x^1, y)]
		rgb[horizontal] = (5*center + 4*nearX - farX + 0.5*farY - diag) / 8
		rgb[2-horizontal] = (5*center + 4*nearY - farY + 0.5*farX - diag) / 8
	} else {
		rgb[1] = (4*center + 2*(nearX+nearY) - farX - farY) / 8
		rgb[2-channel] = (6*center + 2*diag - 1.5*(farX+farY)) / 8
	}
	return rgb
}
