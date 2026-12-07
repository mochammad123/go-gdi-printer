package templating

import "testing"

func testBandFormulirTpl() *DocumentTemplate {
	return &DocumentTemplate{
		Name:     "band test",
		WidthMm:  297,
		HeightMm: 210,
		Pagination: PaginationConfig{
			Enabled:        true,
			TableElementID: "item_band",
		},
		Elements: []TemplateElement{
			{ID: "title", Type: "text", Y: 6, PrintRegion: PrintRegionFirstPageOnly},
			{ID: "item_band", Type: "band", Y: 26, Height: 28, DataKey: "items", PrintRegion: PrintRegionFlow},
			{ID: "meta_nama", Type: "text", Y: 26, BandID: "item_band", Text: "Nama Barang : {{nama_barang}}"},
			{ID: "penawaran_tbl", Type: "table", Y: 32, BandID: "item_band", DataKey: "penawaran", RowHeight: 6, ShowHeader: true, FullBorder: true,
				Columns: []TableColumn{{Key: "supplier", Title: "Supplier", Width: 40}}},
			{ID: "sig", Type: "text", Y: 67, PrintRegion: PrintRegionLastPageOnly},
			{ID: "ftr", Type: "text", Y: 199, PrintRegion: PrintRegionPageFooter},
		},
	}
}

func TestPlanBandFlowPages_twoItems(t *testing.T) {
	tpl := testBandFormulirTpl()
	paper := Paper{Standard: true, HeightMm: 210}
	doc := DocumentData{
		"items": []interface{}{
			map[string]interface{}{
				"nama_barang": "A",
				"penawaran":   []interface{}{map[string]interface{}{"supplier": "S1"}},
			},
			map[string]interface{}{
				"nama_barang": "B",
				"penawaran":   []interface{}{map[string]interface{}{"supplier": "S2"}},
			},
		},
	}
	plans, err := PlanPages(tpl, doc, paper, func(table TemplateElement, row map[string]interface{}) float64 {
		return 6.0
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) < 1 {
		t.Fatalf("expected plans, got %+v", plans)
	}
	if !plans[0].FlowBandMode {
		t.Fatal("expected band flow mode")
	}
	totalSegs := 0
	for _, p := range plans {
		totalSegs += p.FlowSegmentEnd - p.FlowSegmentStart
	}
	if totalSegs < 4 {
		t.Fatalf("expected at least 4 segments across pages, got %d", totalSegs)
	}
}

func TestPlanBandFlowPages_manyRowsMultiPage(t *testing.T) {
	tpl := testBandFormulirTpl()
	paper := Paper{Standard: true, HeightMm: 210}
	offers := make([]interface{}, 35)
	for i := range offers {
		offers[i] = map[string]interface{}{"supplier": "X"}
	}
	doc := DocumentData{
		"items": []interface{}{
			map[string]interface{}{
				"nama_barang": "Long",
				"penawaran":   offers,
			},
		},
	}
	plans, err := PlanPages(tpl, doc, paper, func(table TemplateElement, row map[string]interface{}) float64 {
		return 6.0
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) < 2 {
		t.Fatalf("expected multiple pages, got %d", len(plans))
	}
	if plans[0].FlowSegmentStart != 0 {
		t.Fatalf("first page should start at segment 0")
	}
	// Item header only once at start of item (segment 0 on page 1).
	flow, err := resolvePaginationFlow(tpl)
	if err != nil {
		t.Fatal(err)
	}
	segments := buildFlowSegments(tpl, flow, doc, func(table TemplateElement, row map[string]interface{}) float64 {
		return 6.0
	}, nil)
	itemHeaderCount := 0
	for _, s := range segments {
		if s.Kind == FlowSegItemHeader {
			itemHeaderCount++
		}
	}
	if itemHeaderCount != 1 {
		t.Fatalf("want 1 itemHeader segment, got %d", itemHeaderCount)
	}
}

func TestBuildFlowSegments_itemHeaderRespectsTableYOffset(t *testing.T) {
	tpl := testBandFormulirTpl()
	flow, err := resolvePaginationFlow(tpl)
	if err != nil {
		t.Fatal(err)
	}
	var bandY, tableY float64
	for _, el := range tpl.Elements {
		if el.ID == "item_band" {
			bandY = el.Y
		}
		if el.ID == "penawaran_tbl" {
			tableY = el.Y
		}
	}
	wantMin := tableY - bandY
	doc := DocumentData{
		"items": []interface{}{
			map[string]interface{}{
				"nama_barang": "A",
				"penawaran":   []interface{}{map[string]interface{}{"supplier": "S1"}},
			},
		},
	}
	segments := buildFlowSegments(tpl, flow, doc, func(table TemplateElement, row map[string]interface{}) float64 {
		return 6.0
	}, nil)
	if len(segments) == 0 {
		t.Fatal("expected segments")
	}
	if segments[0].Kind != FlowSegItemHeader {
		t.Fatalf("first segment want itemHeader, got %s", segments[0].Kind)
	}
	if segments[0].HeightMm+1e-6 < wantMin {
		t.Fatalf("itemHeader HeightMm %.2f want >= table offset %.2f", segments[0].HeightMm, wantMin)
	}
}

func TestResolvePaginationFlow_bandRequiresDetailTable(t *testing.T) {
	tpl := &DocumentTemplate{
		Pagination: PaginationConfig{Enabled: true, TableElementID: "b1"},
		Elements: []TemplateElement{
			{ID: "b1", Type: "band", Y: 10, Height: 8, DataKey: "items"},
			{ID: "t", Type: "text", Y: 10, BandID: "b1", Text: "x"},
		},
	}
	_, err := resolvePaginationFlow(tpl)
	if err == nil {
		t.Fatal("expected error for band without detail table")
	}
}