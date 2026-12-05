package templating

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizePath(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{`C:\path\to\file`, `C:\path\to\file`},
		{`C:/path/to/file`, `C:\path\to\file`},
		{`\\192.168.1.1\share\file`, `\\192.168.1.1\share\file`},
		{`\\192.168.1.1:\share\file`, `\\192.168.1.1\share\file`},
		{`"C:\path\to\file"`, `C:\path\to\file`},
		{``, ``},
	}

	for _, tt := range tests {
		result := NormalizePath(tt.input)
		if result != tt.expected {
			t.Errorf("NormalizePath(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestGetTemplateDir(t *testing.T) {
	// Just test it doesn't panic
	dir := GetTemplateDir()
	if dir == "" {
		t.Error("GetTemplateDir returned empty string")
	}
}

func TestResolveTemplatePathWithDir_NotFound(t *testing.T) {
	_, err := ResolveTemplatePathWithDir("nonexistent_template_xyz.json", "")
	if err == nil {
		t.Error("expected error for nonexistent template")
	}
}

func TestLoadTemplateWithDir_NotFound(t *testing.T) {
	_, err := LoadTemplateWithDir("nonexistent_template_xyz.json", "")
	if err == nil {
		t.Error("expected error for nonexistent template")
	}
}

func TestListTemplates(t *testing.T) {
	// Create a temp dir with test templates
	tmpDir, err := os.MkdirTemp("", "template_test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	// Write test template files
	testTemplates := []string{"test1.json", "test2.json", "not_template.txt"}
	for _, name := range testTemplates {
		content := `{"name":"test","width_mm":80,"height_mm":30,"elements":[]}`
		if name == "not_template.txt" {
			content = "not a template"
		}
		err := os.WriteFile(filepath.Join(tmpDir, name), []byte(content), 0644)
		if err != nil {
			t.Fatal(err)
		}
	}

	// Temporarily override GetTemplateDir by setting env
	os.Setenv("KNITTO_TEMPLATE_DIR", tmpDir)
	defer os.Unsetenv("KNITTO_TEMPLATE_DIR")

	templates, err := ListTemplates()
	if err != nil {
		t.Fatal(err)
	}

	found := make(map[string]bool)
	for _, t := range templates {
		found[t] = true
	}

	if !found["test1.json"] {
		t.Error("test1.json not found in list")
	}
	if !found["test2.json"] {
		t.Error("test2.json not found in list")
	}
	if found["not_template.txt"] {
		t.Error("not_template.txt should not be in list")
	}
}

func TestCalculateDocumentHeightMm(t *testing.T) {
	tpl := &DocumentTemplate{
		Name:     "test",
		WidthMm:  80,
		HeightMm: 30,
		Elements: []TemplateElement{
			{Type: "text", X: 5, Y: 5, Text: "Hello", FontSize: 12},
			{Type: "line", X: 5, Y: 10, Width: 70},
		},
	}

	doc := DocumentData{}
	height := CalculateDocumentHeightMm(tpl, doc)
	if height <= 0 {
		t.Errorf("expected positive height, got %f", height)
	}
}

func TestCalculateDocumentHeightMm_Shape(t *testing.T) {
	tpl := &DocumentTemplate{
		Name:     "shape",
		WidthMm:  80,
		HeightMm: 30,
		Elements: []TemplateElement{
			{Type: "shape", Shape: "circle", X: 5, Y: 5, Width: 20, Height: 12},
		},
	}

	// 5 + 12 (tinggi shape) + 8 (safety margin bawaan) = 25
	if got := CalculateDocumentHeightMm(tpl, DocumentData{}); got != 25 {
		t.Errorf("shape bottom = %v, want 25", got)
	}
}

func TestCalculateTableHeightMm(t *testing.T) {
	el := TemplateElement{
		Type:       "table",
		DataKey:    "items",
		RowHeight:  6,
		ShowHeader: true,
		Columns: []TableColumn{
			{Key: "name", Title: "Name", Width: 40},
			{Key: "qty", Title: "Qty", Width: 20},
		},
	}

	doc := DocumentData{
		"items": []interface{}{
			map[string]interface{}{"name": "Item 1", "qty": "10"},
			map[string]interface{}{"name": "Item 2", "qty": "20"},
		},
	}

	height := CalculateTableHeightMm(el, doc)
	if height <= 0 {
		t.Errorf("expected positive height, got %f", height)
	}
}

func TestDocumentTemplateContentBox(t *testing.T) {
	tpl := &DocumentTemplate{
		WidthMm:  80,
		HeightMm: 30,
		PaperPaddingMm: &PaperPaddingMm{
			Top: 2, Right: 10, Bottom: 3, Left: 10,
		},
	}
	left, top, w, h := tpl.ContentBox()
	if left != 10 || top != 2 || w != 60 || h != 25 {
		t.Fatalf("ContentBox() = %v,%v,%v,%v want 10,2,60,25", left, top, w, h)
	}
}
