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

Use `DevelopDetailed` for the effective white-balance gains, transform, crop, orientation, clipping count, and warnings. The output has zero-based bounds, opaque alpha, and display-encoded sRGB samples. Use the reported color space and white point when marking an exported image. Cancellation or a fatal error returns no image.

| Setting | Default | Other supported choices |
|---|---|---|
| Demosaicing | Malvar | RCD, with higher runtime and memory use on the LX10 and LX15 validation captures |
| White balance | As shot | Manual CFA gains, neutral sensor region |
| Highlights | Clip | Local recovery when native saturation and neighboring color ratios permit it |
| Exposure and tone | 0 EV, fixed luminance shoulder | Fixed exposure and linear clipping |
| Geometry | Active area, EXIF orientation applied | Full sensor for diagnostics, orientation preserved |
| Limits | 100 million sensor sites, 768 MiB estimated working allocations | Caller-supplied limits |

`HighlightRecover` estimates missing color before the camera matrix. Clipping without usable recovery data produces a warning. `DemosaicAMaZE` and `WBAuto` return `ErrUnsupportedAlgorithm`. The working-memory estimate includes the output and excludes caller-owned input. Code can check errors with `errors.Is`.

## Develop a slide session

Photograph an evenly illuminated blank diffuser under the same optics, aperture, focal length, and light source. Choose a neutral region within the active sensor area and avoid clipping or near-black values. Measure gains once and reuse them at a fixed exposure for the session:

```go
// reference and slide are decoded RAW captures. opts has the matching
// profile and any required levels for the reference capture.
opts.WhiteBalance = rawdevelop.WhiteBalanceOptions{
    Mode: rawdevelop.WBNeutralReference,
    NeutralRegion: neutralRegion,
}
referenceResult, err := rawdevelop.DevelopDetailed(ctx, reference, opts)
if err != nil {
    return nil, err
}
opts.WhiteBalance = rawdevelop.WhiteBalanceOptions{
    Mode: rawdevelop.WBManual,
    Gains: referenceResult.Info.WhiteBalanceGains,
}
// Set opts.Levels for the slide capture if its calibration differs.
return rawdevelop.Develop(ctx, slide, opts)
```

For spatial shading, build a `FlatFieldProfile` from one or more blank diffuser captures with matching sensor geometry and optics. Use `BuildFlatFieldWithDefects` to exclude known bad sites from the reference measurements. Supply the resulting profile as `Options.FlatField` and the defect map as `Options.Defects`. Set the flat field before measuring reference gains if you will use it for the session. Apply film restoration and export in the consuming application.

See [camera profiles](docs/camera-profiles.md) for matrix conventions, local profile setup, and validation results. Go 1.27.3 is required. With the pinned decoder already in the module cache, build offline with `GOPROXY=off` and `CGO_ENABLED=0`.

## Import a camera profile

Use `ImportRawTherapeeMatrices` with a local RawTherapee `camconst.json`, its source revision, and the camera names whose D65 matrices you have verified. The returned profiles can be loaded together with `NewProfileSet` or saved individually as native JSON. Full RAW development also requires Bayer decoding for that camera in `go-rawdecode`. [Importer example and validation](docs/camera-profiles.md#import-a-rawtherapee-matrix)

## License

go-rawdevelop is licensed under GNU GPL version 2 only (`GPL-2.0-only`). See the [license text](LICENSE) and [algorithm, profile, and fixture provenance](docs/camera-profiles.md#provenance).
