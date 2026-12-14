# go-rawdevelop — Ready-made camera profiles

Codex implementation specification v1.1 | 2026-12-14

## 1. Objective and scope

Extend `github.com/archeopternix/go-rawdevelop` with an inexpensive, offline camera profile subsystem. Reuse published camera matrices rather than building a calibration application. First priority: Panasonic DMC-LX10, DMC-LX15 and DMC-LX9. Support additional cameras through imported profiles when their RAW data can actually be decoded. This addendum overrides the profile representation and color transformation sections of `go-rawdevelop_codex_v1.0.md`; all other requirements remain in effect. The attached decoder specification is contextual, not a request to implement both modules simultaneously.

No GUI, CLI, external executable, cloud service, CGO, WASM, ICC/DCP parser, IT8 fitting, automatic downloads or changes to pcdgopng in this delivery. No new test files unless explicitly authorized. Use Go 1.27.3 as in the consumer repository; check actual module versions before coding. Prefer standard library, concrete types and small functions. Profile imports and development are local operations. Never require network access during a build or image development.

## 2. Ready profile and authoritative references

The included `profiles/panasonic-lx10-d65.json` contains the published matrix for the three LX aliases. The RawTherapee 5.9 camera constants entry attributes it to Adobe DNG Converter 9.8, D65. A newer RawTherapee 5.13 camera matrix table independently lists the same integer coefficients. This is a ready numerical matrix, not a full Adobe DCP profile or a measured lightbox characterization.

| Source | URL | Purpose |
|---|---|---|
| RawTherapee 5.9 versioned database | https://sources.debian.org/src/rawtherapee/5.9-1/rtengine/camconst.json | LX family entry and format semantics |
| RawTherapee upstream database | https://github.com/RawTherapee/RawTherapee/blob/dev/rtengine/camconst.json | Reference; paths can change |
| RawTherapee newer matrix database | https://github.com/RawTherapee/RawTherapee/blob/dev/rtdata/cammatrices.json | Optional additional import source; verify path for chosen release |
| RawTherapee 5.13 matrix listing | https://fossies.org/linux/misc/rawtherapee-5.13.tar.xz/rawtherapee-5.13/rtdata/cammatrices.json | Corroboration |
| RawTherapee license | https://github.com/RawTherapee/RawTherapee/blob/dev/LICENSE.txt | Review actual file and upstream provenance before bundling |
| Debian copyright information | https://sources.debian.org/src/rawtherapee/5.9-1/debian/copyright/ | Additional provenance review |
| Adobe DNG documentation | https://helpx.adobe.com/camera-raw/digital-negative.html | ColorMatrix and white balance conventions |
| ExifTool Panasonic RAW tags | https://exiftool.org/TagNames/PanasonicRaw.html | Metadata interpretation |
| Decoder repository | https://github.com/archeopternix/raw_decode_go | Inspect actual public contract |
| Consumer | https://github.com/archeopternix/pcdgopng | Future integration |
| RGB filters | https://github.com/archeopternix/go-photofilters | Independent post-development filters |

Use the versioned source as the initial import reference. The live upstream paths and license link are pointers, not immutable evidence. Record actual source revision, file digest and rights decision before any public release. The attached numerical profile is for local development and evaluation; its inclusion is not a grant of third-party redistribution rights. Do not copy upstream source code. Do not commit the attached data or imported databases to a public repository or embed them in distributed binaries until the owner confirms the relevant data rights and compatibility with the chosen GPL-2.0-only project license. A user-supplied local file is the default deployment path until then. No need to download the whole database for LX10 support.

## 3. Native profile format

Version 1 JSON uses the included file verbatim. `matrix_direction` is `XYZ_to_camera_RGB`, coefficients are row-major, source white is D65, and the input to the eventual inverse transform is normalized **unbalanced** linear camera RGB in the matching sample convention. Reject other directions or illuminants in this schema version; no guesswork. Preserve the existing v1.0 explicit `CameraProfile.CameraToXYZD65` option for callers with a verified matrix already mapping white-balanced RGB to D65; distinguish the two representations by type, not a boolean or undocumented convention. Never store an inverted raw ColorMatrix in that legacy field without adapting to the effective WB.

Suggested public additions (adapt names to actual code, without duplicating existing types):

```go
type MatrixProfile struct {
    SchemaVersion int
    ID, Manufacturer string
    Models []string
    ProfileType, CalibrationIlluminant, MatrixDirection string
    ColorMatrix [3][3]float64
    Source ProfileSource
}
type ProfileSource struct {
    Project, File, Origin, URL string
    Revision, SHA256 string // optional source file provenance
}
type ProfileSet struct { /* private immutable lookup */ }
func ReadMatrixProfile(r io.Reader) (MatrixProfile, error)
func NewProfileSet(profiles ...MatrixProfile) (*ProfileSet, error)
func (s *ProfileSet) Lookup(make, model string) (MatrixProfile, bool)
func ImportRawTherapeeMatrices(ctx context.Context, r io.Reader) ([]MatrixProfile, error)
```

Add JSON tags exactly matching the attached file. The loader must check exact array dimensions before copying into fixed Go arrays (encoding/json can silently discard extra array elements). Reject duplicate critical keys, missing mandatory fields, unsupported versions, malformed or trailing content, nonfinite values, singular/ill-conditioned matrices, duplicate conflicting aliases, unsupported channel counts. Bound native input to 64 KiB and upstream input to 32 MiB; cap entries to 20,000 and alias lengths to 256 bytes. Use float64 for matrix preparation. Return copies of slices and use immutable indexes, safe for concurrent calls. No package-global mutable state. A 3x3 matrix requires no gonum dependency.

## 4. Minimal integration and profile precedence

Add `MatrixProfile *MatrixProfile` and `Profiles *ProfileSet` to existing development Options. Existing `Profile *CameraProfile` remains valid. Supplying both explicit types is an invalid option; do not silently prioritize one. Explicit profile must match camera identity unless a separately documented intentional override is implemented. Resolve in order: explicit profile; supplied profile set exact alias; optionally built-in licensed, validated profile set; otherwise ErrMissingCalibration. Do not treat unknown camera RGB as sRGB. No fuzzy matching or automatic substitution of LX100, LX7 or other Panasonic models.

Normalize identity by trimming whitespace/NUL padding, collapsing internal whitespace, and case folding. Match `Panasonic DMC-LX10` whether make and model arrive separately or model includes the make. Only explicitly register LX9/LX10/LX15 aliases; do not generically strip DMC prefixes. Profile sets can be loaded once per session by the consumer and shared across workers. Opening files is the caller's responsibility. A zero-options call remains strict and may fail if no licensed default exists. This is intentional and must be documented prominently.

Example consumer usage (illustrative API; not compiled against current code):

```go
f, err := os.Open("profiles/panasonic-lx10-d65.json")
if err != nil { return err }
p, err := rawdevelop.ReadMatrixProfile(f)
closeErr := f.Close()
if err != nil || closeErr != nil { return errors.Join(err, closeErr) }
profiles, err := rawdevelop.NewProfileSet(p)
if err != nil { return err }
// sensor is the validated *raw.Result from raw_decode_go.
img, err := rawdevelop.Develop(ctx, sensor, rawdevelop.Options{Profiles: profiles})
if err != nil { return err }
// img is *image.NRGBA64, suitable for existing RGB filters.
```

## 5. Correct matrix and white-balance handling (mandatory)

Published matrix M maps XYZ to unbalanced camera RGB. A fixed inverse multiplied by white-balanced RGB is wrong. For this single-illuminant, three-channel approximation use the following matrix-only path, with no ForwardMatrix or other DNG calibration tags assumed:

1. Validate sensor black/white levels and derive linear camera samples in the convention expected by M. Verify RAW decoder sample scaling and WB gains against real LX files; independent per-channel normalization can change the camera basis and must be accounted for. Do not import RawTherapee black offsets or white levels blindly.
2. Resolve effective RGB gains `g` from as-shot or reference WB. Green-site differences require a documented conversion to a common three-channel camera basis; reject unsupported conventions rather than guessing. Let G = diag(g), n = (1/gR, 1/gG, 1/gB). Normalize n only by a shared scalar.
3. Compute `A = inverse(M)`, `Ws = A*n`, normalize Ws by its Y. Require a physically valid finite source white. Because M is calibrated under D65, a different illuminant is an approximation, not a dual-illuminant profile.
4. Construct Bradford chromatic adaptation `C = B^-1 * diag((B*Wd)/(B*Ws)) * B`, where Wd=(0.95047,1,1.08883) and B is the standard Bradford matrix below. Check cone responses for valid positive denominators.
5. For a demosaicer delivering **unbalanced** RGB u, use XYZ_D65 = C*A*u. For a demosaicer delivering **balanced** RGB b=G*u, use XYZ_D65 = C*A*inverse(G)*b. Choose exactly one path. Gains applied inside demosaic may affect interpolation; do not apply them again after it. Scale exposure by an explicitly documented common scalar if desired, never by independent channel factors. Neutral response must remain neutral. Existing explicit legacy CameraProfile uses its own documented pre-balanced convention, without this inversion/adaptation path.
6. Convert XYZ D65 to linear sRGB; retain finite negative and >1 values until the gamut/tone stage. Follow the base concept for exposure, tone, transfer and output quantization. No second default RGB white balance. Record effective gains, source profile and transform.

Bradford B (row-major):

```
 0.8951   0.2664  -0.1614
-0.7502   1.7135   0.0367
 0.0389  -0.0685   1.0296
```

XYZ D65 to linear sRGB (row-major):

```
 3.2404542  -1.5371385  -0.4985314
-0.9692660   1.8760108   0.0415560
 0.0556434  -0.2040259   1.0572252
```

Standard sRGB transfer: for linear L <= 0.0031308, E=12.92*L; otherwise E=1.055*L^(1/2.4)-0.055. Apply only once after rendering and gamut handling. Output opaque NRGBA64 with correct Go byte order. This matrix-only workflow is not an implementation of the complete Adobe DNG rendering pipeline, and will not reproduce proprietary JPEG looks.

## 6. Optional bulk importer (second priority)

Support the RawTherapee camera constants and matrix database formats using local io.Reader inputs. Inspect pinned source shape first; support only verified root structures (object containing camera_constants and/or matrix table array, as applicable). Implement a small lexical comment stripper supporting // and /* */ outside quoted strings, preserving escapes and newlines; never use regex to strip URLs. Reject unterminated comments; permit trailing commas only if actually needed and explicitly parsed. Ignore unrelated known fields such as ranges, crop and noise; never import them as sensor calibration. Parse make_model as string or array and dcraw_matrix as exactly nine integers. Divide by 10000 and label XYZ_to_camera_RGB and D65 where the pinned source documents that convention. Skip entries without a matrix with a documented count; reject unsupported dimensions or conflicts, with useful diagnostics. Preserve full source identity and digest. Do not silently overwrite duplicate aliases with conflicting values. Import once, not for every image. Allow caller to serialize native JSON using encoding/json; no registry service or updater. No claim that every imported camera is decodable.

The first release can ship the native loader and local LX profile without this optional importer. Avoid spending effort on bulk import before the LX10 rendering path is validated.

## 7. Slide digitization with minimal setup

Use the generic LX D65 matrix and one session-level neutral reference: photograph the illuminated diffuser without a slide, with the same lamp, optics and RAW mode; avoid clipping and ensure adequate signal. Use the existing neutral-reference WB or manual gains from the reference for all slides under unchanged illumination. A separate flat-field map is optional if corners are uneven. It is not a color matrix. A high-CRI daylight lamp is helpful but does not guarantee D65 spectral matching. Do not auto-white-balance each aged slide by default; restore film fading and orange casts in go-photofilters after development. No IT8 target or custom profile creation is required for baseline usability. If color accuracy later proves insufficient, permit a separately calibrated external profile without changing the loader.

## 8. Implementation order and files

- Inspect raw_decode_go and go-rawdevelop repositories, AGENTS.md, module paths and actual sensor/metadata types. Pin compatible revisions. Do not invent a dependency version.
- Add `profile.go` (types, validation, immutable lookup), `profile_json.go` (native loader), `color_matrix.go` (matrix preparation and adaptation) and `docs/camera-profiles.md` (usage and provenance). Reuse existing color utilities where present; do not introduce redundant packages.
- Wire profile resolution into DevelopDetailed before expensive allocation. Extend DevelopmentInfo with profile source/digest, matrix convention, effective transform and adaptation approximation warning if applicable. Hash normalized native profile deterministically or hash the exact input bytes with a clearly stated convention.
- Validate LX samples and neutral rendering. Then optionally implement `profile_import_rt.go`. Do not modify pcdgopng or go-photofilters now. Their future adapter calls raw.DecodeFile then rawdevelop.DevelopDetailed and preserves metadata for the PNG sidecar. See base concept for actual consumer integration.
- Include user-local profile installation instructions. Embed only after rights approval; no network fallback. If license review remains unresolved, keep the example outside the distributed repository.

## 9. Manual acceptance and release gates

No test files without explicit approval. Use manual validation with real fixtures and temporary local diagnostic commands outside the repository if needed. Record actual results, not assumed passes.

- Native JSON parses, has nine exact coefficients and resolves all three aliases. LX100 and unknown models fail lookup. Corrupted, truncated, nonfinite and singular inputs return clear errors. Concurrent lookups do not mutate inputs.
- Inversion times original matrix is identity within 1e-10 (float64). Bradford maps normalized source white to destination white within 1e-8 for valid cases. Synthetic neutral `u=k*n` becomes neutral linear sRGB (relative channel spread <= 1e-5 before quantization, allowing rounded sRGB constants); compare balanced and unbalanced paths under nonuniform gains. Ensure different WB choices do not accidentally apply gains twice. Check identity adaptation when source white equals D65.
- Verify full real LX10 RW2 sensor samples, sample scaling, levels, CFA, WB, crop and profile convention against a trusted RAW processor. Compare comparable linear/neutral renderings, not default creative JPEG styles. Inspect daylight, artificial light and actual digitized slides; report clipping and deviations. No claim of calibrated color accuracy without measurement.
- Verify output depth, opaque alpha, sRGB transfer and no profile-induced regressions in base pipeline. Record profile ID and effective parameters in development metadata. Unsupported models fail explicitly.
- Run gofmt, CGO_ENABLED=0 go build ./..., go vet ./..., go mod verify, and supported Windows amd64/Linux amd64/macOS arm64 cross-builds. Report actual results. Do not add test files by default.
- Public distribution gate: resolve profile data provenance and license, pin source revision and notices. If not resolved, release code only and document local user-supplied profiles.

## 10. Definition of done

Local LX profile loads without any external application; automatic identity matching works; the matrix-only development path handles white balance correctly; genuine LX RAW output is manually validated; missing profiles fail safely. No new GUI or calibration application. Optional importer is separately reported as implemented or deferred. The attached data is verified against published coefficients, not against physical color measurements. This specification and bundle do not implement or build the Go library.
