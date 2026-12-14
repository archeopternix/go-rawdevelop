package rawdevelop

import (
	"errors"
	"image"

	"github.com/archeopternix/go-rawdecode"
)

var (
	ErrInvalidSource         = errors.New("invalid RAW source")
	ErrInvalidOptions        = errors.New("invalid development options")
	ErrUnsupportedSensor     = errors.New("unsupported sensor")
	ErrUnsupportedAlgorithm  = errors.New("unsupported algorithm")
	ErrMissingCalibration    = errors.New("missing calibration")
	ErrInvalidProfile        = errors.New("invalid camera profile")
	ErrIncompatibleFlatField = errors.New("incompatible flat field")
	ErrLimit                 = errors.New("development limit exceeded")
	ErrNumerical             = errors.New("invalid numerical result")
)

// DemosaicMethod selects how a white-balanced Bayer mosaic is reconstructed.
// DemosaicDefault uses Malvar. RCD is opt-in. AMaZE returns ErrUnsupportedAlgorithm.
type DemosaicMethod uint8

const (
	DemosaicDefault DemosaicMethod = iota
	DemosaicMalvar
	DemosaicRCD
	DemosaicAMaZE
)

// WhiteBalanceMode selects the source of the CFA gains. WBAuto is unsupported.
type WhiteBalanceMode uint8

const (
	WBAsShot WhiteBalanceMode = iota
	WBManual
	WBAuto
	WBNeutralReference
)

// WhiteBalanceOptions configures as-shot, manual, or neutral-reference gains.
// Manual gains are normalized to mean green and must then fall in [0.125, 8].
// The neutral region needs at least 16 usable samples of each CFA phase.
type WhiteBalanceOptions struct {
	Mode          WhiteBalanceMode
	Gains         []float64       // Manual gains in CFA order.
	NeutralRegion image.Rectangle // Absolute sensor coordinates.
}

// HighlightMode selects clipping or local estimation from native saturation
// and neighboring color ratios. HighlightDefault uses HighlightClip.
type HighlightMode uint8

const (
	HighlightDefault HighlightMode = iota
	HighlightClip
	HighlightRecover
)

// ToneMode selects linear clipping or a luminance shoulder before sRGB encoding.
// ToneDefault uses ToneShoulder.
type ToneMode uint8

const (
	ToneDefault ToneMode = iota
	ToneLinearClip
	ToneShoulder
)

// CropMode selects the active area or the full sensor including masked borders.
type CropMode uint8

const (
	CropActiveArea CropMode = iota
	CropFullSensor
)

// OrientationMode controls application of the source EXIF orientation.
type OrientationMode uint8

const (
	OrientationApply OrientationMode = iota
	OrientationPreserve
)

// CalibrationPolicy specifies whether development can fill absent sensor
// levels or as-shot gains with defaults. Explicit fallback fills missing
// values with zero black, bit-depth maximum white, or unity gains and warns.
// A matching camera profile is required under either policy.
type CalibrationPolicy uint8

const (
	CalibrationStrict CalibrationPolicy = iota
	CalibrationExplicitFallback
)

// Options controls the sensor-to-sRGB pipeline. Zero options select strict
// calibration, as-shot white balance, Malvar, clipping, zero EV, a fixed
// luminance shoulder, active-area crop, and EXIF orientation.
//
// An explicit Profile or MatrixProfile takes precedence over Profiles.
// Supplying both explicit types is invalid. The profile must match the camera.
//
// Zero limits select 100 million sensor sites and 768 MiB of estimated
// working allocations, including output and excluding caller-owned inputs.
type Options struct {
	Demosaic        DemosaicMethod
	WhiteBalance    WhiteBalanceOptions
	Highlight       HighlightMode
	ExposureEV      float64
	Tone            ToneMode
	Crop            CropMode
	Orientation     OrientationMode
	Calibration     CalibrationPolicy
	Profile         *CameraProfile
	MatrixProfile   *MatrixProfile
	Profiles        *ProfileSet
	Levels          *SensorLevels
	FlatField       *FlatFieldProfile
	Defects         *DefectMap
	MaxPixels       uint64
	MaxWorkingBytes uint64
}

// SensorLevels specifies four black and four saturation codes in CFA order.
// It overrides the decoder levels. Codes must be within the sensor bit depth,
// and each white level must exceed its corresponding black level.
type SensorLevels struct {
	Black, White []float64
}

// CameraProfile maps white-balanced camera RGB to XYZ D65 after site-by-site
// normalization. Supply a matrix prepared for that sample and gain convention.
type CameraProfile struct {
	ID, Make, Model string
	CameraToXYZD65  [9]float64 // Row-major.
	Source          string
}

// Result contains the independently owned output and effective settings.
type Result struct {
	Image    *image.NRGBA64
	Info     DevelopmentInfo
	Warnings []string
}

// DevelopmentInfo describes the transform actually applied to the sensor data.
// ClippedSensorSites counts native codes at or above the white levels within
// SensorCrop, before spatial correction or white balance.
type DevelopmentInfo struct {
	ProfileID                               string
	ProfileSource                           ProfileSource
	ProfileSHA256                           string
	MatrixConvention                        string
	CameraToXYZD65                          [3][3]float64
	Demosaic                                DemosaicMethod
	WhiteBalanceGains                       []float64
	ExposureEV                              float64
	ColorSpace, WhitePoint                  string
	SensorCrop                              image.Rectangle
	OrientationApplied, OriginalOrientation uint16
	HighlightMode                           HighlightMode
	Tone                                    ToneMode
	FlatFieldID                             string
	ClippedSensorSites                      uint64
}

// FlatFieldProfile holds local sensor-space gain corrections in row-major
// order. Geometry, CFA, camera identity and known lens settings must match.
type FlatFieldProfile struct {
	ID, Make, Model         string
	Width, Height           int
	CFA                     rawdecode.CFA
	Gains                   []float32
	Lens                    string
	FocalLengthMM, Aperture float64
	SessionID               string
}

// FlatFieldOptions configures gain-map construction. Zero MaxGain selects 3
// and zero SmoothingRadius selects 8 same-phase sample steps.
type FlatFieldOptions struct {
	ID, SessionID   string
	MaxGain         float32
	SmoothingRadius int // In same-color plane coordinates.
	Levels          *SensorLevels
}

// DefectMap lists known bad pixels in absolute sensor coordinates.
type DefectMap struct {
	Width, Height int
	Sites         []image.Point
}
