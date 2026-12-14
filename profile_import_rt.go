package rawdevelop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// ImportRawTherapeeMatrices imports selected XYZ-to-camera RGB matrices from a
// local RawTherapee camconst.json file. Each key in d65Cameras is a manufacturer
// and its values are model names whose matrix convention and D65 calibration
// the caller has verified in the supplied revision. Select each desired alias.
//
// The skipped count covers entries without a requested matrix. A requested
// camera without a usable matrix, duplicate alias, or invalid input returns an
// error and no profiles. Metadata includes the SHA-256 of the original file.
// If source.SHA256 is supplied, the input must match. The importer does no
// network I/O and checks cancellation between reads and during parsing.
func ImportRawTherapeeMatrices(ctx context.Context, r io.Reader, source ProfileSource,
	d65Cameras map[string][]string) (profiles []MatrixProfile, skipped int, err error) {
	if ctx == nil || r == nil || strings.TrimSpace(source.Revision) == "" {
		return nil, 0, fmt.Errorf("%w: RawTherapee import needs a context, reader, and source revision", ErrInvalidProfile)
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	type selection struct{ makeName, model string }
	wanted := make(map[string]selection)
	for makeName, models := range d65Cameras {
		for _, model := range models {
			key := identity(makeName, model)
			full := key.make + " " + key.model
			if key.make == "" || key.model == "" || key.make == key.model ||
				len(makeName) > 256 || len(model) > 256 || wanted[full].makeName != "" || len(wanted) == 20_000 {
				return nil, 0, fmt.Errorf("%w: invalid or repeated RawTherapee selection %q", ErrInvalidProfile, full)
			}
			wanted[full] = selection{makeName, model}
		}
	}
	if len(wanted) == 0 {
		return nil, 0, fmt.Errorf("%w: select at least one verified RawTherapee D65 matrix", ErrInvalidProfile)
	}

	const limit = 32 << 20
	reader := io.LimitReader(r, limit+1)
	var buffer bytes.Buffer
	chunk := make([]byte, 32<<10)
	emptyReads := 0
	for {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		n, readErr := reader.Read(chunk)
		buffer.Write(chunk[:n])
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, 0, fmt.Errorf("%w: read RawTherapee constants: %w", ErrInvalidProfile, readErr)
		}
		if n == 0 {
			emptyReads++
			if emptyReads == 100 {
				return nil, 0, fmt.Errorf("%w: read RawTherapee constants: %w", ErrInvalidProfile, io.ErrNoProgress)
			}
		} else {
			emptyReads = 0
		}
	}
	data := buffer.Bytes()
	if len(data) > limit || !utf8.Valid(data) {
		return nil, 0, fmt.Errorf("%w: expected UTF-8 RawTherapee constants up to 32 MiB", ErrInvalidProfile)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	if source.SHA256 != "" && !strings.EqualFold(source.SHA256, digest) {
		return nil, 0, fmt.Errorf("%w: RawTherapee source digest mismatch", ErrInvalidProfile)
	}
	source.SHA256 = digest
	if err := stripRawTherapeeComments(ctx, data); err != nil {
		return nil, 0, err
	}
	top, err := profileObject(data)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: RawTherapee constants: %w", ErrInvalidProfile, err)
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(top["camera_constants"], &entries); err != nil || len(entries) == 0 || len(entries) > 20_000 {
		return nil, 0, fmt.Errorf("%w: expected a camera_constants array of 1 to 20000 entries", ErrInvalidProfile)
	}
	found := make(map[string]bool)
	for i, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		fields, err := profileObject(entry)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: RawTherapee entry %d: %w", ErrInvalidProfile, i+1, err)
		}
		var name string
		var aliases []string
		if err := json.Unmarshal(fields["make_model"], &name); err == nil && name != "" {
			aliases = []string{name}
		} else if err := json.Unmarshal(fields["make_model"], &aliases); err != nil || len(aliases) == 0 {
			return nil, 0, fmt.Errorf("%w: invalid make_model in RawTherapee entry %d", ErrInvalidProfile, i+1)
		}
		base := MatrixProfile{
			SchemaVersion: 1, ProfileType: "matrix", CalibrationIlluminant: "D65",
			MatrixDirection: "XYZ_to_camera_RGB", Source: source,
		}
		first := len(profiles)
		groups := make(map[string]int)
		for _, alias := range aliases {
			full := normalizeIdentity(alias)
			sel, ok := wanted[full]
			if !ok {
				continue
			}
			if found[full] {
				return nil, 0, fmt.Errorf("%w: duplicate RawTherapee alias %q", ErrInvalidProfile, alias)
			}
			found[full] = true
			makeKey := normalizeIdentity(sel.makeName)
			group, ok := groups[makeKey]
			if !ok {
				group = len(profiles)
				groups[makeKey] = group
				profile := base
				profile.Manufacturer = sel.makeName
				profile.ID = "rawtherapee:" + full
				profiles = append(profiles, profile)
			}
			profiles[group].Models = append(profiles[group].Models, sel.model)
		}
		if first == len(profiles) {
			skipped++
			continue
		}
		var values []*int32
		if err := json.Unmarshal(fields["dcraw_matrix"], &values); err != nil || len(values) != 9 || slices.Contains(values, nil) {
			return nil, 0, fmt.Errorf("%w: %s requires nine integer dcraw_matrix coefficients", ErrInvalidProfile, profiles[first].ID)
		}
		var matrix [3][3]float64
		for j, v := range values {
			matrix[j/3][j%3] = float64(*v) / 10000
		}
		for j := first; j < len(profiles); j++ {
			profiles[j].ColorMatrix = matrix
		}
	}
	if len(found) != len(wanted) {
		var missing []string
		for name := range wanted {
			if !found[name] {
				missing = append(missing, name)
			}
		}
		slices.Sort(missing)
		return nil, 0, fmt.Errorf("%w: RawTherapee camera entries missing for %s", ErrInvalidProfile, strings.Join(missing, ", "))
	}
	if _, err := NewProfileSet(profiles...); err != nil {
		return nil, 0, err
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	return profiles, skipped, nil
}

func stripRawTherapeeComments(ctx context.Context, data []byte) error {
	inString := false
	for i := 0; i < len(data); i++ {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		if inString {
			switch data[i] {
			case '\\':
				i++
			case '"':
				inString = false
			}
			continue
		}
		if data[i] == '"' {
			inString = true
			continue
		}
		if data[i] != '/' || i+1 == len(data) {
			continue
		}
		end := i + 2
		switch data[i+1] {
		case '/':
			end = len(data)
			if n := bytes.IndexAny(data[i+2:], "\r\n"); n >= 0 {
				end = i + 2 + n
			}
		case '*':
			n := bytes.Index(data[i+2:], []byte("*/"))
			if n < 0 {
				return fmt.Errorf("%w: unterminated RawTherapee comment at byte %d", ErrInvalidProfile, i)
			}
			end += n + 2
		default:
			continue
		}
		for j := i; j < end; j++ {
			if data[j] != '\r' && data[j] != '\n' {
				data[j] = ' '
			}
		}
		i = end - 1
	}
	return ctx.Err()
}
