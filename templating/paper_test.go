package templating

import "testing"

func TestResolvePaper_A4Portrait(t *testing.T) {
	tpl := &DocumentTemplate{PaperSize: "A4"}
	paper, err := ResolvePaper(tpl, "", "")
	if err != nil {
		t.Fatalf("ResolvePaper error: %v", err)
	}
	if paper.WidthMm != 210 || paper.HeightMm != 297 {
		t.Errorf("size = %vx%v, want 210x297", paper.WidthMm, paper.HeightMm)
	}
	if !paper.Standard {
		t.Error("A4 should be standard")
	}
}

func TestResolvePaper_A4LandscapeOverride(t *testing.T) {
	tpl := &DocumentTemplate{PaperSize: "A4", Orientation: "portrait"}
	paper, err := ResolvePaper(tpl, "a4", "landscape")
	if err != nil {
		t.Fatalf("ResolvePaper error: %v", err)
	}
	if paper.WidthMm != 297 || paper.HeightMm != 210 {
		t.Errorf("size = %vx%v, want 297x210", paper.WidthMm, paper.HeightMm)
	}
	if paper.Orientation != OrientationLandscape {
		t.Errorf("orientation = %v, want landscape", paper.Orientation)
	}
}

func TestResolvePaper_Custom(t *testing.T) {
	tpl := &DocumentTemplate{WidthMm: 80, HeightMm: 30, AutoHeight: true}
	paper, err := ResolvePaper(tpl, "", "")
	if err != nil {
		t.Fatalf("ResolvePaper error: %v", err)
	}
	if paper.Standard {
		t.Error("custom must not be standard")
	}
	if paper.WidthMm != 80 || paper.HeightMm != 30 {
		t.Errorf("size = %vx%v, want 80x30", paper.WidthMm, paper.HeightMm)
	}

	applied := ApplyPaper(tpl, paper)
	if !applied.AutoHeight {
		t.Error("custom template should keep auto_height")
	}
	if applied == tpl {
		t.Error("ApplyPaper should return a copy")
	}
}

func TestResolvePaper_A4DisablesAutoHeight(t *testing.T) {
	tpl := &DocumentTemplate{PaperSize: "A4", AutoHeight: true}
	paper, err := ResolvePaper(tpl, "", "")
	if err != nil {
		t.Fatalf("ResolvePaper error: %v", err)
	}
	applied := ApplyPaper(tpl, paper)
	if applied.AutoHeight {
		t.Error("A4 must force auto_height = false")
	}
}

func TestResolvePaper_Invalid(t *testing.T) {
	if _, err := ResolvePaper(&DocumentTemplate{PaperSize: "B5"}, "", ""); err == nil {
		t.Error("expected error for unsupported paper size")
	}
	if _, err := ResolvePaper(&DocumentTemplate{PaperSize: "A4"}, "", "diagonal"); err == nil {
		t.Error("expected error for invalid orientation")
	}
	if _, err := ResolvePaper(&DocumentTemplate{}, "", ""); err == nil {
		t.Error("expected error for custom template without dimensions")
	}
}
