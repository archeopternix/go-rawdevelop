package rawdevelop

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"

	"github.com/archeopternix/go-rawdecode"
)

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func invert(m [3][3]float64) ([3][3]float64, bool) {
	norm := matrixNorm(m)
	if norm <= 0 || !finite(norm) {
		return [3][3]float64{}, false
	}
	// Normalize first so the determinant check is independent of units.
	for row := range m {
		for col := range m[row] {
			m[row][col] /= norm
		}
	}
	var adj [3][3]float64
	for r := range 3 {
		for c := range 3 {
			adj[c][r] = m[(r+1)%3][(c+1)%3]*m[(r+2)%3][(c+2)%3] -
				m[(r+1)%3][(c+2)%3]*m[(r+2)%3][(c+1)%3]
		}
	}
	det := m[0][0]*adj[0][0] + m[0][1]*adj[1][0] + m[0][2]*adj[2][0]
	if det == 0 || matrixNorm(adj)/math.Abs(det) > 1e8 {
		return [3][3]float64{}, false
	}
	for r := range adj {
		for c := range adj[r] {
			adj[r][c] = adj[r][c] / det / norm
		}
	}
	return adj, finite(matrixNorm(adj))
}

func matrixNorm(m [3][3]float64) float64 {
	var norm float64
	for _, row := range m {
		norm = math.Max(norm, math.Abs(row[0])+math.Abs(row[1])+math.Abs(row[2]))
	}
	return norm
}

func matrixVector(m [3][3]float64, v [3]float64) [3]float64 {
	var result [3]float64
	for i, row := range m {
		result[i] = row[0]*v[0] + row[1]*v[1] + row[2]*v[2]
	}
	return result
}

func matrixProduct(a, b [3][3]float64) [3][3]float64 {
	var product [3][3]float64
	for r := range product {
		for c := range product[r] {
			product[r][c] = a[r][0]*b[0][c] + a[r][1]*b[1][c] + a[r][2]*b[2][c]
		}
	}
	return product
}

func adaptMatrix(p MatrixProfile, gains [3]float64) ([3][3]float64, bool, error) {
	a, _ := invert(p.ColorMatrix)
	white := matrixVector(a, [3]float64{1 / gains[0], 1 / gains[1], 1 / gains[2]})
	for _, v := range white {
		if v <= 0 || !finite(v) {
			return a, false, fmt.Errorf("%w: %s yields an invalid source white", ErrNumerical, p.ID)
		}
	}
	white = [3]float64{white[0] / white[1], 1, white[2] / white[1]}
	d65 := [3]float64{0.95047, 1, 1.08883}
	if math.Abs(white[0]-d65[0]) <= 1e-10 && math.Abs(white[2]-d65[2]) <= 1e-10 {
		return a, false, nil
	}
	bradford := [3][3]float64{{0.8951, 0.2664, -0.1614}, {-0.7502, 1.7135, 0.0367}, {0.0389, -0.0685, 1.0296}}
	from, to := matrixVector(bradford, white), matrixVector(bradford, d65)
	inverse, _ := invert(bradford)
	for r := range bradford {
		if from[r] <= 0 || !finite(from[r]) {
			return a, false, fmt.Errorf("%w: %s yields an invalid Bradford cone response", ErrNumerical, p.ID)
		}
		for c := range bradford[r] {
			bradford[r][c] *= to[r] / from[r]
		}
	}
	a = matrixProduct(inverse, matrixProduct(bradford, a))
	if !finite(matrixNorm(a)) {
		return a, false, fmt.Errorf("%w: %s yields a nonfinite adaptation", ErrNumerical, p.ID)
	}
	return a, true, nil
}

func selectProfile(opts Options, meta rawdecode.Metadata, info *DevelopmentInfo) (*MatrixProfile, error) {
	if opts.Profile != nil && opts.MatrixProfile != nil {
		return nil, fmt.Errorf("%w: both explicit profile types were supplied", ErrInvalidOptions)
	}
	if p := opts.Profile; p != nil {
		if p.ID == "" || normalizeIdentity(p.Make) == "" || normalizeIdentity(p.Model) == "" ||
			!matchesCamera(meta.Make, meta.Model, p.Make, p.Model) {
			return nil, fmt.Errorf("%w: legacy profile does not match %s %s", ErrInvalidProfile, meta.Make, meta.Model)
		}
		m := p.CameraToXYZD65
		matrix := [3][3]float64{{m[0], m[1], m[2]}, {m[3], m[4], m[5]}, {m[6], m[7], m[8]}}
		if _, ok := invert(matrix); !ok {
			return nil, fmt.Errorf("%w: invalid legacy matrix for %q", ErrInvalidProfile, p.ID)
		}
		for _, value := range matrixVector(matrix, [3]float64{1, 1, 1}) {
			if value <= 0 || !finite(value) {
				return nil, fmt.Errorf("%w: %q yields an invalid legacy neutral response", ErrInvalidProfile, p.ID)
			}
		}
		info.ProfileID = p.ID
		info.ProfileSource.Origin = p.Source
		info.MatrixConvention = "white-balanced camera RGB to XYZ D65"
		info.CameraToXYZD65 = matrix
		return nil, nil
	}
	var p MatrixProfile
	if opts.MatrixProfile != nil {
		p = *opts.MatrixProfile
		if err := p.validate(); err != nil {
			return nil, err
		}
		matched := false
		for _, model := range p.Models {
			matched = matched || matchesCamera(meta.Make, meta.Model, p.Manufacturer, model)
		}
		if !matched {
			return nil, fmt.Errorf("%w: %q does not match %s %s", ErrInvalidProfile, p.ID, meta.Make, meta.Model)
		}
	} else {
		var ok bool
		p, ok = opts.Profiles.Lookup(meta.Make, meta.Model)
		if !ok {
			return nil, fmt.Errorf("%w: camera profile for %s %s", ErrMissingCalibration, meta.Make, meta.Model)
		}
	}
	data, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("%w: hash profile: %w", ErrInvalidProfile, err)
	}
	info.ProfileID = p.ID
	info.ProfileSource = p.Source
	info.ProfileSHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	info.MatrixConvention = "unbalanced camera RGB to XYZ D65"
	return &p, nil
}
