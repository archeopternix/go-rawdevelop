# go-rawdevelop — Ready-made camera profiles

Codex implementation specification v1.1 | 2026-12-14

## 2. LX profile release gate

The [LX-family matrix provenance](camera-profiles.md#provenance) includes the source revision and exact upstream file digest. Record the project's redistribution decision before publishing a release that bundles these coefficients. Keep the matrix user-local while the decision is outstanding.

- [RawTherapee 5.9-1 camera constants](https://sources.debian.org/src/rawtherapee/5.9-1/rtengine/camconst.json/#L5741)
- [Debian copyright information](https://sources.debian.org/src/rawtherapee/5.9-1/debian/copyright/)
- [Adobe DNG documentation](https://helpx.adobe.com/camera-raw/digital-negative.html)

## 7. Slide digitization validation

Verify session-level neutral WB on a controlled blank diffuser capture and real digitized slides under the same lamp and optics. Check a measured color target when available, and inspect actual captures under daylight and artificial light. Record clipping and measured deviations.

## 9. Remaining acceptance and release gates

- Validate full LX9 sensor decoding and development against a trusted processor when a compatible decoder and authentic sample are available. Profile alias matching is already supported.
- Archive the owner's rights decision before distributing the LX matrix. Document remaining capture validation results in [Camera profiles](camera-profiles.md).
