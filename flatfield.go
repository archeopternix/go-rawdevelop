package rawdevelop

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/archeopternix/go-rawdecode"
)

// BuildFlatField derives a bounded correction map from evenly lit Bayer captures.
func BuildFlatField(ctx context.Context, refs []*rawdecode.Result, opts FlatFieldOptions) (*FlatFieldProfile, error) {
	return BuildFlatFieldWithDefects(ctx, refs, opts, nil)
}

// BuildFlatFieldWithDefects excludes the listed sensor sites from every reference.
// The gain at an excluded site is estimated from nearby samples of the same CFA phase.
func BuildFlatFieldWithDefects(ctx context.Context, refs []*rawdecode.Result, opts FlatFieldOptions, defects *DefectMap) (*FlatFieldProfile, error) {
	if ctx == nil || len(refs) == 0 {
		return nil, fmt.Errorf("%w: flat field requires a context and reference captures", ErrInvalidOptions)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opts.MaxGain == 0 {
		opts.MaxGain = 3
	}
	if opts.SmoothingRadius == 0 {
		opts.SmoothingRadius = 8
	}
	if opts.MaxGain < 1 || opts.MaxGain > 3 || !finite(float64(opts.MaxGain)) ||
		opts.SmoothingRadius < 1 || opts.SmoothingRadius > 1024 {
		return nil, fmt.Errorf("%w: flat-field gain must be in [1,3] and radius in [1,1024]", ErrInvalidOptions)
	}
	first := refs[0]
	frame, err := inspectSensor(first, defaultMaxPixels)
	if err != nil {
		return nil, err
	}
	meta := first.Info.Metadata
	if identity(meta.Make, meta.Model).make == "" || normalizeIdentity(meta.Model) == "" {
		return nil, fmt.Errorf("%w: flat-field reference camera identity is missing", ErrMissingCalibration)
	}
	width, height := frame.bounds.Dx(), frame.bounds.Dy()
	// One integral image pair is reused across CFA sites.
	integralSize := uint64((width+1)/2+1) * uint64((height+1)/2+1)
	siteBytes := uint64(len(first.Samples))*4 + integralSize*16
	if defects != nil {
		siteBytes += uint64(len(first.Samples))
	}
	if siteBytes > defaultMaxWorkingBytes || uint64(len(refs)) > (defaultMaxWorkingBytes-siteBytes)/128 {
		return nil, fmt.Errorf("%w: flat-field build exceeds working-memory budget", ErrLimit)
	}
	calibrations := make([]sensorCalibration, len(refs))
	optics := &FlatFieldProfile{Lens: meta.Lens, FocalLengthMM: meta.FocalLengthMM, Aperture: meta.Aperture}
	for i, ref := range refs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		candidate, err := inspectSensor(ref, defaultMaxPixels)
		if err != nil {
			return nil, fmt.Errorf("flat-field reference %d: %w", i, err)
		}
		m := ref.Info.Metadata
		if candidate != frame || identity(m.Make, m.Model) != identity(meta.Make, meta.Model) ||
			!mergeOptics(optics, m) {
			return nil, fmt.Errorf("%w: geometry, CFA, camera or optics of reference %d", ErrIncompatibleFlatField, i)
		}
		calibrations[i], _, err = resolveLevels(ref.Info.Sensor, frame.maxCode, opts.Levels, false)
		if err != nil {
			return nil, fmt.Errorf("flat-field reference %d: %w", i, err)
		}
	}
	mask, err := prepareDefects(ctx, defects, frame.bounds)
	if err != nil {
		return nil, err
	}
	gains := make([]float32, len(first.Samples))
	for y := range height {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for x := range width {
			gains[y*width+x] = 1
		}
	}
	sum := make([]float64, int(integralSize))
	count := make([]uint64, int(integralSize))
	values := make([]float64, 0, len(refs))
	for site := range 4 {
		startX := frame.active.Min.X + ((frame.active.Min.X & 1) ^ (site & 1))
		startY := frame.active.Min.Y + ((frame.active.Min.Y & 1) ^ (site >> 1))
		cols, rows := (frame.active.Max.X-startX+1)/2, (frame.active.Max.Y-startY+1)/2
		stride := cols + 1
		cells := stride * (rows + 1)
		clear(sum[:cells])
		clear(count[:cells])
		for row := range rows {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			var rowSum float64
			var rowCount uint64
			for col := range cols {
				index := (startY+2*row)*width + startX + 2*col
				values = values[:0]
				for i, ref := range refs {
					code := float64(ref.Samples[index])
					cal := calibrations[i]
					if code > float64(frame.maxCode) {
						return nil, fmt.Errorf("%w: flat-field sample exceeds bit depth", ErrInvalidSource)
					}
					if mask != nil && mask[index] {
						continue
					}
					level := (code - cal.black[site]) / cal.rangeBySite[site]
					if level >= 0.02 && level < 1 {
						values = append(values, level)
					}
				}
				if len(values) > 0 {
					slices.Sort(values)
					middle := len(values) / 2
					rowSum += (values[middle] + values[(len(values)-1)/2]) * 0.5
					rowCount++
				}
				i := (row+1)*stride + col + 1
				sum[i] = sum[i-stride] + rowSum
				count[i] = count[i-stride] + rowCount
			}
		}
		valid := count[cells-1]
		if valid*2 < uint64(rows)*uint64(cols) || valid == 0 {
			return nil, fmt.Errorf("%w: too few usable flat-field samples at CFA site %d", ErrMissingCalibration, site)
		}
		target := sum[cells-1] / float64(valid)
		for row := range rows {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			y0, y1 := max(0, row-opts.SmoothingRadius), min(rows, row+opts.SmoothingRadius+1)
			for col := range cols {
				x0, x1 := max(0, col-opts.SmoothingRadius), min(cols, col+opts.SmoothingRadius+1)
				a, b, c, d := y0*stride+x0, y0*stride+x1, y1*stride+x0, y1*stride+x1
				n := count[d] - count[b] - (count[c] - count[a])
				if n == 0 {
					return nil, fmt.Errorf("%w: flat-field window has no usable samples at (%d,%d)",
						ErrMissingCalibration, startX+2*col, startY+2*row)
				}
				local := (sum[d] - sum[b] - sum[c] + sum[a]) / float64(n)
				gain := target / local
				if !finite(gain) || gain < 0.5 || gain > float64(opts.MaxGain) {
					return nil, fmt.Errorf("%w: flat-field correction %.3g outside [0.5, %.3g] at (%d,%d)",
						ErrIncompatibleFlatField, gain, opts.MaxGain, startX+2*col, startY+2*row)
				}
				gains[(startY+2*row)*width+startX+2*col] = float32(gain)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &FlatFieldProfile{
		ID: opts.ID, SessionID: opts.SessionID, Make: meta.Make, Model: meta.Model,
		Width: width, Height: height, Gains: gains,
		CFA:  rawdecode.CFA{Width: 2, Height: 2, Pattern: slices.Clone(first.Info.Sensor.CFA.Pattern)},
		Lens: optics.Lens, FocalLengthMM: optics.FocalLengthMM, Aperture: optics.Aperture,
	}, nil
}

func validateFlatField(field *FlatFieldProfile, src *rawdecode.Result, frame sensorFrame) error {
	if field == nil {
		return nil
	}
	meta := src.Info.Metadata
	if field.Width != frame.bounds.Dx() || field.Height != frame.bounds.Dy() || len(field.Gains) != len(src.Samples) ||
		field.CFA.Width != 2 || field.CFA.Height != 2 || !slices.Equal(field.CFA.Pattern, src.Info.Sensor.CFA.Pattern) ||
		normalizeIdentity(field.Make) == "" || normalizeIdentity(field.Model) == "" ||
		!matchesCamera(meta.Make, meta.Model, field.Make, field.Model) {
		return fmt.Errorf("%w: geometry, CFA or camera does not match", ErrIncompatibleFlatField)
	}
	optics := *field
	if !mergeOptics(&optics, meta) {
		return fmt.Errorf("%w: optical settings do not match", ErrIncompatibleFlatField)
	}
	return nil
}

func mergeOptics(p *FlatFieldProfile, m rawdecode.Metadata) bool {
	if (p.Lens != "" && m.Lens != "" && normalizeIdentity(p.Lens) != normalizeIdentity(m.Lens)) ||
		!compatibleOpticalValue(p.FocalLengthMM, m.FocalLengthMM) ||
		!compatibleOpticalValue(p.Aperture, m.Aperture) {
		return false
	}
	if p.Lens == "" {
		p.Lens = m.Lens
	}
	if p.FocalLengthMM == 0 {
		p.FocalLengthMM = m.FocalLengthMM
	}
	if p.Aperture == 0 {
		p.Aperture = m.Aperture
	}
	return true
}

func compatibleOpticalValue(a, b float64) bool {
	return finite(a) && finite(b) && a >= 0 && b >= 0 &&
		(a == 0 || b == 0 || math.Abs(a-b) <= 1e-3*max(a, b))
}

func opticsKnown(p *FlatFieldProfile, m rawdecode.Metadata) bool {
	return p.Lens != "" && m.Lens != "" && p.FocalLengthMM > 0 && m.FocalLengthMM > 0 &&
		p.Aperture > 0 && m.Aperture > 0
}

func prepareDefects(ctx context.Context, defects *DefectMap, bounds image.Rectangle) ([]bool, error) {
	if defects == nil {
		return nil, nil
	}
	if defects.Width != bounds.Dx() || defects.Height != bounds.Dy() ||
		len(defects.Sites) > bounds.Dx()*bounds.Dy() {
		return nil, fmt.Errorf("%w: defect map geometry or size", ErrInvalidOptions)
	}
	mask := make([]bool, bounds.Dx()*bounds.Dy())
	for i, site := range defects.Sites {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if !site.In(bounds) {
			return nil, fmt.Errorf("%w: defect site %v outside the sensor", ErrInvalidOptions, site)
		}
		index := site.Y*bounds.Dx() + site.X
		if mask[index] {
			return nil, fmt.Errorf("%w: duplicate defect site %v", ErrInvalidOptions, site)
		}
		mask[index] = true
	}
	return mask, nil
}

func correctDefects(ctx context.Context, mosaic []float32, samples []uint16, cal sensorCalibration,
	width int, sampling image.Rectangle, sites []image.Point, mask []bool) (int, error) {
	unrecovered := 0
	for i, p := range sites {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
		}
		if !p.In(sampling) {
			continue
		}
		var neighborhood [24]float32
		n := 0
		for dy := -4; dy <= 4; dy += 2 {
			for dx := -4; dx <= 4; dx += 2 {
				q := p.Add(image.Pt(dx, dy))
				index := q.Y*width + q.X
				if q.In(sampling) && !mask[index] && float64(samples[index]) < cal.white[cfaSite(q.X, q.Y)] {
					neighborhood[n] = mosaic[index]
					n++
				}
			}
		}
		if n == 0 {
			unrecovered++
			continue
		}
		slices.Sort(neighborhood[:n])
		mosaic[p.Y*width+p.X] = neighborhood[n/2]*0.5 + neighborhood[(n-1)/2]*0.5
	}
	return unrecovered, nil
}
