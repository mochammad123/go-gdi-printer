package templating

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func inlineTemplateJSONPresent(raw json.RawMessage) bool {
	b := bytes.TrimSpace(raw)
	return len(b) > 0 && !bytes.Equal(b, []byte("null"))
}

// ParseTemplateJSON decodes inline template JSON and validates paper dimensions.
func ParseTemplateJSON(data json.RawMessage) (*DocumentTemplate, error) {
	trimmed := bytes.TrimSpace(data)
	trimmed = bytes.TrimPrefix(trimmed, []byte("\xef\xbb\xbf"))
	var tpl DocumentTemplate
	if err := json.Unmarshal(trimmed, &tpl); err != nil {
		return nil, fmt.Errorf("template_json tidak valid: %w", err)
	}
	if err := tpl.ValidatePaper(); err != nil {
		return nil, fmt.Errorf("template_json tidak valid: %v", err)
	}
	return &tpl, nil
}

// ResolveTemplateFromRequest loads inline template_json when present; otherwise loads by name/spec.
func ResolveTemplateFromRequest(templateName string, inlineJSON json.RawMessage, spec SourceSpec) (*DocumentTemplate, error) {
	if inlineTemplateJSONPresent(inlineJSON) {
		return ParseTemplateJSON(inlineJSON)
	}
	return LoadTemplateWithSpec(templateName, spec)
}