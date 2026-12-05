package printer

import (
	"strings"
	"testing"

	"print-service/templating"
)

// Pastikan elemen shape + valign tabel tidak bikin render gagal dan menghasilkan piksel.
func TestRenderPreviewShapeAndTableValign(t *testing.T) {
	tpl := &templating.DocumentTemplate{
		Name:     "shape_valign",
		WidthMm:  80,
		HeightMm: 40,
		Elements: []templating.TemplateElement{
			{ID: "box", Type: "shape", Shape: "rect", X: 2, Y: 2, Width: 20, Height: 10},
			{ID: "circle", Type: "shape", Shape: "circle", X: 25, Y: 2, Width: 10, Height: 10},
			{
				ID: "tbl", Type: "table", X: 2, Y: 15, Width: 76, RowHeight: 6,
				ShowHeader: true, FullBorder: true, DataKey: "items",
				Columns: []templating.TableColumn{
					{Key: "nama", Title: "Nama", Width: 50, Valign: "bottom", HeaderValign: "top"},
					{Key: "qty", Title: "Qty", Width: 26, Align: "right", Valign: "top"},
				},
			},
		},
	}
	doc := DocumentData{
		"items": []interface{}{
			map[string]interface{}{"nama": "Cotton Combed 30s", "qty": "10"},
		},
	}

	uri, err := RenderPreview(tpl, doc, 203)
	if err != nil {
		t.Fatalf("render gagal: %v", err)
	}
	if !strings.HasPrefix(uri, "data:image/png;base64,") || len(uri) < 500 {
		t.Fatalf("preview tidak valid: %.60s", uri)
	}
}
