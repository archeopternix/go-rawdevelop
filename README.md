# go-rawdevelop

`rawdevelop` is a pure Go library that converts a decoded Bayer mosaic to opaque 16-bit sRGB (`*image.NRGBA64`, D65). It takes a `*rawdecode.Result` from [go-rawdecode](https://github.com/archeopternix/go-rawdecode). The LX10 and LX15 rendering path has been checked with real RW2 captures.

## Develop an image

Supply a verified camera profile and sensor calibration. Zero options use strict calibration. The decoder leaves the white levels unspecified on the verified LX10 and LX15 files, so they require an explicit `Options.Levels` with the correct saturation codes for the capture.

```go
package main

import (
    "context"
    "errors"
    "image"
    "os"

    "github.com/archeopternix/go-rawdecode"
    "github.com/archeopternix/go-rawdevelop"
)

func develop(ctx context.Context, rw2, profilePath string, white []float64) (*image.NRGBA64, error) {
    f, err := os.Open(profilePath)
    if err != nil {
        return nil, err
    }
    profile, readErr := rawdevelop.ReadMatrixProfile(f)
    if err := errors.Join(readErr, f.Close()); err != nil {
        return nil, err
    }
    profiles, err := rawdevelop.NewProfileSet(profile)
    if err != nil {
        return nil, err
    }
    sensor, err := rawdecode.DecodeFile(ctx, rw2, rawdecode.Options{})
    if err != nil {
        return nil, err
    }
    black := make([]float64, len(sensor.Info.Sensor.BlackLevels))
    for i, level := range sensor.Info.Sensor.BlackLevels {
        black[i] = float64(level)
    }
    return rawdevelop.Develop(ctx, sensor, rawdevelop.Options{
        Profiles: profiles,
        Levels: &rawdevelop.SensorLevels{Black: black, White: white},
    })
}
```

Use `DevelopDetailed` for the effective white-balance gains, transform, crop, orientation, clipping count, and warnings. Defaults use as-shot white balance, Malvar demosaicing, the active sensor area, EXIF orientation, a fixed highlight shoulder, and zero EV. For a slide session, use manual gains or a neutral reference measured from a blank, evenly illuminated diffuser under the same setup. An optional flat-field map corrects spatial shading.

See [camera profiles](docs/camera-profiles.md) for matrix conventions, local profile setup, and validation results. Go 1.27.3 is required. With the pinned decoder already in the module cache, build offline with `GOPROXY=off` and `CGO_ENABLED=0`.
