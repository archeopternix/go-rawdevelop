# Camera profiles

Load a user-supplied schema 1 JSON file with `ReadMatrixProfile`. For repeated development, build a `ProfileSet` once and share it across calls. The set matches exact normalized make and model aliases. An explicit `Options.MatrixProfile` or `Options.Profile` takes precedence and must match the camera identity. Supplying both explicit types is an error. When lookup fails, development returns `ErrMissingCalibration`.

## Panasonic LX family

The local LX profile identifies Panasonic DMC-LX9, DMC-LX10, and DMC-LX15. The pinned decoder supports full sensor decode for verified LX10 and LX15 encodings and can recognize LX9 files and read their metadata. [Decoder coverage](https://github.com/archeopternix/go-rawdecode/blob/3ead195df611ba34fcbf4131070c8401e2fa0888/docs/rw2-format.md)

Use the supplied `panasonic-lx10-d65.json` as a local profile. Keep it outside distributed sources and binaries until the project owner confirms redistribution rights. Its coefficients match the LX-family entry in RawTherapee 5.9, which attributes the D65 matrix to Adobe DNG Converter 9.8. Saturation thresholds are caller-supplied sensor calibration. Use the decoder's black levels and white thresholds verified for the capture's ISO and RAW mode. [Versioned RawTherapee camera constants](https://sources.debian.org/src/rawtherapee/5.9-1/rtengine/camconst.json/#L5741)

## Matrix and rendering conventions

The native matrix maps XYZ to unbalanced camera RGB. Black is subtracted at each CFA site, and the largest of the four white-minus-black spans supplies a common normalization divisor. The four original white thresholds still govern the native clipping count. The common divisor preserves relative channel scale. Manual and as-shot gains in this path require a common green gain. Neutral-reference mode estimates each site's median after spatial correction and combines the two green medians into a shared green reference.

Malvar interpolates a white-balanced mosaic. With `M` as the profile matrix and `G` as the diagonal matrix of effective RGB gains, the prepared transform is `Bradford * inverse(M) * inverse(G)`. Bradford maps the white inferred from the effective gains to D65. A single D65 matrix adapted for another illuminant is an approximation. The legacy `CameraProfile.CameraToXYZD65` works directly on white-balanced camera RGB using individual CFA normalization spans. `ProfileSHA256` hashes the decoded native Go profile re-encoded with Go JSON field ordering, independently of the original file's whitespace. The source-file digest, when supplied, is preserved separately. [Original Malvar, He and Cutler paper](https://home.cis.rit.edu/~cnspci/references/dip/demosaicking/malvar2004.pdf)

The default shoulder leaves linear luminance unchanged through 0.75. Above this, it maps luminance `Y` to `1 - 0.25/(1 + 4*(Y - 0.75))`, scaling the RGB triplet together. For example, 1 maps to 0.875. `ToneLinearClip` selects fixed clipping. Both modes clamp at the gamut boundary and apply the sRGB transfer once before 16-bit quantization. Malvar mirrors samples at the active-area boundary to preserve CFA phase. Full-sensor mode includes the masked border and is intended for inspection.

## Manual validation

Two real captures were developed with as-shot gains, linear clipping, decoder-reported black, and a caller-supplied white level of 4060 at ISO 160 (LX10) and ISO 125 (LX15), using the versioned RawTherapee guidance. LibRaw 0.22.2 independently produced identical full sensor codes, CFA, black levels, and as-shot gains for both captures. The active output was 5472 × 3648 after removing the masked border. Neither capture had sites at the supplied saturation threshold. These files do not establish the saturation threshold for other captures. [LX10 CC0 fixture](https://raw.pixls.us/getfile.php/955/nice/Panasonic%20-%20DMC-LX10%20-%2016%3A9.RW2) · [LX15 fixture and provenance](https://github.com/archeopternix/go-rawdecode/blob/3ead195df611ba34fcbf4131070c8401e2fa0888/docs/rw2-format.md#manual-validation)

The comparison used aligned linear sRGB midtones, sampled every fourth pixel away from the border, with a single exposure scale fitted per capture. Against LibRaw AHD, the 95th-percentile absolute RGB differences were `[0.0111, 0.0024, 0.0085]` for LX10 and `[0.0106, 0.0020, 0.0090]` for LX15 on a 0–1 scale. Development took approximately 2.3–2.7 seconds per frame. Peak process working set for separate single-frame validation runs was approximately 284 MiB for LX10 and 285 MiB for LX15, including the decoder input and output.

Synthetic checks covered native and legacy profiles, matrix inversion, Bradford neutral mapping, all four CFA phases, odd crop offsets, all eight EXIF orientations, the sRGB transfer breakpoint, concurrent lookup and rendering, missing calibration, allocation limits, cancellation, and defect correction. On a synthetic flat-field gradient the green difference between two sampled points fell from 13,701 to 78 output levels.

Clipping remains the supported highlight mode. RCD, AMaZE, highlight reconstruction, auto white balance, and the optional RawTherapee bulk importer are deferred. Real slide, controlled neutral capture and measured color-target validation remain pending.
