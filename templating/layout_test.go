package templating

import "testing"

func TestComputeLayout_MultipleTables(t *testing.T) {
	tpl := &DocumentTemplate{
		Elements: []TemplateElement{
			{ID: "t1", Type: "table", Y: 10, Height: 10, DataKey: "master"},
			{ID: "label", Type: "text", Y: 23, Text: "{{x}}"},
			{ID: "t2", Type: "table", Y: 25, Height: 10, DataKey: "detail"},
			{ID: "footer", Type: "text", Y: 40, Text: "footer"},
		},
	}

	heights := map[string]float64{"t1": 20, "t2": 40}
	layout := ComputeLayout(tpl, DocumentData{}, func(el TemplateElement) float64 {
		return heights[el.ID]
	})

	if got := layout.TableOffset("t1"); got != 0 {
		t.Errorf("TableOffset(t1) = %v, want 0", got)
	}
	if got := layout.TableOffset("t2"); got != 10 {
		t.Errorf("TableOffset(t2) = %v, want 10", got)
	}
	if got := layout.ShiftForY(23); got != 10 {
		t.Errorf("ShiftForY(23) = %v, want 10", got)
	}
	if got := layout.ShiftForY(40); got != 40 {
		t.Errorf("ShiftForY(40) = %v, want 40", got)
	}
}

func TestComputeLayout_TableNeverShrinks(t *testing.T) {
	tpl := &DocumentTemplate{
		Elements: []TemplateElement{
			{ID: "t1", Type: "table", Y: 10, Height: 10},
			{ID: "footer", Type: "text", Y: 30, Text: "footer"},
		},
	}

	layout := ComputeLayout(tpl, DocumentData{}, func(el TemplateElement) float64 {
		return 4
	})

	if got := layout.ShiftForY(30); got != 0 {
		t.Errorf("ShiftForY(30) = %v, want 0", got)
	}
}

func TestComputeLayout_BandAndTable(t *testing.T) {
	tpl := &DocumentTemplate{
		Elements: []TemplateElement{
			{ID: "band1", Type: "band", Y: 5, Height: 8, DataKey: "items"},
			{ID: "t1", Type: "table", Y: 40, Height: 10},
			{ID: "footer", Type: "text", Y: 60, Text: "footer"},
		},
	}

	doc := DocumentData{
		"items": []interface{}{
			map[string]interface{}{"a": "1"},
			map[string]interface{}{"a": "2"},
			map[string]interface{}{"a": "3"},
		},
	}

	layout := ComputeLayout(tpl, doc, func(el TemplateElement) float64 {
		return 20
	})

	if got := layout.TableOffset("t1"); got != 16 {
		t.Errorf("TableOffset(t1) = %v, want 16", got)
	}
	if got := layout.ShiftForY(60); got != 26 {
		t.Errorf("ShiftForY(60) = %v, want 26", got)
	}
}
