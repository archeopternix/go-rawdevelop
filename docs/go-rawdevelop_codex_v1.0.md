# go-rawdevelop — Codex implementation specification

Version 1.0 | 2026-12-14 | Standalone RAW development library

## 2. Engineering constraints

Confirm the project license and record provenance and file-level permissions for any additional algorithm or profile data before redistribution. See the camera profile addendum for the LX matrix release gate.

## 6. Ordered processing pipeline

Validate the reconstruction stages on real clipped highlights and fine detail. Compare Malvar and RCD with identical calibration and rendering, and verify that neither uses masked optical-black rows around the active crop. Use samples outside the active rectangle only if upstream supplies a verified usable halo.

## 7. Sensor calibration and white balance

Optional auto WB remains open. If implemented, use a conservative robust estimator that excludes saturated and strongly colored samples, and validate it on deliberately warm scenes and predominantly orange faded slides. Keep as-shot or calibrated session WB as the default. Kelvin/tint and dual-illuminant profiles remain future extensions.

## 8. Demosaicing validation

### 8.2 RCD

Compare the Go implementation with an independently trusted RCD reference on difficult edges, textures and real slides. Inspect zippering, false color, noise, grain, and borders. Measure full-resolution wall time and peak memory for both RCD and Malvar. Change the default only after documenting quality and performance.

### 8.3 AMaZE (optional advanced milestone)

Consider this only after RCD validation and a quality and cost comparison. Verify implementation provenance and file-level licensing before using a reference implementation. Leave its existing unsupported status if deferred.

## 9. Highlight recovery validation

Compare recovery and clipping on genuine partly and fully clipped scenes. Inspect transitions for colored halos and confirm that full clipping and areas without sufficient donors are reported. Check rendered exposure and tone monotonicity on a grayscale ramp.

## 10. Slide digitization calibration

### 10.1 Flat-field validation

Validate a reusable gain map on a separate blank lightbox capture at the same focal length, aperture, camera position, diffuser and light source. Record center-to-edge luminance variation, channel uniformity, gain limits, and noise before and after applying the map. Verify rejection of a mismatched map.

### 10.3 Measured color validation

Measure the neutral error under the scanning light source and inspect actual daylight, artificial-light, and digitized slide captures. If an IT8 target and reference data are available, report median and 95th-percentile Delta E00 and inspect saturated colors. This does not require adding a matrix-fitting or profiling utility.

## 12. Performance and memory

Measure wall-clock and peak memory for each supported algorithm at full LX resolution, including the decoder input and render output. Recheck determinism and concurrent independent calls. If tiling or parallelism is introduced, verify numerical agreement and seams, bound workers, and include algorithm scratch in the memory estimate.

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

## 16. Remaining delivery milestones

1. Obtain a genuine LX9 capture and a pinned decoder revision that can decode its full mosaic.
2. Finish independently referenced RCD, real highlight, neutral, color, and lightbox validation.
3. Record profile provenance and the owner’s decision on redistribution before promoting or bundling the LX profile.
4. Publish the new validation measurements and rerun formatting, build, vet, module verification, and CGO-disabled cross-builds.

## 17. Remaining manual acceptance

- Develop a genuine LX9 capture and compare geometry, sample scaling, levels, CFA, white balance, and rendering with a trusted processor. Verify original sample checksums and metadata stay unchanged.
- Complete RCD, highlight, flat-field, and neutral/color checks above. Record source and setup for every capture and reference. Include an LX10 performance run so both verified encodings are represented.
- Recheck cancellation and working-memory limits under RCD and recovery. No automated test files are authorized.

## 18. References and unresolved items

- [RCD algorithm description](https://github.com/LuisSR/RCD-Demosaicing)
- [LibRaw](https://www.libraw.org/) and [RawSpeed](https://github.com/darktable-org/rawspeed) for independent camera coverage and decoding checks.
- [Camera profile addendum](go-rawdevelop_camera_profiles_codex_v1.1.md) for matrix provenance and release gates.

Wider working spaces, scene-linear output APIs, RAW denoising, dual-illuminant profiles, lens geometry, and GPU acceleration remain outside the current delivery.
