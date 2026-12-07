package printer

import (
	"testing"
)

func TestPrintRequest_GetPrinterName(t *testing.T) {
	tests := []struct {
		name     string
		req      PrintRequest
		expected string
	}{
		{"snake_case", PrintRequest{PrinterNameSnake: "My Printer"}, "My Printer"},
		{"PascalCase", PrintRequest{PrinterName: "My Printer"}, "My Printer"},
		{"snake_case priority", PrintRequest{PrinterNameSnake: "Snake", PrinterName: "Pascal"}, "Snake"},
		{"empty", PrintRequest{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.req.GetPrinterName()
			if result != tt.expected {
				t.Errorf("GetPrinterName() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestPrintRequest_GetTemplateName(t *testing.T) {
	tests := []struct {
		name     string
		req      PrintRequest
		expected string
	}{
		{"snake_case", PrintRequest{TemplateNameSnake: "template1"}, "template1"},
		{"TemplateName", PrintRequest{TemplateName: "template2"}, "template2"},
		{"Template (legacy)", PrintRequest{Template: "template3"}, "template3"},
		{"priority snake_case", PrintRequest{TemplateNameSnake: "snake", TemplateName: "pascal", Template: "legacy"}, "snake"},
		{"empty", PrintRequest{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.req.GetTemplateName()
			if result != tt.expected {
				t.Errorf("GetTemplateName() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestPrintRequest_GetTemplateDir(t *testing.T) {
	tests := []struct {
		name     string
		req      PrintRequest
		expected string
	}{
		{"snake_case", PrintRequest{TemplateDirSnake: "/path/to/templates"}, "/path/to/templates"},
		{"PascalCase", PrintRequest{TemplateDir: "/path/to/templates"}, "/path/to/templates"},
		{"priority snake_case", PrintRequest{TemplateDirSnake: "snake", TemplateDir: "pascal"}, "snake"},
		{"empty", PrintRequest{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.req.GetTemplateDir()
			if result != tt.expected {
				t.Errorf("GetTemplateDir() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestPrintRequest_GetMode(t *testing.T) {
	tests := []struct {
		name     string
		req      PrintRequest
		expected string
	}{
		{"snake_case label", PrintRequest{ModeSnake: "label"}, "label"},
		{"snake_case receipt", PrintRequest{ModeSnake: "receipt"}, "receipt"},
		{"PascalCase", PrintRequest{Mode: "LABEL"}, "label"},
		{"case insensitive", PrintRequest{ModeSnake: "ReCeIpT"}, "receipt"},
		{"empty defaults to empty", PrintRequest{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.req.GetMode()
			if result != tt.expected {
				t.Errorf("GetMode() = %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestPrintRequest_GetAutoHeight(t *testing.T) {
	tests := []struct {
		name       string
		req        PrintRequest
		defaultVal bool
		expected   bool
	}{
		{"mode receipt forces true", PrintRequest{ModeSnake: "receipt"}, false, true},
		{"mode label forces false", PrintRequest{ModeSnake: "label"}, true, false},
		{"snake_case true", PrintRequest{AutoHeightSnake: boolPtr(true)}, false, true},
		{"snake_case false", PrintRequest{AutoHeightSnake: boolPtr(false)}, true, false},
		{"PascalCase true", PrintRequest{AutoHeight: boolPtr(true)}, false, true},
		{"PascalCase false", PrintRequest{AutoHeight: boolPtr(false)}, true, false},
		{"default used when none set", PrintRequest{}, true, true},
		{"snake_case priority over PascalCase", PrintRequest{AutoHeightSnake: boolPtr(true), AutoHeight: boolPtr(false)}, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.req.GetAutoHeight(tt.defaultVal)
			if result != tt.expected {
				t.Errorf("GetAutoHeight(%v) = %v, want %v", tt.defaultVal, result, tt.expected)
			}
		})
	}
}

func TestPrintRequest_GetAutoCut(t *testing.T) {
	tests := []struct {
		name       string
		req        PrintRequest
		defaultVal bool
		expected   bool
	}{
		{"mode label forces false", PrintRequest{ModeSnake: "label"}, true, false},
		{"snake_case true", PrintRequest{AutoCutSnake: boolPtr(true)}, false, true},
		{"snake_case false", PrintRequest{AutoCutSnake: boolPtr(false)}, true, false},
		{"PascalCase true", PrintRequest{AutoCut: boolPtr(true)}, false, true},
		{"default used when none set", PrintRequest{}, true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.req.GetAutoCut(tt.defaultVal)
			if result != tt.expected {
				t.Errorf("GetAutoCut(%v) = %v, want %v", tt.defaultVal, result, tt.expected)
			}
		})
	}
}

func TestPrintRequest_GetData(t *testing.T) {
	tests := []struct {
		name     string
		req      PrintRequest
		expected int
	}{
		{"snake_case", PrintRequest{DataSnake: []DocumentData{{"a": 1}, {"b": 2}}}, 2},
		{"PascalCase", PrintRequest{Data: []DocumentData{{"a": 1}}}, 1},
		{"snake_case priority", PrintRequest{DataSnake: []DocumentData{{"a": 1}}, Data: []DocumentData{{"b": 2}, {"c": 3}}}, 1},
		{"empty", PrintRequest{}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.req.GetData()
			if len(result) != tt.expected {
				t.Errorf("GetData() len = %d, want %d", len(result), tt.expected)
			}
		})
	}
}

func boolPtr(b bool) *bool {
	return &b
}

func TestPrintRequest_HasInlineTemplate(t *testing.T) {
	if (&PrintRequest{}).HasInlineTemplate() {
		t.Fatal("expected false for empty request")
	}
	req := PrintRequest{TemplateJSONSnake: []byte(`{"name":"x","width_mm":80,"height_mm":30,"elements":[]}`)}
	if !req.HasInlineTemplate() {
		t.Fatal("expected true for template_json snake_case")
	}
}

func TestPrintRequest_ParseInlineTemplate(t *testing.T) {
	req := PrintRequest{TemplateJSONSnake: []byte(`not-json`)}
	if _, err := req.ParseInlineTemplate(); err == nil {
		t.Fatal("expected parse error")
	}
}
