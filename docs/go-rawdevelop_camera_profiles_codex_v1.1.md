# go-rawdevelop — Ready-made camera profiles

Codex implementation specification v1.1 | 2026-12-14

## 2. LX profile release gate

The LX-family matrix is documented in [Camera profiles](camera-profiles.md). Record the source revision, exact upstream file digest, and the project's rights decision before any public release that bundles these coefficients. Keep the matrix user-local while the decision is outstanding.

- [RawTherapee 5.9-1 camera constants](https://sources.debian.org/src/rawtherapee/5.9-1/rtengine/camconst.json/#L5741)
- [Debian copyright information](https://sources.debian.org/src/rawtherapee/5.9-1/debian/copyright/)
- [Adobe DNG documentation](https://helpx.adobe.com/camera-raw/digital-negative.html)

## 6. Optional bulk importer (second priority)

Support the RawTherapee camera constants and matrix database formats using local io.Reader inputs. Inspect pinned source shape first; support only verified root structures (object containing camera_constants and/or matrix table array, as applicable). Implement a small lexical comment stripper supporting // and /* */ outside quoted strings, preserving escapes and newlines; never use regex to strip URLs. Reject unterminated comments; permit trailing commas only if actually needed and explicitly parsed. Ignore unrelated known fields such as ranges, crop and noise; never import them as sensor calibration. Parse make_model as string or array and dcraw_matrix as exactly nine integers. Divide by 10000 and label XYZ_to_camera_RGB and D65 where the pinned source documents that convention. Skip entries without a matrix with a documented count; reject unsupported dimensions or conflicts, with useful diagnostics. Preserve full source identity and digest. Do not silently overwrite duplicate aliases with conflicting values. Import once, not for every image. Allow caller to serialize native JSON using encoding/json; no registry service or updater. No claim that every imported camera is decodable.

The first release can ship the native loader and local LX profile without this optional importer. Avoid spending effort on bulk import before the LX10 rendering path is validated.

## 7. Slide digitization validation

Verify session-level neutral WB on a controlled blank diffuser capture and real digitized slides under the same lamp and optics. Check a measured color target when available, and inspect actual captures under daylight and artificial light. Record clipping and measured deviations.

## 9. Remaining acceptance and release gates

- Validate full LX9 sensor decoding and development against a trusted processor when a compatible decoder and authentic sample are available. Profile alias matching is already supported.
- Record provenance, the exact versioned source file digest, and the owner’s rights decision before distributing the LX matrix. Document actual validation results in [Camera profiles](camera-profiles.md).
- Record whether the optional RawTherapee importer is implemented or deferred.
