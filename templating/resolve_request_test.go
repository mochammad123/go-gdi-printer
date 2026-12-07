package templating

import (
	"encoding/json"
	"strings"
	"testing"
)

const minimalInlineLabel = `{
  "name": "inline_test",
  "width_mm": 80,
  "height_mm": 30,
  "elements": [
    {"id": "t1", "type": "text", "x": 2, "y": 2, "text": "{{nama}}", "fontSize": 10}
  ]
}`

func TestResolveTemplateFromRequest_InlineValid(t *testing.T) {
	tpl, err := ResolveTemplateFromRequest("ignored.json", json.RawMessage(minimalInlineLabel), SourceSpec{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tpl.Name != "inline_test" || tpl.WidthMm != 80 {
		t.Fatalf("unexpected tpl: %+v", tpl)
	}
}

func TestResolveTemplateFromRequest_InlineInvalid(t *testing.T) {
	_, err := ResolveTemplateFromRequest("ignored", json.RawMessage(`{"width_mm":80}`), SourceSpec{})
	if err == nil || !strings.Contains(err.Error(), "template_json tidak valid") {
		t.Fatalf("expected invalid template_json error, got: %v", err)
	}
}

func TestResolveTemplateFromRequest_NameOnly(t *testing.T) {
	tpl, err := ResolveTemplateFromRequest("label_test", nil, SourceSpec{Kind: "local"})
	if err != nil {
		t.Skipf("label_test tidak tersedia di lingkungan ini: %v", err)
	}
	if tpl == nil || tpl.WidthMm <= 0 {
		t.Fatalf("expected loaded template, got %+v", tpl)
	}
}

func TestResolveTemplateFromRequest_InlineWinsOverName(t *testing.T) {
	tpl, err := ResolveTemplateFromRequest("__missing_template__.json", json.RawMessage(minimalInlineLabel), SourceSpec{Kind: "local"})
	if err != nil {
		t.Fatalf("inline should win without loading disk: %v", err)
	}
	if tpl.Name != "inline_test" {
		t.Fatalf("expected inline name, got %q", tpl.Name)
	}
}