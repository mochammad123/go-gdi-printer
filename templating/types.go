package templating

import (
	"io/fs"
	"path/filepath"
	"strings"
)

var (
	embeddedTemplatesFS fs.FS
	embeddedSubdir      string
	embeddedAssetsFS    fs.FS
)

// RegisterEmbeddedTemplates registers the embedded filesystem containing default templates
func RegisterEmbeddedTemplates(efs fs.FS, subdir string) {
	embeddedTemplatesFS = efs
	embeddedSubdir = subdir
}

// RegisterEmbeddedAssets registers the embedded filesystem containing default assets (images)
func RegisterEmbeddedAssets(efs fs.FS) {
	embeddedAssetsFS = efs
}

// NormalizePath normalizes Windows file paths and UNC network share paths (e.g. Synology NAS).
func NormalizePath(p string) string {
	p = strings.Trim(strings.TrimSpace(p), "\"'`")
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, "/", "\\")
	if strings.HasPrefix(p, `\\`) {
		rest := p[2:]
		parts := strings.SplitN(rest, `\`, 2)
		host := strings.TrimSuffix(parts[0], ":")
		if len(parts) == 2 {
			p = `\\` + host + `\` + parts[1]
		} else {
			p = `\\` + host
		}
	}
	return filepath.Clean(p)
}

// DocumentData holds key-value pairs for dynamic variable interpolation
type DocumentData map[string]interface{}

// Print region constants for A4 multi-page templates.
const (
	PrintRegionPageHeader    = "pageHeader"
	PrintRegionPageFooter    = "pageFooter"
	PrintRegionFirstPageOnly = "firstPageOnly"
	PrintRegionLastPageOnly  = "lastPageOnly"
	PrintRegionFlow          = "flow"
)

// PaginationConfig enables fixed-size paper pagination (A4 only).
type PaginationConfig struct {
	Enabled           bool  `json:"enabled,omitempty"`
	RepeatTableHeader *bool `json:"repeatTableHeader,omitempty"` // default true when enabled
	TableElementID    string `json:"tableElementId,omitempty"`
}

// TableColumn represents a table column configuration
type TableColumn struct {
	Key             string  `json:"key"`
	Title           string  `json:"title"`
	Width           float64 `json:"width"`
	Align           string  `json:"align,omitempty"`
	HeaderAlign     string  `json:"headerAlign,omitempty"`
	Valign          string  `json:"valign,omitempty"`          // "top" / "middle" / "bottom" untuk sel data
	HeaderValign    string  `json:"headerValign,omitempty"`    // "top" / "middle" / "bottom" untuk header kolom
	CellShape       string  `json:"cellShape,omitempty"`       // "" (teks) / "box" / "circle": sel body digambar sebagai bentuk
	CellShapeWidth  float64 `json:"cellShapeWidth,omitempty"`  // lebar bentuk (mm); 0 = otomatis
	CellShapeHeight float64 `json:"cellShapeHeight,omitempty"` // tinggi bentuk (mm); 0 = otomatis
}

// TemplateElement represents a single template element
type TemplateElement struct {
	ID            string        `json:"id"`
	Type          string        `json:"type"` // "text", "barcode", "line", "image", "table", "band", "shape"
	X             float64       `json:"x"`
	Y             float64       `json:"y"`
	Text          string        `json:"text"`
	FontSize      float64       `json:"fontSize"`
	FontFamily    string        `json:"fontFamily,omitempty"`
	Bold          bool          `json:"bold"`
	Align         string        `json:"align,omitempty"`
	Width         float64       `json:"width"`
	Height        float64       `json:"height"`
	Dashed        bool          `json:"dashed"`
	DotWidth      int32         `json:"dot_width,omitempty"`
	Src           string        `json:"src,omitempty"`
	BandID        string        `json:"bandId,omitempty"`
	DataKey       string        `json:"dataKey,omitempty"`
	Columns       []TableColumn `json:"columns,omitempty"`
	RowHeight     float64       `json:"rowHeight,omitempty"`
	AutoRowHeight bool          `json:"autoRowHeight,omitempty"`
	CellPadding   float64       `json:"cellPadding,omitempty"`
	HeaderAlign   string        `json:"headerAlign,omitempty"`
	ShowHeader    bool          `json:"showHeader,omitempty"`
	FullBorder    bool          `json:"fullBorder,omitempty"`
	Shape         string        `json:"shape,omitempty"` // "rect" / "circle" untuk type "shape"
	PrintRegion   string        `json:"printRegion,omitempty"`
	ItemGapMm     float64       `json:"itemGapMm,omitempty"` // band: jarak vertikal antar item (setelah tabel penawaran)
}

// PaginationActive returns true when A4 pagination should run for this template.
func (t *DocumentTemplate) PaginationActive(paper Paper) bool {
	if t == nil || !paper.Standard || !t.Pagination.Enabled {
		return false
	}
	return true
}

// RepeatTableHeaderOnPage returns whether table column headers repeat each page.
func (t *DocumentTemplate) RepeatTableHeaderOnPage() bool {
	if t == nil || !t.Pagination.Enabled {
		return false
	}
	if t.Pagination.RepeatTableHeader != nil {
		return *t.Pagination.RepeatTableHeader
	}
	return true
}

// PaperPaddingMm is optional designer margin guide (does not offset render coordinates).
type PaperPaddingMm struct {
	Top    float64 `json:"top,omitempty"`
	Right  float64 `json:"right,omitempty"`
	Bottom float64 `json:"bottom,omitempty"`
	Left   float64 `json:"left,omitempty"`
}

// ContentBox returns the inner content rectangle in mm from the paper top-left.
func (t *DocumentTemplate) ContentBox() (left, top, width, height float64) {
	if t == nil {
		return 0, 0, 0, 0
	}
	pad := PaperPaddingMm{}
	if t.PaperPaddingMm != nil {
		pad = *t.PaperPaddingMm
	}
	if pad.Top < 0 {
		pad.Top = 0
	}
	if pad.Right < 0 {
		pad.Right = 0
	}
	if pad.Bottom < 0 {
		pad.Bottom = 0
	}
	if pad.Left < 0 {
		pad.Left = 0
	}
	left, top = pad.Left, pad.Top
	width = t.WidthMm - pad.Left - pad.Right
	height = t.HeightMm - pad.Top - pad.Bottom
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	return left, top, width, height
}

// DocumentTemplate represents a print template
type DocumentTemplate struct {
	Name           string            `json:"name"`
	Description    string            `json:"description,omitempty"`
	PaperSize      string            `json:"paper_size,omitempty"`  // "" / "custom" (default) atau "A4"
	Orientation    string            `json:"orientation,omitempty"` // "portrait" / "landscape" (A4)
	WidthMm        float64           `json:"width_mm"`
	HeightMm       float64           `json:"height_mm"`
	AutoHeight     bool              `json:"auto_height,omitempty"`
	AutoCut        bool              `json:"auto_cut,omitempty"`
	PaperPaddingMm *PaperPaddingMm   `json:"paper_padding_mm,omitempty"`
	SampleData     DocumentData      `json:"sample_data,omitempty"`
	Pagination     PaginationConfig  `json:"pagination,omitempty"`
	Elements       []TemplateElement `json:"elements"`
}

// LabelTemplate is an alias for backward compatibility
type LabelTemplate = DocumentTemplate
