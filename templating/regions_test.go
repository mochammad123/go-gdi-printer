package templating

import "testing"

func TestComputeContinuationTableStartY_firstPageOnlyCollapsed(t *testing.T) {
	tableY := 33.0
	tpl := &DocumentTemplate{
		WidthMm: 297, HeightMm: 210,
		Elements: []TemplateElement{
			{ID: "title", Type: "text", Y: 6, PrintRegion: PrintRegionFirstPageOnly},
			{ID: "meta", Type: "text", Y: 26, PrintRegion: PrintRegionFirstPageOnly},
			{ID: "tbl", Type: "table", Y: tableY, DataKey: "items"},
		},
	}
	table := &tpl.Elements[2]
	flow := &PaginationFlow{Kind: PaginationFlowTable, Anchor: table, DetailTable: table}
	regions := ResolvePrintRegions(tpl, flow)
	got := computeContinuationTableStartY(tpl, *table, regions)
	if got >= tableY-0.5 {
		t.Fatalf("expected continuation start below table.y, got %v", got)
	}
	if got > 6.5 {
		t.Fatalf("expected near top margin y=6, got %v", got)
	}
}

func TestComputeContinuationTableStartY_repeatingPageHeader(t *testing.T) {
	tableY := 33.0
	tpl := &DocumentTemplate{
		WidthMm: 297, HeightMm: 210,
		Elements: []TemplateElement{
			{ID: "hdr", Type: "text", Y: 6, Height: 8, PrintRegion: PrintRegionPageHeader},
			{ID: "once", Type: "text", Y: 16, PrintRegion: PrintRegionFirstPageOnly},
			{ID: "tbl", Type: "table", Y: tableY, DataKey: "items"},
		},
	}
	table := &tpl.Elements[2]
	flow := &PaginationFlow{Kind: PaginationFlowTable, Anchor: table, DetailTable: table}
	regions := ResolvePrintRegions(tpl, flow)
	got := computeContinuationTableStartY(tpl, *table, regions)
	want := elementBottomMm(tpl.Elements[0]) + continuationHeaderGapMm
	if got < want-0.1 || got > want+0.1 {
		t.Fatalf("expected continuation below pageHeader bottom %v, got %v", want, got)
	}
}

func TestBuildPaginationLayout_tailBlockHeight(t *testing.T) {
	tpl := &DocumentTemplate{
		WidthMm: 297, HeightMm: 210,
		Elements: []TemplateElement{
			{ID: "tbl", Type: "table", Y: 33, DataKey: "items"},
			{ID: "sig", Type: "text", Y: 168, Height: 8, PrintRegion: PrintRegionLastPageOnly},
			{ID: "sig2", Type: "text", Y: 182, Height: 8, PrintRegion: PrintRegionLastPageOnly},
			{ID: "ftr", Type: "text", Y: 199, PrintRegion: PrintRegionPageFooter},
		},
	}
	table := &tpl.Elements[0]
	flow := &PaginationFlow{Kind: PaginationFlowTable, Anchor: table, DetailTable: table}
	regions := ResolvePrintRegions(tpl, flow)
	pl := buildPaginationLayout(tpl, flow, regions)
	if pl.TailAnchorY != 168 {
		t.Fatalf("tail anchor: got %v", pl.TailAnchorY)
	}
	if pl.TailBlockHeightMm < 14 || pl.TailBlockHeightMm > 30 {
		t.Fatalf("unexpected tail height %v", pl.TailBlockHeightMm)
	}
}

func TestBuildPaginationLayout_tailGapFromTable(t *testing.T) {
	tpl := &DocumentTemplate{
		WidthMm: 297, HeightMm: 210,
		Elements: []TemplateElement{
			{ID: "tbl", Type: "table", Y: 33, Height: 22.2, DataKey: "items"},
			{ID: "sig", Type: "text", Y: 67, PrintRegion: PrintRegionLastPageOnly},
			{ID: "ftr", Type: "text", Y: 199, PrintRegion: PrintRegionPageFooter},
		},
	}
	table := &tpl.Elements[0]
	flow := &PaginationFlow{Kind: PaginationFlowTable, Anchor: table, DetailTable: table}
	regions := ResolvePrintRegions(tpl, flow)
	pl := buildPaginationLayout(tpl, flow, regions)
	wantGap := 67.0 - (33.0 + 22.2)
	if pl.TailGapFromTableMm < wantGap-0.05 || pl.TailGapFromTableMm > wantGap+0.05 {
		t.Fatalf("tail gap: want ~%v, got %v", wantGap, pl.TailGapFromTableMm)
	}
}