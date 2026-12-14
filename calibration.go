package rawdevelop

import (
	"context"
	"fmt"
	"image"
	"math"

	"github.com/archeopternix/go-rawdecode"
)

const (
	defaultMaxPixels       = 100_000_000
	defaultMaxWorkingBytes = 768 << 20
	neutralHistogramBytes  = 4 * (1 << 16) * 8
)

type sensorFrame struct {
	bounds, active image.Rectangle
	pattern        [4]int // RGB indices, in CFA order.
	maxCode        uint16
}

type sensorCalibration struct {
	black, white, rangeBySite [4]float64
}

func cfaSite(x, y int) int {
	return (y&1)*2 + (x & 1)
}

func inspectSensor(src *rawdecode.Result, maxPixels uint64) (sensorFrame, error) {
	var frame sensorFrame
	if src == nil {
		return frame, fmt.Errorf("%w: nil sensor", ErrInvalidSource)
	}
	s := src.Info.Sensor
	if s.Width < 2 || s.Height < 2 || s.BitsPerSample == 0 || s.BitsPerSample > 16 {
		return frame, fmt.Errorf("%w: invalid dimensions or bit depth", ErrInvalidSource)
	}
	if maxPixels == 0 {
		maxPixels = defaultMaxPixels
	}
	if uint64(s.Width) > maxPixels/uint64(s.Height) {
		return frame, fmt.Errorf("%w: sensor dimensions %dx%d", ErrLimit, s.Width, s.Height)
	}
	if s.Width > len(src.Samples)/s.Height || len(src.Samples) != s.Width*s.Height {
		return frame, fmt.Errorf("%w: sample count does not match %dx%d", ErrInvalidSource, s.Width, s.Height)
	}
	if s.CFA.Width != 2 || s.CFA.Height != 2 || len(s.CFA.Pattern) != 4 {
		return frame, fmt.Errorf("%w: expected a 2x2 Bayer CFA", ErrUnsupportedSensor)
	}
	var counts [3]int
	for i, channel := range s.CFA.Pattern {
		if channel < rawdecode.Red || channel > rawdecode.Blue {
			return frame, fmt.Errorf("%w: invalid CFA channel at site %d", ErrUnsupportedSensor, i)
		}
		frame.pattern[i] = int(channel - rawdecode.Red)
		counts[frame.pattern[i]]++
	}
	if counts != [3]int{1, 2, 1} || (frame.pattern[0] == 1) != (frame.pattern[3] == 1) {
		return frame, fmt.Errorf("%w: invalid Bayer pattern", ErrUnsupportedSensor)
	}
	frame.bounds = image.Rect(0, 0, s.Width, s.Height)
	frame.active = frame.bounds
	if s.ActiveAreaKnown {
		if s.ActiveArea.Empty() || !s.ActiveArea.In(frame.bounds) ||
			s.ActiveArea.Dx() < 2 || s.ActiveArea.Dy() < 2 {
			return frame, fmt.Errorf("%w: invalid sensor active area", ErrInvalidSource)
		}
		frame.active = s.ActiveArea
	}
	frame.maxCode = uint16((uint32(1) << s.BitsPerSample) - 1)
	return frame, nil
}

func resolveLevels(s rawdecode.SensorInfo, limit uint16, opts *SensorLevels, fallback bool) (sensorCalibration, bool, error) {
	var c sensorCalibration
	if opts != nil && (len(opts.Black) != 4 || len(opts.White) != 4) {
		return c, false, fmt.Errorf("%w: sensor level override requires four black and four white levels", ErrInvalidOptions)
	}
	if opts == nil && (len(s.BlackLevels) != 0 && len(s.BlackLevels) != 4 || len(s.WhiteLevels) != 0 && len(s.WhiteLevels) != 4) {
		return c, false, fmt.Errorf("%w: sensor metadata levels must have four sites", ErrInvalidSource)
	}
	missing := opts == nil && (len(s.BlackLevels) == 0 || len(s.WhiteLevels) == 0)
	if missing && !fallback {
		return c, false, fmt.Errorf("%w: black or saturation levels; supply Options.Levels", ErrMissingCalibration)
	}
	for i := range c.black {
		if opts != nil {
			c.black[i], c.white[i] = opts.Black[i], opts.White[i]
		} else {
			if len(s.BlackLevels) == 4 {
				c.black[i] = float64(s.BlackLevels[i])
			}
			c.white[i] = float64(limit)
			if len(s.WhiteLevels) == 4 {
				c.white[i] = float64(s.WhiteLevels[i])
			}
		}
		c.rangeBySite[i] = c.white[i] - c.black[i]
		if !finite(c.black[i]) || !finite(c.white[i]) || c.black[i] < 0 ||
			c.white[i] > float64(limit) || c.rangeBySite[i] <= 0 {
			kind := ErrInvalidSource
			if opts != nil {
				kind = ErrInvalidOptions
			}
			return c, false, fmt.Errorf("%w: invalid black or white level at CFA site %d", kind, i)
		}
	}
	return c, missing, nil
}

func resolveGains(ctx context.Context, mosaic []float32, src *rawdecode.Result, frame sensorFrame,
	cal sensorCalibration, opts Options, native bool) ([4]float64, [3]float64, bool, error) {
	var gains [4]float64
	var rgb [3]float64
	wb := opts.WhiteBalance
	fallback := false
	switch wb.Mode {
	case WBAsShot:
		values := src.Info.Sensor.WhiteBalance
		switch len(values) {
		case 4:
			copy(gains[:], values)
		case 0:
			if opts.Calibration != CalibrationExplicitFallback {
				return gains, rgb, false, fmt.Errorf("%w: as-shot white balance", ErrMissingCalibration)
			}
			fallback = true
			gains = [4]float64{1, 1, 1, 1}
		default:
			return gains, rgb, false, fmt.Errorf("%w: invalid as-shot gain count", ErrInvalidSource)
		}
	case WBManual:
		copy(gains[:], wb.Gains)
	case WBNeutralReference:
		medians, err := neutralMedians(ctx, mosaic, src.Samples, frame.bounds.Dx(), wb.NeutralRegion, cal)
		if err != nil {
			return gains, rgb, false, err
		}
		if native {
			var greenMean float64
			for i, channel := range frame.pattern {
				if channel == 1 {
					greenMean += medians[i] * 0.5
				}
			}
			for i, channel := range frame.pattern {
				if channel == 1 {
					medians[i] = greenMean
				}
			}
		}
		// Dividing by a shared green reference keeps gain computation in range.
		var ref float64
		for i, channel := range frame.pattern {
			if channel == 1 {
				ref += medians[i] * 0.5
			}
		}
		for i, median := range medians {
			gains[i] = ref / median
		}
	}
	var green float64
	for i, gain := range gains {
		if !finite(gain) || gain <= 0 {
			kind := ErrInvalidOptions
			if wb.Mode == WBAsShot {
				kind = ErrInvalidSource
			}
			return gains, rgb, false, fmt.Errorf("%w: white-balance gain at CFA site %d", kind, i)
		}
		if frame.pattern[i] == 1 {
			green += gain * 0.5
		}
	}
	for i, gain := range gains {
		gains[i] = gain / green
		if gains[i] < 0.125 || gains[i] > 8 || !finite(gains[i]) {
			return gains, rgb, false, fmt.Errorf("%w: normalized gain at site %d outside [0.125,8]", ErrInvalidOptions, i)
		}
		channel := frame.pattern[i]
		if native && channel == 1 {
			if math.Abs(gains[i]-1) > 1e-6 {
				return gains, rgb, false, fmt.Errorf("%w: native matrix requires a shared green gain", ErrUnsupportedSensor)
			}
			gains[i] = 1
		}
		rgb[channel] = gains[i]
	}
	return gains, rgb, fallback, nil
}

func neutralMedians(ctx context.Context, mosaic []float32, raw []uint16, width int,
	rect image.Rectangle, cal sensorCalibration) ([4]float64, error) {
	var medians [4]float64
	// A relative log scale bounds median error after spatial corrections,
	// which can move the samples away from the original integer code grid.
	hist := make([][1 << 16]uint64, 4)
	var counts [4]uint64
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return medians, err
		}
		for x := rect.Min.X; x < rect.Max.X; x++ {
			site, index := cfaSite(x, y), y*width+x
			v := float64(mosaic[index])
			code := float64(raw[index])
			if code >= cal.white[site] || code <= cal.black[site]+cal.rangeBySite[site]*0.01 || v < 1e-6 {
				continue
			}
			bin := int(math.Round(math.Log2(v)*1024)) + 32768
			if bin < 0 || bin >= len(hist[site]) {
				continue
			}
			hist[site][bin]++
			counts[site]++
		}
	}
	for site, total := range counts {
		if total < 16 {
			return medians, fmt.Errorf("%w: neutral region needs 16 usable samples per CFA site", ErrMissingCalibration)
		}
		var cumulative uint64
		for bin, count := range hist[site] {
			cumulative += count
			if cumulative > total/2 {
				medians[site] = math.Exp2(float64(bin-32768) / 1024)
				break
			}
		}
	}
	return medians, nil
}
