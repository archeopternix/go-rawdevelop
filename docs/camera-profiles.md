# Camera profiles

Load a user-supplied schema 1 JSON file with `ReadMatrixProfile`. For repeated development, build a `ProfileSet` once and share it across calls. The set matches exact normalized make and model aliases. An explicit `Options.MatrixProfile` or `Options.Profile` takes precedence and must match the camera identity. Supplying both explicit types is an error. When lookup fails, development returns `ErrMissingCalibration`.

The loader accepts one UTF-8 JSON object up to 64 KiB. It requires `schema_version` 1, `profile_type` of `matrix`, `calibration_illuminant` of `D65`, and `matrix_direction` of `XYZ_to_camera_RGB`. Provide `id`, `manufacturer`, `models`, a row-major three-by-three `color_matrix`, and a `source` object with `project`, `file`, `origin`, and `url`. Use `revision` and `sha256` for upstream provenance when available. The loader rejects duplicate fields and aliases, malformed or trailing content, and singular or ill-conditioned matrices. Model strings are limited to 256 bytes. Matching folds case, normalizes whitespace and NUL padding, and accepts a model prefixed with its make. Lookup returns a copy.

## Panasonic LX family

An LX family profile can declare Panasonic DMC-LX9, DMC-LX10, and DMC-LX15 as aliases. The pinned decoder supports full sensor decode for verified LX10 and LX15 encodings and can recognize LX9 files and read their metadata. [Decoder coverage](https://github.com/archeopternix/go-rawdecode/blob/3ead195df611ba34fcbf4131070c8401e2fa0888/docs/rw2-format.md)

Supply a local profile file to the README example. If you have the previously supplied LX JSON, you can keep it at the ignored path `docs/panasonic-lx10-d65.local.json`. To prepare your own profile from the versioned LX-family entry, divide its nine `dcraw_matrix` integers by 10,000 and arrange them as three consecutive rows. Record the source revision and exact source file digest in `source`. RawTherapee 5.9-1 attributes this D65 matrix to Adobe DNG Converter 9.8. The project keeps the matrix file out of current distributed sources and binaries pending a rights decision. Use the decoder's black levels and caller-supplied white thresholds verified for the capture's ISO and RAW mode. [Versioned RawTherapee camera constants](https://sources.debian.org/src/rawtherapee/5.9-1/rtengine/camconst.json/#L5741)

## Import a RawTherapee matrix

Pass an already-open `camconst.json` reader and select the make, models, and aliases whose entries are verified to be D65 XYZ-to-camera matrices. RawTherapee 5.9 also has entries marked for other illuminants. The caller's explicit selection keeps those entries out of the D65 profile set. The importer accepts the `camera_constants` object form validated with 5.9, with line and block comments. It reads matrix coefficients and aliases. Sensor levels and crop still come from the decoder or caller. [RawTherapee 5.9 source and conventions](https://github.com/RawTherapee/RawTherapee/blob/5.9/rtengine/camconst.json)

```go
profiles, skipped, err := rawdevelop.ImportRawTherapeeMatrices(
    ctx, camconstReader,
    rawdevelop.ProfileSource{
        Project:  "RawTherapee",
        File:     "rtengine/camconst.json",
        Origin:   "Adobe DNG Converter 11.4, D65",
        URL:      "https://github.com/RawTherapee/RawTherapee/blob/5.9/rtengine/camconst.json",
        Revision: "5.9",
        SHA256:   "23ef3bd1a16e0e229500535bf3732da523891c0dfea397b4ec0d2daa57377d7a",
    },
    map[string][]string{"Panasonic": {"DC-S1"}},
)
```

After checking `err`, pass `profiles...` to `NewProfileSet` or encode an individual profile with `encoding/json`. The skipped count is the number of source entries without a requested matrix. A requested alias with no usable matrix or a duplicate requested alias fails the import. The source digest covers the exact input bytes, including comments and whitespace. The importer fills the digest when it is omitted and verifies it when supplied.

Manual validation used the complete upstream 5.9 file with 274 entries. Six selected aliases produced four profiles, with 271 entries skipped. The Panasonic DC-S1 matrix matched the source, the Panasonic LX100 and Leica D-LUX aliases resolved under their own manufacturers, and the DC-S1 profile survived a native JSON round trip. Invalid matrices, duplicate selected aliases, invalid JSON, digest mismatches, and cancellation returned errors. DC-S1 development still needs a decoder that supplies its full Bayer mosaic.

## Matrix and rendering conventions

The native matrix maps XYZ to unbalanced camera RGB. Black is subtracted at each CFA site, and the largest of the four white-minus-black spans supplies a common normalization divisor. The four original white thresholds still govern the native clipping count. The common divisor preserves relative channel scale. Manual and as-shot gains in this path require a common green gain. Neutral-reference mode estimates each site's median after spatial correction and combines the two green medians into a shared green reference.

Malvar and RCD interpolate a white-balanced mosaic. With `M` as the profile matrix and `G` as the diagonal matrix of effective RGB gains, the prepared transform is `Bradford * inverse(M) * inverse(G)`. Bradford maps the white inferred from the effective gains to D65. A single D65 matrix adapted for another illuminant is an approximation and produces a warning when adaptation is applied. For a matrix prepared by external calibration, supply `CameraProfile.CameraToXYZD65` in the white-balanced camera RGB basis using individual CFA normalization spans. A blank neutral capture estimates white balance. A measured color target and a matching illumination and WB convention are needed to prepare a calibrated color matrix. `ProfileSHA256` hashes the decoded Go profile re-encoded with Go JSON field ordering, independently of file whitespace. The source-file digest, when supplied, is preserved separately.

The default shoulder leaves linear luminance unchanged through 0.75. Above this, it maps luminance `Y` to `1 - 0.25/(1 + 4*(Y - 0.75))`, scaling the RGB triplet together. For example, 1 maps to 0.875. `ToneLinearClip` selects fixed clipping. Both modes clamp at the gamut boundary and apply the sRGB transfer once before rounding to 16 bits. For linear values up to 0.0031308, the transfer is `12.92*L`. Above that breakpoint it is `1.055*L^(1/2.4)-0.055`.

Malvar uses the published 5×5 kernels. RCD uses same-phase directional statistics, low-pass ratio correction for green, and color differences for red and blue. Its two full-frame scratch planes use eight bytes per sensor site in addition to the normalized mosaic and output. Both algorithms mirror samples at the active-area boundary to preserve CFA phase. Full-sensor mode includes the masked border and is intended for inspection. [Malvar, He and Cutler paper](https://home.cis.rit.edu/~cnspci/references/dip/demosaicking/malvar2004.pdf) · [RCD algorithm description](https://github.com/LuisSR/RCD-Demosaicing)

`HighlightRecover` uses saturation flags recorded against the four native thresholds. It estimates color ratios from complete nearby Bayer cells with usable samples and blends bounded estimates in camera RGB before applying the color matrix. Fully clipped areas and areas without sufficient donors retain the pipeline's clipping behavior and are counted in a warning.

## Provenance

| Item | Source and use |
|---|---|
| Malvar | The Go kernels follow the equations in the [Malvar, He and Cutler paper, 2004](https://home.cis.rit.edu/~cnspci/references/dip/demosaicking/malvar2004.pdf). |
| RCD | The Go method follows the [published algorithm description at revision 0aa9d6e](https://github.com/LuisSR/RCD-Demosaicing/tree/0aa9d6e234f55adb0abf55a82be371ad32dbc60d). The author's [GPLv3 reference executable](https://github.com/LuisSR/RCD-Demosaicing/blob/0aa9d6e234f55adb0abf55a82be371ad32dbc60d/bin/dcraw.exe), SHA-256 `1aba78a418fead5f823d9304fa52e0307702026b97ab88a04dfbb79e19c68382`, ran separately for the manual comparison. |
| LX family matrix | The Adobe DNG Converter 9.8 D65 coefficients match [RawTherapee 5.9](https://github.com/RawTherapee/RawTherapee/blob/5.9/rtengine/camconst.json), git blob `a2fa76806701e55f181709e7139d1127dd2759f9`, source SHA-256 `23ef3bd1a16e0e229500535bf3732da523891c0dfea397b4ec0d2daa57377d7a`. The data stays user-local pending the matrix redistribution decision. |
| LX10 fixture | [raw.pixls.us CC0 sample 955](https://raw.pixls.us/getfile.php/955/nice/Panasonic%20-%20DMC-LX10%20-%2016%3A9.RW2), SHA-256 `7c63ca645b22ce5914b3c223e44c6b18e293e0c3d052a1206636dfbfb6c9a65e`. |
| LX15 fixture | [Pinned decoder's docs/Test.RW2](https://github.com/archeopternix/go-rawdecode/blob/3ead195df611ba34fcbf4131070c8401e2fa0888/docs/rw2-format.md#manual-validation), SHA-256 `f4b82be409dda0112f650a9a880859f564d01cacba6a0a8ce0fc68cd5733fefa`. Used from the dependency cache. Fixture-specific redistribution permission remains unverified. |

This repository's `test/Test.RW2` has SHA-256 `82a49494e9d0fbb28e2fa9939f178dfeb39afe8747668fb6899d1f62db5679ad`. The pinned decoder reports a 12-bit range error for this file. The LX15 results below use the cached fixture identified above.

## Manual validation

Two real captures were developed with as-shot gains, linear clipping, decoder-reported black, and a caller-supplied white level of 4060 at ISO 160 (LX10) and ISO 125 (LX15), using the versioned RawTherapee guidance. LibRaw 0.22.2 independently produced identical full sensor codes, CFA, black levels, and as-shot gains for both captures. The active output was 5472 × 3648 after removing the masked border. Neither capture had sites at the supplied saturation threshold. These files do not establish the saturation threshold for other captures. [LX10 CC0 fixture](https://raw.pixls.us/getfile.php/955/nice/Panasonic%20-%20DMC-LX10%20-%2016%3A9.RW2) · [LX15 fixture and provenance](https://github.com/archeopternix/go-rawdecode/blob/3ead195df611ba34fcbf4131070c8401e2fa0888/docs/rw2-format.md#manual-validation)

The comparison used aligned linear sRGB midtones, sampled every fourth pixel away from the border, with a single exposure scale fitted per capture. Against LibRaw AHD, the 95th-percentile absolute RGB differences were `[0.0111, 0.0024, 0.0085]` for LX10 and `[0.0106, 0.0020, 0.0090]` for LX15 on a 0–1 scale. Development took approximately 2.3–2.7 seconds per frame. Peak process working set for separate single-frame validation runs was approximately 284 MiB for LX10 and 285 MiB for LX15, including the decoder input and output.

Synthetic checks covered native and legacy profiles, matrix inversion, Bradford neutral mapping, all four CFA phases, odd crop offsets, all eight EXIF orientations, the sRGB transfer breakpoint, concurrent lookup and rendering, missing calibration, allocation limits, cancellation, and defect correction. On a synthetic flat-field gradient the green difference between two sampled points fell from 13,701 to 78 output levels.

### Demosaicing

Malvar and RCD both produced 5472 × 3648 output with zero native clipped sites. The independent RCD comparison used temporary DNGs containing the same black-corrected, white-balanced mosaic and active area as the Go pipeline. The reference ran at unity gains and emitted linear camera RGB. A shared factor of four restored the DNG storage scale before applying the same camera matrix and conversion to linear sRGB. Metrics use every fourth pixel along each axis and exclude values near the reference encoding limits and outside the comparison gamut. The border covers the outer eight pixels of the active crop.

| Capture | Go method | Interior mean absolute linear RGB error | Border mean absolute linear RGB error | Development time | Peak process working set |
|---|---|---|---|---:|---:|
| LX10 | Malvar | 0.00275, 0.00067, 0.00295 | 0.00589, 0.00131, 0.00279 | 2.43 s | 311 MiB |
| LX10 | RCD | 0.00180, 0.00042, 0.00192 | 0.00593, 0.00134, 0.00303 | 12.63 s | 430 MiB |
| LX15 | Malvar | 0.00268, 0.00063, 0.00260 | 0.01107, 0.00241, 0.00478 | 2.77 s | 276 MiB |
| LX15 | RCD | 0.00172, 0.00038, 0.00163 | 0.01127, 0.00247, 0.00502 | 13.00 s | 429 MiB |

Time and memory are from separate Windows amd64 runs and include decoder input and render output in the process working set. LX10 inspection crops showed similar rendering in the dark border and at diagonal edges. RCD matched the reference more closely in the interior at higher runtime and memory cost. Both methods had larger errors near the border. Malvar remains the default. Film grain and fine-detail validation on actual slides remain pending.

Synthetic checks covered known RGB and opaque alpha on all four Bayer phases, 2 × 2 minimum geometry, an odd-offset active crop with masked borders, deterministic output, cancellation during RCD, and RCD memory-limit rejection. Eight concurrent RCD calls on a shared read-only mosaic produced identical output and left its samples unchanged.

### Highlight recovery and slide calibration

In a synthetic exposure bracket, absolute linear red error at the clipped red site fell from 0.1562 to 0.0820 with Malvar and to 0.1370 with RCD. Both retained the same native clipped-site count and warned on a fully clipped field. A separate recovery check verified cancellation during rendering and budget rejection when the saturation mask would exceed the working-memory limit.

Digitally tripling the black-corrected LX10 fixture before imposing the native white threshold created 36 clipped sites in 35 Bayer cells. Against the exposure-matched original, with error measured over those partial cells, recovery changed linear RGB mean absolute error from `[0.0109, 0.0240, 0.0115]` to `[0.0131, 0.0204, 0.0143]` with Malvar, and from `[0.0131, 0.0179, 0.0135]` to `[0.0161, 0.0167, 0.0180]` with RCD. Green error decreased and red and blue errors increased. Clipping remains the default. Genuine bracketed captures are still needed to evaluate highlight hue and visible halos.

On a held-out synthetic flat-field frame, the center-to-edge luminance drop fell from 32.77% to 5.50%. Reusing neutral gains measured on a separate reference yielded a center linear RGB spread of 0.00044. The flat field rejected mismatched aperture metadata. These checks cover the calibration workflow with synthetic inputs. Controlled lightbox captures, real slide scans, and measured color-target validation remain pending.

AMaZE and auto white balance remain open.
