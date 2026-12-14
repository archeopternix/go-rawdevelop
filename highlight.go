package rawdevelop

import (
	"image"
	"slices"
)

type highlightRecovery struct {
	mosaic             []float32
	saturated, defects []bool
	stride             int
	bounds             image.Rectangle
	pattern            [4]int
}

func (h highlightRecovery) recover(x, y int, rgb [3]float64) ([3]float64, bool) {
	var seen, clipped [3]int
	for sy := max(y-1, h.bounds.Min.Y); sy <= min(y+1, h.bounds.Max.Y-1); sy++ {
		for sx := max(x-1, h.bounds.Min.X); sx <= min(x+1, h.bounds.Max.X-1); sx++ {
			channel := h.pattern[cfaSite(sx, sy)]
			i := sy*h.stride + sx
			if h.defects != nil && h.defects[i] {
				continue
			}
			seen[channel]++
			if h.saturated[i] {
				clipped[channel]++
			}
		}
	}
	measured := h.pattern[cfaSite(x, y)]
	i := y*h.stride + x
	if h.defects == nil || !h.defects[i] {
		seen[measured], clipped[measured] = 1, 0
		if h.saturated[i] {
			clipped[measured] = 1
		}
	}
	if clipped == [3]int{} {
		return rgb, false
	}
	anchor := -1
	for c := range rgb {
		if seen[c] > 0 && clipped[c] == 0 && rgb[c] > 1e-5 && (anchor < 0 || rgb[c] > rgb[anchor]) {
			anchor = c
		}
	}
	if anchor < 0 {
		return rgb, true
	}

	unrecovered := false
	for c, count := range clipped {
		if count == 0 {
			continue
		}
		ratio, ok := h.neighborRatio(x, y, c, anchor)
		if !ok {
			unrecovered = true
			continue
		}
		// Blend where the demosaiced channel has both clipped and valid support.
		// Limit growth relative to the local signal to suppress colored halos.
		value := min(rgb[anchor]*ratio, 4*max(rgb[anchor], rgb[c]))
		rgb[c] += float64(count) / float64(seen[c]) * max(0, value-rgb[c])
	}
	return rgb, unrecovered
}

func (h highlightRecovery) neighborRatio(x, y, channel, anchor int) (float64, bool) {
	// Complete Bayer cells supply co-located RGB estimates without mixing
	// clipped, defective, or masked samples into a donor ratio.
	x, y = x&^1, y&^1
	var ratios [25]float64
	n := 0
	for sy := y - 4; sy <= y+4; sy += 2 {
		for sx := x - 4; sx <= x+4; sx += 2 {
			if !image.Rect(sx, sy, sx+2, sy+2).In(h.bounds) {
				continue
			}
			var values [3]float64
			valid := true
			for site, color := range h.pattern {
				i := (sy+site/2)*h.stride + sx + site%2
				if h.saturated[i] || h.defects != nil && h.defects[i] {
					valid = false
					break
				}
				value := float64(h.mosaic[i])
				if color == 1 {
					value *= 0.5
				}
				values[color] += value
			}
			if valid && values[anchor] > 1e-5 {
				ratio := values[channel] / values[anchor]
				if ratio >= 0.125 && ratio <= 8 {
					ratios[n] = ratio
					n++
				}
			}
		}
	}
	if n < 2 {
		return 0, false
	}
	slices.Sort(ratios[:n])
	return (ratios[(n-1)/2] + ratios[n/2]) * 0.5, true
}
