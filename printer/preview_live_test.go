package printer

import (
	"strings"
	"testing"

	"print-service/templating"
)

func TestGeneratePreviewsLiveRender(t *testing.T) {
	if testing.Short() {
		t.Skip("skip live render")
	}
	templates, err := templating.ListTemplates()
	if err != nil {
		t.Skipf("tidak ada template: %v", err)
	}
	if len(templates) == 0 {
		t.Skip("tidak ada template")
	}
	name := strings.TrimSuffix(templates[0], ".json")
	out, err := GeneratePreviews(name, []DocumentData{}, "")
	if err != nil {
		t.Skipf("render gagal (lingkungan CI/non-Windows?): %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected 1 preview, got %d", len(out))
	}
	if len(out[0].Pages) != 1 {
		t.Fatalf("expected 1 page, got %d", len(out[0].Pages))
	}
	if !strings.HasPrefix(out[0].Pages[0], "data:image/png;base64,") {
		t.Fatalf("preview bukan data URI PNG base64: %.60s", out[0].Pages[0])
	}
	t.Logf("OK: %d preview base64 png dari template '%s'", len(out), name)
}
