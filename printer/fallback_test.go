package printer

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestIsPDFPrinter(t *testing.T) {
	cases := map[string]bool{
		"Microsoft Print to PDF": true,
		"PDFCreator":             true,
		"ZDesigner GC420t":       false,
		"":                       false,
	}
	for name, want := range cases {
		if got := IsPDFPrinter(name); got != want {
			t.Errorf("IsPDFPrinter(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestResolveOutputPath_OutputFile(t *testing.T) {
	dir := t.TempDir()
	want := filepath.Join(dir, "hasil.pdf")
	req := &PrintRequest{OutputFileSnake: want}

	got, err := resolveOutputPath(req, "Faktur A4")
	if err != nil {
		t.Fatalf("resolveOutputPath error: %v", err)
	}
	if got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
}

func TestResolveOutputPath_OutputDirAutoName(t *testing.T) {
	dir := t.TempDir()
	req := &PrintRequest{OutputDirSnake: dir}

	got, err := resolveOutputPath(req, "Faktur A4 / Test")
	if err != nil {
		t.Fatalf("resolveOutputPath error: %v", err)
	}
	if filepath.Dir(got) != dir {
		t.Errorf("dir = %q, want %q", filepath.Dir(got), dir)
	}
	if !strings.HasPrefix(filepath.Base(got), "Faktur_A4_Test_") {
		t.Errorf("filename = %q, want sanitized template prefix", filepath.Base(got))
	}
	if filepath.Ext(got) != ".pdf" {
		t.Errorf("extension = %q, want .pdf", filepath.Ext(got))
	}
}

func TestGetAskOutputPath(t *testing.T) {
	yes, no := true, false
	if !(&PrintRequest{}).GetAskOutputPath(true) {
		t.Error("default true should be used")
	}
	if (&PrintRequest{}).GetAskOutputPath(false) {
		t.Error("default false should be used")
	}
	if !(&PrintRequest{AskOutputPathSnake: &yes}).GetAskOutputPath(false) {
		t.Error("snake_case true should win")
	}
	if (&PrintRequest{AskOutputPathSnake: &no, AskOutputPath: &yes}).GetAskOutputPath(true) {
		t.Error("snake_case false should win")
	}
	if !(&PrintRequest{AskOutputPath: &yes}).GetAskOutputPath(false) {
		t.Error("PascalCase true should win")
	}
}

func TestGetFallbackToPDF(t *testing.T) {
	yes, no := true, false
	if got := (&PrintRequest{}).GetFallbackToPDF(true); !got {
		t.Error("default true should be used")
	}
	if got := (&PrintRequest{FallbackToPDFSnake: &no}).GetFallbackToPDF(true); got {
		t.Error("snake_case false should win")
	}
	if got := (&PrintRequest{FallbackToPDF: &yes}).GetFallbackToPDF(false); !got {
		t.Error("PascalCase true should win")
	}
}
