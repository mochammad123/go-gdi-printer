package templating

import "testing"

func TestResolvedColumnWidthsMm_scalesToTableWidth(t *testing.T) {
	el := TemplateElement{
		Width: 277,
		Columns: []TableColumn{
			{Key: "a", Width: 22},
			{Key: "b", Width: 22},
		},
	}
	widths := resolvedColumnWidthsMm(el)
	if len(widths) != 2 {
		t.Fatalf("got %v", widths)
	}
	sum := widths[0] + widths[1]
	if sum < 276.9 || sum > 277.1 {
		t.Fatalf("want sum 277, got %v", sum)
	}
}