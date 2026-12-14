package rawdevelop

import (
	"fmt"
	"strings"
	"unicode"
)

// MatrixProfile is a single-illuminant XYZ-to-camera RGB calibration.
type MatrixProfile struct {
	SchemaVersion         int           `json:"schema_version"`
	ID                    string        `json:"id"`
	Manufacturer          string        `json:"manufacturer"`
	Models                []string      `json:"models"`
	ProfileType           string        `json:"profile_type"`
	CalibrationIlluminant string        `json:"calibration_illuminant"`
	MatrixDirection       string        `json:"matrix_direction"`
	ColorMatrix           [3][3]float64 `json:"color_matrix"`
	Source                ProfileSource `json:"source"`
}

// ProfileSource records the upstream origin of a camera matrix.
type ProfileSource struct {
	Project  string `json:"project"`
	File     string `json:"file"`
	Origin   string `json:"origin"`
	URL      string `json:"url"`
	Revision string `json:"revision,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
}

type cameraIdentity struct {
	make, model string
}

func normalizeIdentity(s string) string {
	s = strings.TrimFunc(s, func(r rune) bool { return r == 0 || unicode.IsSpace(r) })
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func identity(makeName, model string) cameraIdentity {
	makeName, model = normalizeIdentity(makeName), normalizeIdentity(model)
	if makeName != "" {
		model = strings.TrimPrefix(model, makeName+" ")
	}
	return cameraIdentity{makeName, model}
}

func matchesCamera(makeName, model, profileMake, profileModel string) bool {
	want := identity(profileMake, profileModel)
	if normalizeIdentity(makeName) == "" {
		return normalizeIdentity(model) == want.make+" "+want.model
	}
	return identity(makeName, model) == want
}

// ProfileSet is an immutable index of validated camera profiles.
type ProfileSet struct {
	byCamera    map[cameraIdentity]*MatrixProfile
	byFullModel map[string]*MatrixProfile
}

// NewProfileSet indexes camera aliases and copies the input model lists.
func NewProfileSet(profiles ...MatrixProfile) (*ProfileSet, error) {
	if len(profiles) > 20_000 {
		return nil, fmt.Errorf("%w: too many profiles", ErrInvalidProfile)
	}
	set := &ProfileSet{make(map[cameraIdentity]*MatrixProfile), make(map[string]*MatrixProfile)}
	for _, profile := range profiles {
		if err := profile.validate(); err != nil {
			return nil, err
		}
		profile.Models = append([]string(nil), profile.Models...)
		profileCopy := profile
		for _, model := range profile.Models {
			key := identity(profile.Manufacturer, model)
			fullModel := key.make + " " + key.model
			if previous := set.byFullModel[fullModel]; previous != nil {
				return nil, fmt.Errorf("%w: duplicate alias %q in %q and %q", ErrInvalidProfile, fullModel, previous.ID, profile.ID)
			}
			if len(set.byFullModel) == 20_000 {
				return nil, fmt.Errorf("%w: too many camera aliases", ErrInvalidProfile)
			}
			set.byCamera[key] = &profileCopy
			set.byFullModel[fullModel] = &profileCopy
		}
	}
	return set, nil
}

// Lookup resolves an exact normalized camera identity and returns an owned copy.
func (s *ProfileSet) Lookup(makeName, model string) (MatrixProfile, bool) {
	if s == nil || len(makeName) > 256 || len(model) > 256 {
		return MatrixProfile{}, false
	}
	key := identity(makeName, model)
	profile := s.byCamera[key]
	if key.make == "" {
		profile = s.byFullModel[key.model]
	}
	if profile == nil {
		return MatrixProfile{}, false
	}
	result := *profile
	result.Models = append([]string(nil), result.Models...)
	return result, true
}

func (p MatrixProfile) validate() error {
	if p.SchemaVersion != 1 || p.ProfileType != "matrix" ||
		p.CalibrationIlluminant != "D65" || p.MatrixDirection != "XYZ_to_camera_RGB" {
		return fmt.Errorf("%w: %q requires schema 1, matrix, D65 and XYZ_to_camera_RGB", ErrInvalidProfile, p.ID)
	}
	if strings.TrimSpace(p.ID) == "" || normalizeIdentity(p.Manufacturer) == "" ||
		len(p.Manufacturer) > 256 || len(p.Models) == 0 || len(p.Models) > 20_000 {
		return fmt.Errorf("%w: incomplete identity for %q", ErrInvalidProfile, p.ID)
	}
	if strings.TrimSpace(p.Source.Project) == "" || strings.TrimSpace(p.Source.File) == "" ||
		strings.TrimSpace(p.Source.Origin) == "" || strings.TrimSpace(p.Source.URL) == "" {
		return fmt.Errorf("%w: incomplete provenance for %q", ErrInvalidProfile, p.ID)
	}
	seen := make(map[cameraIdentity]bool)
	for _, model := range p.Models {
		key := identity(p.Manufacturer, model)
		if len(model) > 256 || key.model == "" || key.model == key.make || seen[key] {
			return fmt.Errorf("%w: invalid or repeated alias %q", ErrInvalidProfile, model)
		}
		seen[key] = true
	}
	if _, ok := invert(p.ColorMatrix); !ok {
		return fmt.Errorf("%w: %q has an ill-conditioned or nonfinite matrix", ErrInvalidProfile, p.ID)
	}
	return nil
}
