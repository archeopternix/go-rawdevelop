package rawdevelop

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"
)

// ReadMatrixProfile reads one bounded native JSON profile.
func ReadMatrixProfile(r io.Reader) (MatrixProfile, error) {
	var profile MatrixProfile
	if r == nil {
		return profile, fmt.Errorf("%w: nil profile reader", ErrInvalidProfile)
	}
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return profile, fmt.Errorf("%w: read JSON: %w", ErrInvalidProfile, err)
	}
	if len(data) > limit {
		return profile, fmt.Errorf("%w: JSON exceeds 64 KiB", ErrInvalidProfile)
	}
	if !utf8.Valid(data) {
		return profile, fmt.Errorf("%w: JSON is not valid UTF-8", ErrInvalidProfile)
	}
	fields, err := profileObject(data)
	if err != nil {
		return profile, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}
	for key := range fields {
		switch key {
		case "schema_version", "id", "manufacturer", "models", "profile_type",
			"calibration_illuminant", "matrix_direction", "color_matrix", "source":
		default:
			return profile, fmt.Errorf("%w: unknown field %q", ErrInvalidProfile, key)
		}
	}
	source, err := profileObject(fields["source"])
	if err != nil {
		return profile, fmt.Errorf("%w: source: %w", ErrInvalidProfile, err)
	}
	for key := range source {
		switch key {
		case "project", "file", "origin", "url", "revision", "sha256":
		default:
			return profile, fmt.Errorf("%w: unknown source field %q", ErrInvalidProfile, key)
		}
	}
	var rows [][]*float64
	if err := json.Unmarshal(fields["color_matrix"], &rows); err != nil || len(rows) != 3 {
		return profile, fmt.Errorf("%w: color_matrix requires three numeric rows", ErrInvalidProfile)
	}
	for _, row := range rows {
		if len(row) != 3 || row[0] == nil || row[1] == nil || row[2] == nil {
			return profile, fmt.Errorf("%w: color_matrix requires three numbers per row", ErrInvalidProfile)
		}
	}
	if err := json.Unmarshal(data, &profile); err != nil {
		return MatrixProfile{}, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}
	if err := profile.validate(); err != nil {
		return MatrixProfile{}, err
	}
	return profile, nil
}

func profileObject(data []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return nil, fmt.Errorf("expected a JSON object")
	}
	fields := make(map[string]json.RawMessage)
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key := token.(string)
		if _, exists := fields[key]; exists {
			return nil, fmt.Errorf("duplicate field %q", key)
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, fmt.Errorf("field %q: %w", key, err)
		}
		fields[key] = value
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') {
		return nil, fmt.Errorf("expected end of JSON object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing JSON")
	}
	return fields, nil
}
