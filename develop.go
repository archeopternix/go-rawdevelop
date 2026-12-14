// Package rawdevelop develops native 2×2 Bayer mosaics from go-rawdecode
// into opaque, display-encoded 16-bit sRGB at D65.
//
// The caller supplies a matching camera profile and any calibration missing
// from the decoder. Development uses sensor coordinates for CFA phase,
// calibration, and cropping. It applies orientation once and returns an
// independently owned image with zero-based bounds.
//
// The package performs no file I/O during development. Inputs and option data
// are read-only and must remain stable for the duration of a call. Independent
// calls can run concurrently and share a ProfileSet. Development and
// flat-field construction check context cancellation during processing.
package rawdevelop

import (
	"context"
	"fmt"
	"image"
	"math"

	"github.com/archeopternix/go-rawdecode"
)

// Develop converts a decoded Bayer raster to opaque, display-encoded sRGB.
func Develop(ctx context.Context, src *rawdecode.Result, opts Options) (*image.NRGBA64, error) {
	result, err := DevelopDetailed(ctx, src, opts)
	if err != nil {
		return nil, err
	}
	return result.Image, nil
}

// DevelopDetailed develops a RAW mosaic and reports effective settings and warnings.
// Use errors.Is with ErrInvalidSource, ErrMissingCalibration, and the other
// package errors. A fatal error or cancellation returns a nil result.
func DevelopDetailed(ctx context.Context, src *rawdecode.Result, opts Options) (*Result, error) {
	if ctx == nil {
		return nil, fmt.Errorf("%w: nil context", ErrInvalidOptions)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	frame, err := inspectSensor(src, opts.MaxPixels)
	if err != nil {
		return nil, err
	}
	if err := checkOptions(opts, frame.active); err != nil {
		return nil, err
	}
	crop, sampling := frame.active, frame.active
	if opts.Crop == CropFullSensor {
		crop, sampling = frame.bounds, frame.bounds
	}
	meta := src.Info.Metadata
	if meta.Orientation > 8 {
		return nil, fmt.Errorf("%w: EXIF orientation %d", ErrInvalidSource, meta.Orientation)
	}
	info := DevelopmentInfo{
		Demosaic: opts.Demosaic, HighlightMode: opts.Highlight, Tone: opts.Tone,
		ExposureEV: opts.ExposureEV, ColorSpace: "sRGB", WhitePoint: "D65",
		SensorCrop: crop, OrientationApplied: 1, OriginalOrientation: meta.Orientation,
	}
	if info.Demosaic == DemosaicDefault {
		info.Demosaic = DemosaicMalvar
	}
	if info.HighlightMode == HighlightDefault {
		info.HighlightMode = HighlightClip
	}
	if info.Tone == ToneDefault {
		info.Tone = ToneShoulder
	}
	if opts.Orientation == OrientationApply && meta.Orientation != 0 {
		info.OrientationApplied = meta.Orientation
	}
	var warnings []string
	if !src.Info.Sensor.ActiveAreaKnown && opts.Crop == CropActiveArea {
		warnings = append(warnings, "active area unknown; using full sensor")
	}
	if opts.Orientation == OrientationApply && meta.Orientation == 0 {
		warnings = append(warnings, "EXIF orientation unknown")
	}
	profile, err := selectProfile(opts, meta, &info)
	if err != nil {
		return nil, err
	}
	calibration, fallback, err := resolveLevels(src.Info.Sensor, frame.maxCode, opts.Levels, opts.Calibration == CalibrationExplicitFallback)
	if err != nil {
		return nil, err
	}
	if fallback {
		warnings = append(warnings, "using authorized fallback for missing sensor levels")
	}
	if err := checkWorkingBytes(len(src.Samples), crop, opts); err != nil {
		return nil, err
	}
	var gains [4]float64
	prepareColor := func(mosaic []float32) error {
		applied, rgb, fallback, err := resolveGains(ctx, mosaic, src, frame, calibration, opts, profile != nil)
		if err != nil {
			return err
		}
		gains = applied
		if fallback {
			warnings = append(warnings, "using authorized unity gains for missing as-shot white balance")
		}
		if profile != nil {
			matrix, adapted, err := adaptMatrix(*profile, rgb)
			if err != nil {
				return err
			}
			// Demosaicing interpolates the balanced mosaic. Express the matrix in
			// that basis by removing those gains before the XYZ transform.
			for r := range matrix {
				for c := range matrix[r] {
					matrix[r][c] /= rgb[c]
				}
			}
			info.CameraToXYZD65 = matrix
			info.MatrixConvention = "white-balanced camera RGB to XYZ D65; adapted XYZ_to_camera_RGB profile"
			if adapted {
				warnings = append(warnings, "chromatic adaptation of a single-illuminant D65 profile is approximate")
			}
		}
		info.WhiteBalanceGains = append([]float64(nil), gains[:]...)
		return nil
	}
	if opts.WhiteBalance.Mode != WBNeutralReference {
		if err := prepareColor(nil); err != nil {
			return nil, err
		}
	}
	if err := validateFlatField(opts.FlatField, src, frame); err != nil {
		return nil, err
	}
	mask, err := prepareDefects(ctx, opts.Defects, frame.bounds)
	if err != nil {
		return nil, err
	}
	var saturated []bool
	if info.HighlightMode == HighlightRecover {
		saturated = make([]bool, len(src.Samples))
	}
	mosaic, clipped, err := normalizeMosaic(ctx, src.Samples, frame, crop, calibration, profile != nil, saturated)
	if err != nil {
		return nil, err
	}
	info.ClippedSensorSites = clipped
	if opts.Defects != nil {
		unrecovered, err := correctDefects(ctx, mosaic, src.Samples, calibration, frame.bounds.Dx(), sampling, opts.Defects.Sites, mask)
		if err != nil {
			return nil, err
		}
		if unrecovered > 0 {
			warnings = append(warnings, fmt.Sprintf("%d defective sites lack valid same-color neighbors", unrecovered))
		}
	}
	if field := opts.FlatField; field != nil {
		info.FlatFieldID = field.ID
		if !opticsKnown(field, meta) {
			warnings = append(warnings, "flat-field optical metadata is incomplete")
		}
	}
	width := frame.bounds.Dx()
	if opts.FlatField != nil {
		for y := range frame.bounds.Dy() {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for x := range width {
				i := y*width + x
				gain := opts.FlatField.Gains[i]
				if gain < 0.5 || gain > 3 || !finite(float64(gain)) {
					return nil, fmt.Errorf("%w: gain out of range at (%d,%d)", ErrIncompatibleFlatField, x, y)
				}
				mosaic[i] *= gain
			}
		}
	}
	if opts.WhiteBalance.Mode == WBNeutralReference {
		if err := prepareColor(mosaic); err != nil {
			return nil, err
		}
	}
	for y := sampling.Min.Y; y < sampling.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for x := sampling.Min.X; x < sampling.Max.X; x++ {
			i := y*width + x
			v := float64(mosaic[i]) * gains[cfaSite(x, y)]
			if !finite(v) || v > math.MaxFloat32 {
				return nil, fmt.Errorf("%w: corrected sample at (%d,%d)", ErrNumerical, x, y)
			}
			mosaic[i] = float32(v)
		}
	}
	img, unrecovered, err := render(ctx, mosaic, width, sampling, frame.pattern, info, saturated, mask)
	if err != nil {
		return nil, err
	}
	if unrecovered > 0 {
		warnings = append(warnings, fmt.Sprintf("%d output pixels have highlight clipping without sufficient recovery data", unrecovered))
	}
	return &Result{Image: img, Info: info, Warnings: warnings}, nil
}

func checkOptions(opts Options, active image.Rectangle) error {
	wb := opts.WhiteBalance
	if opts.Demosaic > DemosaicAMaZE || opts.Highlight > HighlightRecover || opts.Tone > ToneShoulder ||
		opts.Crop > CropFullSensor || opts.Orientation > OrientationPreserve ||
		opts.Calibration > CalibrationExplicitFallback || wb.Mode > WBNeutralReference ||
		!finite(opts.ExposureEV) || opts.ExposureEV < -32 || opts.ExposureEV > 32 {
		return fmt.Errorf("%w: enum value or exposure outside the supported range", ErrInvalidOptions)
	}
	if opts.Demosaic == DemosaicAMaZE || wb.Mode == WBAuto {
		return fmt.Errorf("%w: demosaic %d, highlight %d, white balance %d", ErrUnsupportedAlgorithm, opts.Demosaic, opts.Highlight, wb.Mode)
	}
	if (wb.Mode == WBManual && len(wb.Gains) != 4) || (wb.Mode != WBManual && len(wb.Gains) != 0) {
		return fmt.Errorf("%w: four CFA gains are accepted only in manual mode", ErrInvalidOptions)
	}
	if wb.Mode == WBNeutralReference && (wb.NeutralRegion.Empty() || !wb.NeutralRegion.In(active)) {
		return fmt.Errorf("%w: neutral region must be within the active sensor", ErrInvalidOptions)
	}
	return nil
}

func checkWorkingBytes(sites int, crop image.Rectangle, opts Options) error {
	limit := opts.MaxWorkingBytes
	maxInt := uint64(^uint(0) >> 1)
	if limit == 0 {
		limit = defaultMaxWorkingBytes
	}
	limit = min(limit, maxInt)
	fixed := uint64(0)
	if opts.WhiteBalance.Mode == WBNeutralReference {
		fixed = neutralHistogramBytes
	}
	perSite := uint64(4)
	if opts.Defects != nil {
		perSite++
	}
	if opts.Highlight == HighlightRecover {
		perSite++
	}
	if opts.Demosaic == DemosaicRCD {
		perSite += 8 // Green and opposite-color reconstruction planes.
	}
	n := uint64(sites)
	out := uint64(crop.Dx()) * uint64(crop.Dy())
	if fixed > limit || n > (limit-fixed)/perSite ||
		out > (limit-fixed-perSite*n)/8 {
		return fmt.Errorf("%w: mosaic and output exceed %d working bytes", ErrLimit, limit)
	}
	return nil
}

func normalizeMosaic(ctx context.Context, samples []uint16, frame sensorFrame, crop image.Rectangle,
	cal sensorCalibration, native bool, saturated []bool) ([]float32, uint64, error) {
	denominator := cal.rangeBySite
	if native {
		// One shared divisor preserves the native-code camera RGB basis.
		// Site-specific thresholds still determine saturation.
		span := max(denominator[0], denominator[1], denominator[2], denominator[3])
		denominator = [4]float64{span, span, span, span}
	}
	mosaic := make([]float32, len(samples))
	var clipped uint64
	width := frame.bounds.Dx()
	for y := range frame.bounds.Dy() {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		inCropRow := y >= crop.Min.Y && y < crop.Max.Y
		for x, sample := range samples[y*width : (y+1)*width] {
			if sample > frame.maxCode {
				return nil, 0, fmt.Errorf("%w: sample exceeds bit depth at (%d,%d)", ErrInvalidSource, x, y)
			}
			site, code := cfaSite(x, y), float64(sample)
			value := max(0, code-cal.black[site]) / denominator[site]
			if value > math.MaxFloat32 || !finite(value) {
				return nil, 0, fmt.Errorf("%w: black correction at (%d,%d)", ErrNumerical, x, y)
			}
			mosaic[y*width+x] = float32(value)
			if code >= cal.white[site] {
				if saturated != nil {
					saturated[y*width+x] = true
				}
				if inCropRow && x >= crop.Min.X && x < crop.Max.X {
					clipped++
				}
			}
		}
	}
	return mosaic, clipped, nil
}
