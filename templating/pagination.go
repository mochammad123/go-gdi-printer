package templating

import (
	"fmt"
)

// PagePlan describes one physical page in a paginated document.
type PagePlan struct {
	PageIndex     int
	PageCount     int
	TableRowStart int
	TableRowEnd   int
	TableStartY   float64
	IsLastPage    bool
	// Band master-detail flow (pagination on band + nested table).
	FlowBandMode     bool
	FlowSegmentStart int
	FlowSegmentEnd   int
}

// PlanPages splits table rows across fixed-height pages for A4 pagination.
func PlanPages(tpl *DocumentTemplate, doc DocumentData, paper Paper, measureRow func(table TemplateElement, row map[string]interface{}) float64) ([]PagePlan, error) {
	if tpl == nil {
		return nil, fmt.Errorf("template tidak valid")
	}
	if !tpl.PaginationActive(paper) {
		return []PagePlan{{PageIndex: 0, PageCount: 1, TableRowStart: 0, TableRowEnd: 0, IsLastPage: true}}, nil
	}

	flow, err := resolvePaginationFlow(tpl)
	if err != nil {
		return nil, err
	}
	if err := validatePaginationBands(tpl, flow); err != nil {
		return nil, err
	}
	if flow.IsBand() {
		return planBandFlowPagesPlain(tpl, doc, paper, flow, measureRow)
	}

	tableEl := flow.DetailTable
	regions := ResolvePrintRegions(tpl, flow)
	pl := buildPaginationLayout(tpl, flow, regions)

	dataKey := tableEl.DataKey
	if dataKey == "" {
		dataKey = "data"
	}
	rows := tableDataRows(doc, dataKey)
	if len(rows) == 0 {
		return []PagePlan{{
			PageIndex: 0, PageCount: 1, TableRowStart: 0, TableRowEnd: 0,
			TableStartY: pl.FirstPageTableStartY, IsLastPage: true,
		}}, nil
	}

	if measureRow == nil {
		measureRow = func(table TemplateElement, row map[string]interface{}) float64 {
			return measureTableRowHeightHeuristic(table, row)
		}
	}

	var plans []PagePlan
	rowIdx := 0
	for rowIdx < len(rows) {
		remaining := rows[rowIdx:]
		isFirstPage := len(plans) == 0
		tableStartY := TableStartYForPage(pl, isFirstPage)
		remainH := sumRowHeights(*tableEl, remaining, measureRow)
		avail, tailOnThisPage := tablePageAvailForChunk(pl, tableStartY, isFirstPage, remainH)
		availLast := tableAvailableHeightMm(pl, tableStartY, isFirstPage, true)

		start := rowIdx
		used := 0.0
		for rowIdx < len(rows) {
			h := measureRow(*tableEl, rows[rowIdx])
			if h <= 0 {
				h = 5.5
			}
			if used > 0 && used+h > avail+1e-6 {
				break
			}
			if used == 0 && h > avail {
				rowIdx++
				break
			}
			// Table + tail must not share one sheet when total height exceeds last-page budget.
			if !tailOnThisPage && remainH > availLast+1e-6 && remainH-used-h <= 1e-6 {
				break
			}
			used += h
			rowIdx++
		}

		plans = append(plans, PagePlan{
			TableRowStart: start,
			TableRowEnd:   rowIdx,
			TableStartY:   tableStartY,
		})
	}

	pageCount := len(plans)
	for i := range plans {
		plans[i].PageIndex = i
		plans[i].PageCount = pageCount
		plans[i].IsLastPage = i == pageCount-1
	}
	return plans, nil
}

func planBandFlowPagesPlain(
	tpl *DocumentTemplate,
	doc DocumentData,
	paper Paper,
	flow *PaginationFlow,
	measureRow func(table TemplateElement, row map[string]interface{}) float64,
) ([]PagePlan, error) {
	regions := ResolvePrintRegions(tpl, flow)
	pl := buildPaginationLayout(tpl, flow, regions)
	segments := buildFlowSegments(tpl, flow, doc, measureRow, nil)
	return PlanBandFlowPages(tpl, doc, paper, flow, pl, segments, tpl.RepeatTableHeaderOnPage())
}

func sumRowHeights(table TemplateElement, rows []map[string]interface{}, measureRow func(TemplateElement, map[string]interface{}) float64) float64 {
	total := 0.0
	for _, row := range rows {
		h := measureRow(table, row)
		if h <= 0 {
			h = 5.5
		}
		total += h
	}
	return total
}

func tableDataRows(doc DocumentData, dataKey string) []map[string]interface{} {
	raw, ok := doc[dataKey]
	if !ok {
		return nil
	}
	slice, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	out := make([]map[string]interface{}, 0, len(slice))
	for _, item := range slice {
		if m, ok := item.(map[string]interface{}); ok {
			out = append(out, m)
		}
	}
	return out
}