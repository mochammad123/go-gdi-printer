package templating

import (
	"testing"
)

func testFormulirTpl() *DocumentTemplate {
	return &DocumentTemplate{
		Name:     "test",
		WidthMm:  297,
		HeightMm: 210,
		Pagination: PaginationConfig{
			Enabled:        true,
			TableElementID: "items_tbl",
		},
		Elements: []TemplateElement{
			{ID: "hdr", Type: "text", Y: 6, PrintRegion: PrintRegionPageHeader},
			{ID: "items_tbl", Type: "table", Y: 33, RowHeight: 6, ShowHeader: true, FullBorder: true, DataKey: "items",
				Columns: []TableColumn{{Key: "a", Title: "A", Width: 50}}},
			{ID: "sig", Type: "text", Y: 67.5, PrintRegion: PrintRegionLastPageOnly},
			{ID: "ftr", Type: "text", Y: 199, PrintRegion: PrintRegionPageFooter},
		},
	}
}

func TestPlanPages_emptyRows(t *testing.T) {
	tpl := testFormulirTpl()
	paper := Paper{Standard: true, HeightMm: 210}
	plans, err := PlanPages(tpl, DocumentData{"items": []interface{}{}}, paper, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 || !plans[0].IsLastPage {
		t.Fatalf("expected single empty page, got %+v", plans)
	}
}

func TestPlanPages_singlePage(t *testing.T) {
	tpl := testFormulirTpl()
	paper := Paper{Standard: true, HeightMm: 210}
	items := []interface{}{
		map[string]interface{}{"a": "1"},
		map[string]interface{}{"a": "2"},
	}
	plans, err := PlanPages(tpl, DocumentData{"items": items}, paper, func(table TemplateElement, row map[string]interface{}) float64 {
		return 6.0
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 {
		t.Fatalf("expected 1 page, got %d: %+v", len(plans), plans)
	}
	if plans[0].TableRowEnd-plans[0].TableRowStart != 2 {
		t.Fatalf("expected 2 rows, got %+v", plans[0])
	}
}

func TestPlanPages_multiPage(t *testing.T) {
	tpl := testFormulirTpl()
	paper := Paper{Standard: true, HeightMm: 210}
	items := make([]interface{}, 40)
	for i := range items {
		items[i] = map[string]interface{}{"a": "x"}
	}
	plans, err := PlanPages(tpl, DocumentData{"items": items}, paper, func(table TemplateElement, row map[string]interface{}) float64 {
		return 6.0
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) < 2 {
		t.Fatalf("expected multiple pages, got %d", len(plans))
	}
	totalRows := 0
	for i, p := range plans {
		totalRows += p.TableRowEnd - p.TableRowStart
		if p.PageIndex != i {
			t.Fatalf("bad page index %d", i)
		}
		if i == len(plans)-1 && !p.IsLastPage {
			t.Fatal("last plan must be IsLastPage")
		}
	}
	if totalRows != 40 {
		t.Fatalf("expected 40 rows across pages, got %d", totalRows)
	}
}

func TestPlanPages_continuationTableStartY(t *testing.T) {
	tpl := &DocumentTemplate{
		WidthMm: 297, HeightMm: 210,
		Pagination: PaginationConfig{Enabled: true, TableElementID: "items_tbl"},
		Elements: []TemplateElement{
			{ID: "meta", Type: "text", Y: 6, PrintRegion: PrintRegionFirstPageOnly},
			{ID: "items_tbl", Type: "table", Y: 33, RowHeight: 6, ShowHeader: true, FullBorder: true, DataKey: "items",
				Columns: []TableColumn{{Key: "a", Title: "A", Width: 50}}},
			{ID: "ftr", Type: "text", Y: 199, PrintRegion: PrintRegionPageFooter},
		},
	}
	paper := Paper{Standard: true, HeightMm: 210}
	items := make([]interface{}, 60)
	for i := range items {
		items[i] = map[string]interface{}{"a": "x"}
	}
	plans, err := PlanPages(tpl, DocumentData{"items": items}, paper, func(table TemplateElement, row map[string]interface{}) float64 {
		return 6.0
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) < 2 {
		t.Fatalf("expected multiple pages, got %d", len(plans))
	}
	if plans[0].TableStartY < 32.5 || plans[0].TableStartY > 33.5 {
		t.Fatalf("page 1 table start should be design Y (~33), got %v", plans[0].TableStartY)
	}
	if plans[1].TableStartY >= 33-0.5 {
		t.Fatalf("page 2 table start should rise after firstPageOnly header, got %v", plans[1].TableStartY)
	}
	if len(plans) < 3 {
		t.Fatalf("expected at least 3 pages for continuation test, got %d", len(plans))
	}
	p0Rows := plans[0].TableRowEnd - plans[0].TableRowStart
	p1Rows := plans[1].TableRowEnd - plans[1].TableRowStart
	if p1Rows <= p0Rows {
		t.Fatalf("continuation page should fit more rows than first page: p0=%d p1=%d", p0Rows, p1Rows)
	}
}

func TestPlanPages_reservesTailWhenAllRowsFitOneSheet(t *testing.T) {
	tpl := &DocumentTemplate{
		WidthMm: 297, HeightMm: 210,
		Pagination: PaginationConfig{Enabled: true, TableElementID: "items_tbl"},
		Elements: []TemplateElement{
			{ID: "items_tbl", Type: "table", Y: 33, Height: 22.2, RowHeight: 6, ShowHeader: true, FullBorder: true, DataKey: "items",
				Columns: []TableColumn{{Key: "a", Title: "A", Width: 50}}},
			{ID: "sig", Type: "text", Y: 67, Height: 8, PrintRegion: PrintRegionLastPageOnly},
			{ID: "sig2", Type: "text", Y: 90, Height: 8, PrintRegion: PrintRegionLastPageOnly},
			{ID: "ftr", Type: "text", Y: 199, PrintRegion: PrintRegionPageFooter},
		},
	}
	paper := Paper{Standard: true, HeightMm: 210}
	items := make([]interface{}, 25)
	for i := range items {
		items[i] = map[string]interface{}{"a": "x"}
	}
	plans, err := PlanPages(tpl, DocumentData{"items": items}, paper, func(table TemplateElement, row map[string]interface{}) float64 {
		return 6.0
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) < 2 {
		t.Fatalf("expected >=2 pages when 25 rows need tail reserve on last sheet, got %d: %+v", len(plans), plans)
	}
	if !plans[len(plans)-1].IsLastPage {
		t.Fatal("final plan must be last page")
	}
	totalRows := 0
	for _, p := range plans {
		totalRows += p.TableRowEnd - p.TableRowStart
	}
	if totalRows != 25 {
		t.Fatalf("expected 25 rows across pages, got %d", totalRows)
	}
	p0 := plans[0].TableRowEnd - plans[0].TableRowStart
	if p0 < 20 {
		t.Fatalf("page 1 should pack most rows to footer, got %d rows on page 1", p0)
	}
}

func TestPaginationInactive(t *testing.T) {
	tpl := testFormulirTpl()
	tpl.Pagination.Enabled = false
	paper := Paper{Standard: true, HeightMm: 210}
	plans, err := PlanPages(tpl, DocumentData{}, paper, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 {
		t.Fatal("inactive pagination should return single placeholder plan")
	}
}