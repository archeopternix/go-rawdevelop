# go-rawdevelop — Codex implementation specification

Version 1.0 | 2026-12-14 | Standalone RAW development library

## 1. Objective

Implement `github.com/archeopternix/go-rawdevelop`, package `rawdevelop`, as a pure Go library that transforms decoded camera sensor samples into a high-quality, fully developed RGB image. The primary use case is digitizing mounted slides with the Panasonic Lumix LX10/LX15/LX9 and subsequently restoring them using `go-photofilters`.

The library consumes the proposed `raw_decode_go` v1.0 API. It does not read or decompress camera file formats itself. Its default output is an opaque `*image.NRGBA64` containing display-encoded sRGB pixels with D65 white point. Ordinary photographic filters operate on that output, not on Bayer samples.

Deliver only the library and documentation. No GUI, CLI, export encoder, AI, file discovery, batch scheduler, or modifications to existing repositories. Do not duplicate general-purpose restoration filters. Do not add automated unit/integration tests without explicit authorization. Manual verification procedures are required below.

## 2. Engineering constraints

- Go 1.27.3 baseline, matching the previously inspected pcdgopng module. Confirm the actual installed toolchain and dependency requirements before implementation.
- Pure Go, CGO_ENABLED=0, no native DLLs, subprocesses, Python, WASM, GPU runtime or external executables required by the library.
- Prefer standard library and concrete types. No reflection, global mutable state, DI frameworks, plugin discovery or speculative abstractions.
- Small, well-named functions; explicit numerical conventions; context cancellation; wrapped errors; no mutation of input.
- Keep mandatory development stages ordered. Algorithm selection is typed, not an arbitrary list of RGB filters.
- Proposed license GPL-2.0-only to match the decoder and pcdgopng. Confirm with owner; review algorithm implementations, papers, camera matrices and calibration data separately. GPL-3-only code cannot simply be copied into this project. Record source and license for every imported algorithm or profile. Do not assume publicly accessible data is redistributable.

## 3. Architecture and responsibilities

```text
RW2 -> raw_decode_go -> *raw.Result (native mosaic + metadata)
                                |
                          go-rawdevelop
                                |
                     *image.NRGBA64 (sRGB/D65)
                                |
                         go-photofilters
                                |
                       pcdgopng export layer

PCD -> pcd_decode_go -> developed RGB -----------------^
```

The PCD branch bypasses RAW development entirely. JPEG, PNG and TIFF decoders also bypass this library unless they provide a genuinely supported camera sensor representation. Never feed an embedded JPEG preview into `Develop` as sensor data.

| Responsibility | Owner |
|---|---|
| Camera container detection, compression, native samples | raw_decode_go |
| Sensor calibration, CFA reconstruction, camera color conversion | go-rawdevelop |
| RAW exposure, RAW highlight recovery, initial rendering | go-rawdevelop |
| Sensor flat-field and sensor defect correction | go-rawdevelop |
| Aging-related cast removal, photographic restoration, creative adjustments | go-photofilters |
| Frame removal, perspective, RGB vignette, sharpening, JPEG artifacts | go-photofilters |
| File output, metadata serialization, UI and batch processing | pcdgopng |

RAW and RGB white balance/exposure can both exist, but they serve different purposes. Do not apply a second automatic white balance by default. Flat-field correction must not be followed by an automatic duplicate vignette correction unless requested.

## 4. Input contract and dependency gate

The existing decoder concept specifies:

```go
// Import: github.com/archeopternix/raw_decode_go (package raw)
type Result struct {
    Info Info
    Samples []uint16
    PreviewJPEG []byte
}
// Info.Sensor contains Width, Height, BitsPerSample, ActiveArea,
// ActiveAreaKnown, CFA, BlackLevels, WhiteLevels, WhiteBalance.
// Info.Metadata contains Make, Model, Orientation, ISO, exposure,
// aperture, focal length, capture time, compression and RAW version.
```

Samples are native, unscaled codes in sensor row-major order. CFA pattern is row-major with phase at absolute sensor coordinate (0,0). Calibration arrays are per CFA position. As-shot gains are green-normalized where known. ActiveArea is half-open and in sensor coordinates. Orientation is EXIF 1..8, or 0 unknown. Missing values are represented explicitly by nil/unknown, not manufactured by the decoder.

The decoder concept is a proposed contract, not verified compiled code. Before coding, inspect its actual repository, pin an available compatible revision, and document any differences. If unavailable, do not claim a completed build or invent a remote module version. Keep implementation blocked on the concrete dependency rather than adding parallel duplicate public sensor types. The v1 contract does not include camera color matrices; this library must supply an explicit or verified built-in camera profile. Do not assume a matrix exists in raw.Result.

Support Bayer 2x2 RGB patterns only initially. Preserve distinct green-site calibration. Reject X-Trans, stacked sensors, multi-plane and already-linear RAW with a typed unsupported-sensor error. These need explicit future contracts.

## 5. Public API

Proposed Go signatures (adapt only when the actual upstream API requires it):

```go
package rawdevelop

import (
    "context"
    "image"
    raw "github.com/archeopternix/raw_decode_go"
)

type DemosaicMethod uint8
const (
    DemosaicDefault DemosaicMethod = iota // highest validated default
    DemosaicMalvar
    DemosaicRCD
    DemosaicAMaZE
)

type WhiteBalanceMode uint8
const (
    WBAsShot WhiteBalanceMode = iota
    WBManual
    WBAuto
    WBNeutralReference
)

type WhiteBalanceOptions struct {
    Mode WhiteBalanceMode
    Gains []float64 // per CFA position; manual mode only
    NeutralRegion image.Rectangle // absolute sensor coordinates
}

type HighlightMode uint8
const (
    HighlightDefault HighlightMode = iota
    HighlightClip
    HighlightRecover
)

type ToneMode uint8
const (
    ToneDefault ToneMode = iota
    ToneLinearClip // no creative curve; sRGB transfer still applied
    ToneShoulder
)

type CropMode uint8
const (
    CropActiveArea CropMode = iota
    CropFullSensor
)

type OrientationMode uint8
const (
    OrientationApply OrientationMode = iota
    OrientationPreserve
)

type CalibrationPolicy uint8
const (
    CalibrationStrict CalibrationPolicy = iota
    CalibrationExplicitFallback
)

type Options struct {
    Demosaic DemosaicMethod
    WhiteBalance WhiteBalanceOptions
    Highlight HighlightMode
    ExposureEV float64
    Tone ToneMode
    Crop CropMode
    Orientation OrientationMode
    Calibration CalibrationPolicy
    Profile *CameraProfile
    Levels *SensorLevels
    FlatField *FlatFieldProfile
    Defects *DefectMap
    MaxPixels uint64
    MaxWorkingBytes uint64
}

type SensorLevels struct {
    Black, White []float64 // per CFA site; explicit override
}

type CameraProfile struct {
    ID, Make, Model string
    // Row-major matrix mapping white-balanced camera RGB to XYZ D65.
    CameraToXYZD65 [9]float64
    Source string
}

type Result struct {
    Image *image.NRGBA64
    Info DevelopmentInfo
    Warnings []string
}

type DevelopmentInfo struct {
    ProfileID string
    Demosaic DemosaicMethod
    WhiteBalanceGains []float64
    ExposureEV float64
    ColorSpace string // always "sRGB" in v1
    WhitePoint string // always "D65" in v1
    SensorCrop image.Rectangle
    OrientationApplied uint16 // 1 when no transform applied
    OriginalOrientation uint16
    HighlightMode HighlightMode
    Tone ToneMode
    FlatFieldID string
    ClippedSensorSites uint64
}

func Develop(ctx context.Context, src *raw.Result, opts Options) (*image.NRGBA64, error)
func DevelopDetailed(ctx context.Context, src *raw.Result, opts Options) (*Result, error)
```

`Develop` delegates to `DevelopDetailed` and returns the image. Applications needing warnings and reproducible export metadata should use `DevelopDetailed`. All outputs are independently owned, with bounds starting at (0,0). Input is read-only and must not be changed concurrently by the caller. No I/O or hidden asynchronous work. Callers may run independent calls concurrently. Options are copied/validated; never mutate slices or profile data supplied by the caller. No silent downgrade of an explicitly requested algorithm.

Zero options: as-shot WB, active crop, orientation applied, strict calibration, verified camera profile, zero EV, a conservative rendering curve and best validated default demosaic. If RCD is not yet validated, document Malvar as the effective default; explicitly requesting unavailable RCD/AMaZE returns ErrUnsupportedAlgorithm. Record effective choices, not merely requested enum values. Default limits: 100 million sensor sites and 768 MiB estimated working memory per call; reject requests exceeding either. Zero means default, not unlimited. Default rendering must not auto-brighten each slide independently.

## 6. Ordered processing pipeline

1. Validate source, dimensions, sample count, CFA, bit depth, crop, options, profiles and allocation budget.
2. Resolve black/white levels, native saturation thresholds and camera profile. Preserve a saturation mask before corrections.
3. Subtract black per CFA site and normalize by white minus black. Use float32 buffers and float64 for reductions/matrix preparation. Clamp negative sensor values to zero for the baseline pipeline, document this choice. Preserve values above 1 temporarily for later rendering; never wrap or quantize early.
4. Correct known defective pixels with robust interpolation from same-color neighbors; distinguish sensor defects from dust or damage on film.
5. Apply optional sensor flat-field gain map in sensor coordinates. Do not alter native saturation mask.
6. Determine white balance from calibrated gains, neutral region or optional robust estimation. Apply in linear camera space at the algorithmically appropriate stage. Implement demosaic with a documented WB convention and propagate gains to RGB exactly once; verify reconstruction is not corrupted by unequal green-site gains.
7. Demosaic using CFA phase at original coordinates. Preserve a halo around active crop where valid sensor samples exist; avoid masked borders in interpolation.
8. Reconstruct clipped channels when requested and feasible using saturation evidence and neighboring valid color ratios. Do not claim recovery when all channels are saturated.
9. Apply camera-to-XYZ D65 matrix and XYZ D65-to-linear-sRGB matrix. Apply exposure multiplier 2^EV in linear light (may be fused with matrix for performance). Retain finite negative/out-of-gamut values until the gamut stage.
10. Render tone curve, handle gamut and clip to [0,1] only at the output boundary. Preserve hue as far as feasible; avoid arbitrary per-channel tone curves. Default curve should be deterministic across a slide series.
11. Encode sRGB transfer, quantize to 16 bit, apply crop and EXIF orientation once, write opaque NRGBA64 with correct Go big-endian channel storage.
12. Return warnings and effective development metadata. Do not emit an RGB image on fatal error or cancellation.

The numerical order of WB and demosaic may depend on the selected algorithm; document its contract. Mandatory sensor normalization and flat-field precede demosaic. Color matrix precedes output transfer. Any algorithm-specific departure from the ordering must be justified and validated.

## 7. Sensor calibration and white balance

Resolve levels in order: explicit Options.Levels, validated decoder metadata, documented camera profile calibration if added later. Strict mode fails when mandatory calibration is absent. Explicit fallback mode may use zero black and native bit-depth maximum white only when the caller consciously selects it; emit warnings. Do not silently use the fallback for known Panasonic cameras. Reject white <= black, NaN/Inf, inconsistent lengths and values outside the supported code domain.

For pixel (x,y), index `(y%2)*2+x%2` into CFA arrays. Compute `(sample-black)/(white-black)`. Keep original saturation flag using native white threshold. Saturation is not inferred from white-balanced RGB.

WB modes:

- As-shot: use decoder-provided positive finite gains, normalized to mean of the two green gains. Missing values are strict error or explicitly authorized neutral fallback with warning.
- Manual: positive finite per-site gains, same normalization; reject extreme gains outside documented safe bounds (suggest 0.125..8 after normalization).
- Neutral reference: robust median or trimmed mean over valid unsaturated samples in a selected neutral sensor region; require adequate samples of every CFA site. Ignore masked borders and near-black values.
- Auto: optional conservative gray-world/gray-edge method with robust exclusion of saturation and strong colors. Document limitations for predominantly orange faded slides; default remains as-shot or calibrated session WB. Never treat a desired warm scene as a guaranteed cast.

Kelvin/tint UI controls are not v1 requirements. A physically meaningful temperature conversion needs illuminant-dependent camera calibration; do not map arbitrary Kelvin directly to RGB multipliers. Future dual-illuminant profiles must define interpolation and chromatic adaptation.

## 8. Demosaicing implementation plan

### 8.1 Malvar-He-Cutler (mandatory baseline)

Implement independently from published 5x5 linear interpolation kernels. Explicitly handle all four Bayer phases and distinguish green on red and blue rows. Preserve measured samples in their own channel. Use mirrored/phase-correct boundary access with documented behavior for very small images; reject impossible geometry. Avoid zero-padding dark borders. Record algorithm source: Malvar, He and Cutler, High-Quality Linear Interpolation for Demosaicing of Bayer-Patterned Color Images (2004). Verify kernel coefficients from the original publication before implementation.

### 8.2 RCD (preferred production-quality milestone)

Implement ratio-corrected directional interpolation with robust denominators, edge discrimination, green reconstruction, red/blue reconstruction and artifact control. Define numerical floors, border halo and tile behavior. Preserve fine detail and avoid zippering and false colors at high-contrast slide edges. Validate against an independently trusted reference, including difficult patterns. Do not label an approximate generic directional interpolator RCD. Use compatible sources or independently derive the method from documented facts; record provenance.

### 8.3 AMaZE (optional advanced milestone)

Implement only after RCD has been validated and the cost/quality benefit is established. AMaZE includes advanced directional and aliasing-aware interpolation, not just a larger convolution kernel. Review reference licensing before implementation; do not port GPL-incompatible code. If not feasible within scope, leave explicit unsupported status, not a misleading placeholder.

| Method | Delivery | Use |
|---|---|---|
| Malvar-He-Cutler | Required | Baseline, quick development |
| RCD | Target for quality release | Default after validation |
| AMaZE | Optional extension | Difficult fine detail |

Avoid a public algorithm plugin interface until a real extension requires it. A switch on the enum is sufficient. Keep methods in separate files with shared small CFA helpers. No bilinear production default. Preview resizing, if later requested, belongs to the consumer or an explicit preview API; do not downsample sensor data silently.

## 9. Highlight recovery and color management

Highlight recovery is an estimation, not retrieval of lost information. Preserve pre-WB native saturation information. First provide safe clipping mode; implement conservative channel reconstruction only when unsaturated channels and valid neighborhood ratios exist. Bound recovered values and blend near transitions to avoid colored halos. Report clipped native site count; full clipping remains unrecoverable. Do not claim exact highlight recovery from clipped raw samples.

Use a verified matrix with documented direction and white-balance convention. The public matrix maps white-balanced camera RGB to XYZ D65. A DNG ColorMatrix or a dcraw/LibRaw camera matrix is not automatically equivalent: derive/invert/normalize and chromatically adapt it correctly before registration. A matrix labeled XYZ-to-camera must not be used in reverse without inversion. Check determinant, finite coefficients and neutral response. Camera profile lookup should normalize only documented model aliases and reject unknown cameras rather than use identity RGB. LX10/LX15/LX9 equivalence needs evidence. Store immutable built-in profile data and return copies. Explicit calibrated profiles override built-in profiles. Do not invent coefficients if no licensed, validated data exists.

Use standard linear sRGB conversion from XYZ D65 (normalized Y=1), with documented coefficient precision. Apply IEC 61966-2-1 sRGB transfer: for linear L <= 0.0031308, 12.92*L; otherwise 1.055*L^(1/2.4)-0.055. Clamp after gamut handling and round to nearest uint16. Alpha is 65535. NRGBA64 is non-premultiplied; with opaque pixels premultiplication is irrelevant. `image.Image` itself carries no ICC or color-space metadata; guarantee sRGB through API contract and DevelopmentInfo, and let the exporter mark it.

Tone rendering: provide deterministic linear clipping and a monotonic luminance-based shoulder mode with documented parameters and behavior. Preserve neutrals, avoid divide-by-zero near black, avoid local contrast enhancement in v1. Do not conflate gamma encoding with tone mapping. Document the effective default curve with numerical examples. A fixed session exposure is preferred for archival slide scanning; avoid aggressive automatic black/white points that erase original density differences. RGB creative curves and restoration belong to go-photofilters.

## 10. Slide digitization calibration

### 10.1 Flat-field profile

The lightbox and camera lens may introduce spatial nonuniformity. Build a reusable sensor-space gain map from one or preferably multiple RAW captures of an evenly illuminated blank field without a slide, at the same focal length, aperture, camera position, diffuser and light source. Avoid clipping, dark corners and exposure changes. Black-correct before computing gains. Normalize each CFA site class separately to avoid inadvertently changing white balance. Average captures robustly, smooth per-site planes to suppress sensor noise, and mask defective/saturated sites. Limit gain to a documented range (initial suggestion 0.5..3); flag severe unevenness rather than amplifying noise uncontrollably.

```go
type FlatFieldProfile struct {
    ID, Make, Model string
    Width, Height int
    CFA raw.CFA
    Gains []float32 // sensor row-major; same geometry as source
    Lens string
    FocalLengthMM, Aperture float64
    SessionID string
}

type FlatFieldOptions struct {
    ID, SessionID string
    MaxGain float32
    SmoothingRadius int // in same-color plane coordinates
    Levels *SensorLevels
}

func BuildFlatField(ctx context.Context, refs []*raw.Result,
    opts FlatFieldOptions) (*FlatFieldProfile, error)
```

Validate exact geometry and CFA; compare make/model and known lens settings. Reject incompatible captures or maps rather than stretch them. Unknown optical metadata is warning or a documented strict policy. Reference exposures may differ from slide exposure if sensor response remains linear and light setup unchanged; black levels must remain valid. Store profiles in memory; no mandated serialization dependency. Consumer may serialize versioned profiles separately. BuildFlatField must also observe explicit memory/pixel limits (use safe defaults in v1 or add typed limits to its options). Never mutate references.

### 10.2 Defect map

```go
type DefectMap struct {
    Width, Height int
    Sites []image.Point // absolute sensor coordinates
}
```

Optional explicit defect correction interpolates from valid same-color neighbors, excludes other known defects, and reports unrecoverable clusters. Automatic dark-frame calibration is a future extension; do not use destructive generic median filtering as a substitute for a calibrated defect map. Film dust remains an RGB restoration problem.

### 10.3 Color calibration

Allow callers to supply a verified camera-to-XYZ D65 profile derived from an IT8 transparency target or a measured neutral reference under the scanning light source. A neutral reference sets WB, not a full color matrix. IT8 matrix-fitting utility, patch detection, reference-file parsing, ICC generation and LUT profiling are outside the first release. Document how external calibration tools can supply a compatible matrix, including the WB convention and illuminant. Do not assume a generic daylight profile fully corrects a narrow-spectrum LED or aged film.

## 11. Crop and orientation

Use full sensor coordinates for CFA, calibration and defect correction. Respect ActiveAreaKnown; if unknown, use full bounds with warning. Validate active rectangle and nonempty output. Do not interpret masked optical black rows as usable image pixels. Full-sensor mode is a diagnostic option and may include dark masked borders; document behavior. For default active crop, interpolate using valid active neighbors and only verified usable halo samples outside it. Correct EXIF 1..8, including mirrored orientations. Orientation 0 means unknown: retain geometry and warn. Output starts at (0,0). Preserve original orientation metadata separately and set exported orientation to normal if transformed. No automatic slide-frame detection, lens geometry or perspective correction here. Those belong to the RGB filter layer.

## 12. Performance and memory

A 20 MP mosaic occupies 40 MB in raw.Result; one float32 plane is 80 MB; three float32 RGB planes are 240 MB; NRGBA64 output is 160 MB; saturation mask is 20 MB if byte-per-site. A simple full-frame pipeline therefore needs roughly 540 MB including source and one mosaic plane before algorithm scratch, flat-field maps or references. Measure actual peak memory. Do not allocate redundant full-frame copies by default.

Account for live allocations before processing: normalized mosaic, masks, algorithm scratch, output and optional calibration. MaxWorkingBytes covers allocations performed by the call, excluding already-owned inputs; document estimated caller-side total. Use checked arithmetic and reject over-budget work. Prefer row or tile scratch with sufficient algorithm halo. Avoid seams: tiled results must match full-frame reference within documented numeric tolerance; do not tile algorithms with unbounded dependencies without a correct strategy. Fuse color transform, tone, transfer and output quantization where safe. Keep source samples read-only. Do not retain source or scratch after return.

Initially use sequential deterministic loops; caller handles batch concurrency. Parallelize independent row/tile work only after profiling, with bounded workers and no oversubscription. No unbounded goroutine per row. Check context at entry, each row/tile and stage boundary. Cooperative cancellation cannot interrupt arbitrary library operations instantly. No background processing or goroutine leaks. Avoid unsafe and architecture-specific optimizations until proven necessary. Future SIMD may use a separate optional implementation with identical numerical behavior.

## 13. Error model

Expose sentinel errors suitable for errors.Is: ErrInvalidSource, ErrInvalidOptions, ErrUnsupportedSensor, ErrUnsupportedAlgorithm, ErrMissingCalibration, ErrInvalidProfile, ErrIncompatibleFlatField, ErrLimit, ErrNumerical. Wrap with stage and diagnostic context. Preserve context.Canceled and DeadlineExceeded. Invalid input must not panic. Reject nonfinite metadata/options and impossible image dimensions before allocation. Detect nonfinite computed pixels; do not silently publish corrupted output. Warning examples: unknown orientation, unknown active crop, authorized calibration fallback, missing optional optical metadata, unrecoverable highlight clipping. No partial output on fatal error.

## 14. Repository layout

```text
go-rawdevelop/
  go.mod
  LICENSE
  NOTICE
  README.md
  AGENTS.md
  develop.go
  options.go
  validate.go
  calibration.go
  whitebalance.go
  flatfield.go
  defects.go
  highlight.go
  color.go
  tone.go
  output.go
  errors.go
  internal/demosaic/
    cfa.go
    malvar.go
    rcd.go       # when implemented
    amaze.go     # optional
  docs/
    algorithms.md
    camera-profiles.md
    calibration.md
    validation.md
    integration.md
```

Avoid package proliferation; split internal packages only where it reduces complexity. Internal demosaic functions accept validated dimensions, phase and buffers, not the external raw.Result. Root owns orchestration. Keep profile registry private and immutable. No exported interface or generic pipeline framework required.

## 15. pcdgopng integration (future phase, no changes now)

Based on the GitHub inspection performed for raw_decode_go v1.0 on 2026-12-14, the current consumer boundary is `internal/convert/convert.go`:

```go
func Decode(ctx context.Context, source string, cfg Options) (*pcd.Result, error)
```

It calls pcd.DecodeFile with resolution, depth, strictness, sRGB and D65 options and checks concrete image type. RAW development must occur inside a new format-dispatch branch before returning a neutral result. Do not fabricate `pcd.Result` or PCD resolution for RW2. Proposed future call:

```go
sensor, err := raw.DecodeFile(ctx, source, raw.Options{})
if err != nil { return nil, err }
developed, err := rawdevelop.DevelopDetailed(ctx, sensor, cfg.RAWDevelopment)
if err != nil { return nil, err }
// Map developed.Image and metadata into consumer-owned DecodedImage.
// Do not retain sensor.Samples after development.
```

The consumer should expose a format-neutral DecodedImage containing image.Image, output depth, source format, optional PCD-specific metadata and optional RAW metadata/development info. Keep decoder/developer independent from pcdgopng and go-photofilters. The common output is developed sRGB/D65, 16-bit by default. The existing `OutputImage` converts NRGBA64 to NRGBA for 8-bit export; use it after RGB filters, not before. Preserve PCD behavior and IPE handling.

| Existing file / function | Later integration |
|---|---|
| internal/convert/convert.go: Decode, SaveEdited, writeJob | Dispatch, neutral result, validation and metadata |
| internal/convert/batch.go: Options, Process | RAW options and memory-aware concurrency |
| internal/convert/discovery.go: Discover, isPCD | Mixed input recognition; retain PCD-specific disc behavior |
| internal/convert/metadata.go: writeJSONMetadata | Versioned format-aware metadata; preserve PCD compatibility |
| internal/convert/png.go: encodePNG, pngTextEntries | Accept neutral metadata; retain correct sRGB marking |
| cmd/cli/main.go: printInfo, parseFlags | RAW metadata probing and optional development settings |
| cmd/pcdgui/editor.go: loadEditorSource | Later RAW development before filter preview; no GUI now |

Do not change current application in this delivery. Recheck actual main branch and go-photofilters API before implementing consumer integration. No dependency from go-rawdevelop to PCD or RGB filter packages. Keep original RW2 archival file, and record profile ID, algorithm, options and warnings in the future sidecar for reproducibility.

## 16. Delivery milestones

1. Inspect upstream decoder and pin actual compatible version. Resolve licensing and obtain authentic LX-family RAW samples plus calibration references. Document available metadata and missing data. No claim of support before this gate.
2. Implement public contract, validation, limits, level calibration, WB and deterministic error behavior.
3. Implement Malvar baseline, camera matrix, tone, sRGB conversion, crop/orientation and NRGBA64 output. Provide detailed metadata.
4. Validate on real LX10/LX15/LX9 files and neutral/color reference. Establish a trusted camera profile or require explicit profile until available.
5. Implement flat-field builder and application, defect correction, optional highlight reconstruction; validate against representative lightbox captures.
6. Implement and validate RCD. Change default only once quality and performance are documented. AMaZE is optional later, with explicit support status.
7. Document integration, performance, limitations, profile provenance and algorithm availability. Run gofmt, go build ./..., go vet ./..., go mod verify and CGO-disabled cross-builds for Windows amd64, Linux amd64 and macOS arm64 where toolchain supports them. No automated test files unless authorized. Do not claim a command passed without running it.

## 17. Manual acceptance criteria

- Genuine LX-family mosaic is developed into full active-area RGB; verify geometry, CFA phase, orientation and channel ordering against a trusted developer configured comparably. Compare linear intermediates when possible, not only visually different tone curves.
- Native calibration metadata and original sample checksum remain unchanged. Output is opaque 16-bit sRGB, with exact quantization and transfer checks on known synthetic values.
- Neutral reference produces approximately neutral output after camera profile; document measured error and illumination. Compare IT8 target patch errors when available (report median and 95th percentile Delta E00; no fabricated target threshold). Inspect saturated reds, greens and blues.
- Inspect fine detail, diagonal edges, slide grain, moire, false color, zippering and border artifacts at 100% or greater. Compare Malvar and RCD with identical downstream rendering. Record actual method and sample provenance.
- Highlight recovery avoids obvious colored halos; fully clipped areas are reported as unrecoverable. Exposure and tone behave monotonically across a grayscale ramp.
- Flat-field calibration reduces measured spatial luminance variation on a separate validation capture; report before/after center-to-edge variation and channel uniformity, gain limits and noise changes. Confirm mismatched map is rejected.
- Verify all eight EXIF orientations, four CFA phases, odd active crop offsets, missing calibration, malformed input, memory-limit rejection and cancellation. These are manual acceptance tasks, not authorization to create unit or integration test files.
- Record wall-clock time and peak memory for full LX10 resolution with each available algorithm; check determinism and concurrent independent calls. Do not publish invented performance numbers.
- No UI, file writes, export code, external runtime or PCD-specific dependency in the library. Existing repositories remain unchanged.

## 18. References and unresolved items

Engineering references to consult and verify before coding (not a claim that code or licensing has been reviewed for this document):

- Existing raw_decode_go Codex specification v1.0 (2026-12-14), sections 3 and 7: upstream API and integration seam.
- https://github.com/archeopternix/pcdgopng — existing conversion boundary, previously inspected main branch.
- https://github.com/archeopternix/go-photofilters — downstream RGB filters; verify current API only when integrating.
- Malvar, He, Cutler (2004), High-Quality Linear Interpolation for Demosaicing of Bayer-Patterned Color Images.
- https://github.com/RawTherapee/RawTherapee and https://github.com/darktable-org/darktable — algorithm and camera-profile research; verify exact file licenses and do not copy incompatible implementations.
- https://www.libraw.org/ and https://github.com/darktable-org/rawspeed — reference decoding and camera support; validate profile conventions independently.
- IEC 61966-2-1 sRGB specification; CIE XYZ and D65 conventions; Adobe DNG specification for camera matrix semantics when applicable.

Open gates: actual upstream decoder implementation and pinned revision; authentic LX-family RAW samples; verified camera matrix with compatible licensing; RCD/AMaZE implementation provenance; measured performance and image quality. This specification chooses a conservative fixed sRGB output and strict calibration by default. Wider working color spaces, scene-linear output APIs, RAW-specific denoising, dual-illuminant profiles, lens geometry and GPU acceleration remain future extensions, not promised v1 functionality.
