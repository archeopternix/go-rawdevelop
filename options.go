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

type DemosaicMethod uint8

const (
	DemosaicDefault DemosaicMethod = iota
	DemosaicMalvar
	DemosaicRCD
	DemosaicAMaZE
)

type WhiteBalanceMode uint8

const (
	WBAsShot WhiteBalanceMode = iota
	WBManual
	WBAuto
	WBNeutralReference
)

type WhiteBalanceOptions struct {
	Mode          WhiteBalanceMode
	Gains         []float64       // Manual gains in CFA order.
	NeutralRegion image.Rectangle // Absolute sensor coordinates.
}

type HighlightMode uint8

const (
	HighlightDefault HighlightMode = iota
	HighlightClip
	HighlightRecover
)

type ToneMode uint8

const (
	ToneDefault ToneMode = iota
	ToneLinearClip
	ToneShoulder
)

type CropMode uint8

const (
	CropActiveArea CropMode = iota
	CropFullSensor
)

type OrientationMode uint8

const (
	OrientationApply OrientationMode = iota
	OrientationPreserve
)

type CalibrationPolicy uint8

const (
	CalibrationStrict CalibrationPolicy = iota
	CalibrationExplicitFallback
)

// Options controls the sensor-to-sRGB pipeline. Zero limits select the defaults.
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

// SensorLevels specifies black and saturation codes in CFA order.
type SensorLevels struct {
	Black, White []float64
}

// CameraProfile maps white-balanced camera RGB to XYZ D65.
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

// FlatFieldProfile holds local sensor-space gain corrections.
type FlatFieldProfile struct {
	ID, Make, Model         string
	Width, Height           int
	CFA                     rawdecode.CFA
	Gains                   []float32
	Lens                    string
	FocalLengthMM, Aperture float64
	SessionID               string
}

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
