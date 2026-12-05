package templating

import (
	"fmt"
	"strings"
)

const (
	PaperCustom = "custom"
	PaperA4     = "A4"

	OrientationPortrait  = "portrait"
	OrientationLandscape = "landscape"
)

var standardPaperSizes = map[string][2]float64{
	"a4": {210.0, 297.0},
}

// Paper describes the effective paper geometry for one print/preview request.
type Paper struct {
	Size        string // "custom" atau "A4"
	Orientation string
	WidthMm     float64
	HeightMm    float64
	Standard    bool // true untuk ukuran kertas standar (A4)
}

// NormalizePaperSize validates and canonicalizes a paper size name.
// Empty / "custom" = custom roll size from the template.
func NormalizePaperSize(value string) (string, error) {
	v := strings.TrimSpace(value)
	if v == "" || strings.EqualFold(v, PaperCustom) {
		return PaperCustom, nil
	}
	key := strings.ToLower(v)
	if _, ok := standardPaperSizes[key]; ok {
		return strings.ToUpper(key), nil
	}
	return "", fmt.Errorf("paper_size '%s' tidak didukung (gunakan 'A4' atau 'custom')", value)
}

// NormalizeOrientation validates and canonicalizes an orientation name.
func NormalizeOrientation(value string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(value))
	switch v {
	case "":
		return OrientationPortrait, nil
	case OrientationPortrait, OrientationLandscape:
		return v, nil
	default:
		return "", fmt.Errorf("orientation '%s' tidak valid (gunakan 'portrait' atau 'landscape')", value)
	}
}

// ResolvePaper combines template defaults with per-request overrides.
// Empty overrides fall back to the template values.
func ResolvePaper(tpl *DocumentTemplate, sizeOverride, orientationOverride string) (Paper, error) {
	if tpl == nil {
		return Paper{}, fmt.Errorf("template tidak valid")
	}

	sizeValue := sizeOverride
	if strings.TrimSpace(sizeValue) == "" {
		sizeValue = tpl.PaperSize
	}
	size, err := NormalizePaperSize(sizeValue)
	if err != nil {
		return Paper{}, err
	}

	orientationValue := orientationOverride
	if strings.TrimSpace(orientationValue) == "" {
		orientationValue = tpl.Orientation
	}
	orientation, err := NormalizeOrientation(orientationValue)
	if err != nil {
		return Paper{}, err
	}

	if size == PaperCustom {
		if tpl.WidthMm <= 0 || tpl.HeightMm <= 0 {
			return Paper{}, fmt.Errorf("template custom harus memiliki width_mm dan height_mm > 0")
		}
		return Paper{
			Size:        PaperCustom,
			Orientation: OrientationPortrait,
			WidthMm:     tpl.WidthMm,
			HeightMm:    tpl.HeightMm,
		}, nil
	}

	dims := standardPaperSizes[strings.ToLower(size)]
	width, height := dims[0], dims[1]
	if orientation == OrientationLandscape {
		width, height = height, width
	}
	return Paper{
		Size:        size,
		Orientation: orientation,
		WidthMm:     width,
		HeightMm:    height,
		Standard:    true,
	}, nil
}

// ValidatePaper reports whether the template has a usable paper definition.
func (t *DocumentTemplate) ValidatePaper() error {
	_, err := ResolvePaper(t, "", "")
	return err
}

// ApplyPaper returns a shallow copy of the template with effective paper geometry.
func ApplyPaper(tpl *DocumentTemplate, paper Paper) *DocumentTemplate {
	if tpl == nil {
		return nil
	}
	copied := *tpl
	copied.WidthMm = paper.WidthMm
	copied.HeightMm = paper.HeightMm
	copied.PaperSize = paper.Size
	copied.Orientation = paper.Orientation
	if paper.Standard {
		copied.AutoHeight = false
	}
	return &copied
}
