package rawdevelop

import (
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"math"
)

func render(ctx context.Context, mosaic []float32, sensorWidth int, sampling image.Rectangle,
	cfa [4]int, info DevelopmentInfo, saturated, defects []bool) (*image.NRGBA64, uint64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	xyzToRGB := [3][3]float64{
		{3.2404542, -1.5371385, -0.4985314},
		{-0.9692660, 1.8760108, 0.0415560},
		{0.0556434, -0.2040259, 1.0572252},
	}
	color := matrixProduct(xyzToRGB, info.CameraToXYZD65)
	exposure := math.Exp2(info.ExposureEV)
	for r := range color {
		for c := range color[r] {
			color[r][c] *= exposure
		}
	}
	demosaic := func(x, y int) [3]float64 {
		return malvar(mosaic, sensorWidth, sampling, cfa, x, y)
	}
	if info.Demosaic == DemosaicRCD {
		rcd, err := prepareRCD(ctx, mosaic, sensorWidth, sampling, cfa)
		if err != nil {
			return nil, 0, err
		}
		demosaic = rcd.pixel
	}
	recovery := highlightRecovery{mosaic, saturated, defects, sensorWidth, sampling, cfa}
	crop := info.SensorCrop
	w, h := crop.Dx(), crop.Dy()
	outW, outH := w, h
	if info.OrientationApplied >= 5 {
		outW, outH = h, w
	}
	out := image.NewNRGBA64(image.Rect(0, 0, outW, outH))
	var unrecovered uint64
	for y := range h {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		for x := range w {
			sx, sy := crop.Min.X+x, crop.Min.Y+y
			cameraRGB := demosaic(sx, sy)
			if len(saturated) != 0 && info.ClippedSensorSites != 0 {
				var missing bool
				cameraRGB, missing = recovery.recover(sx, sy, cameraRGB)
				if missing {
					unrecovered++
				}
			}
			rgb := matrixVector(color, cameraRGB)
			if !finite(rgb[0]) || !finite(rgb[1]) || !finite(rgb[2]) {
				return nil, 0, fmt.Errorf("%w: color transform at (%d,%d)", ErrNumerical, x, y)
			}
			if info.Tone == ToneShoulder {
				luma := 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
				if luma > 0.75 {
					// Maps the interval [0.75, +Inf) smoothly to [0.75, 1).
					scale := (1 - 0.25/(1+4*(luma-0.75))) / luma
					for i := range rgb {
						rgb[i] *= scale
					}
				}
			}
			ox, oy := orient(x, y, w, h, info.OrientationApplied)
			offset := oy*out.Stride + ox*8
			for c, value := range rgb {
				binary.BigEndian.PutUint16(out.Pix[offset+c*2:], encodeSRGB(value))
			}
			out.Pix[offset+6], out.Pix[offset+7] = 255, 255
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	return out, unrecovered, nil
}

func encodeSRGB(v float64) uint16 {
	v = min(1, max(0, v))
	if v <= 0.0031308 {
		v *= 12.92
	} else {
		v = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return uint16(math.Round(v * 65535))
}

func orient(x, y, w, h int, orientation uint16) (int, int) {
	switch orientation {
	case 2:
		return w - 1 - x, y
	case 3:
		return w - 1 - x, h - 1 - y
	case 4:
		return x, h - 1 - y
	case 5:
		return y, x
	case 6:
		return h - 1 - y, x
	case 7:
		return h - 1 - y, w - 1 - x
	case 8:
		return y, w - 1 - x
	default:
		return x, y
	}
}
