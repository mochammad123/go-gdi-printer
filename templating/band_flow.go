package templating

import (
	"fmt"
	"strings"

	"print-service/winapi"
)

// PaginationFlowKind identifies the paginated flow anchor type.
type PaginationFlowKind int

const (
	PaginationFlowTable PaginationFlowKind = iota
	PaginationFlowBand
)

// PaginationFlow describes the element that owns A4 pagination flow.
type PaginationFlow struct {
	Kind               PaginationFlowKind
	Anchor             *TemplateElement
	DetailTable        *TemplateElement
	Band               *TemplateElement
	BandHeaderChildren []TemplateElement
}

func (pf *PaginationFlow) IsBand() bool {
	return pf != nil && pf.Kind == PaginationFlowBand
}

// Flow segment kinds for band master-detail pagination.
const (
	FlowSegItemHeader  = "itemHeader"
	FlowSegTableHeader = "tableHeader"
	FlowSegTableRow    = "tableRow"
	FlowSegItemGap     = "itemGap"
)

func bandItemGapMm(band *TemplateElement) float64 {
	if band == nil || band.ItemGapMm <= 0 {
		return 0
	}
	return band.ItemGapMm
}

// FlowSegment is one atomic vertical block in band flow pagination.
type FlowSegment struct {
	Kind      string
	ItemIndex int
	RowIndex  int
	HeightMm  float64
}

// bandDesignHeight returns the design-time band box height.
func bandDesignHeight(band *TemplateElement) float64 {
	h := band.Height
	if h <= 0 {
		h = defaultBandDesignHeightMm
	}
	return h
}

// collectBandChildren returns non-band elements belonging to the band (same rules as render).
func collectBandChildren(tpl *DocumentTemplate, band *TemplateElement) []TemplateElement {
	if band == nil {
		return nil
	}
	bh := bandDesignHeight(band)
	var children []TemplateElement
	for _, el := range tpl.Elements {
		if el.ID == band.ID || el.Type == "band" {
			continue
		}
		if el.BandID == band.ID || (el.Y >= band.Y && el.Y < band.Y+bh) {
			children = append(children, el)
		}
	}
	return children
}

func bandChildIsTable(el TemplateElement) bool {
	return el.Type == "table"
}

// resolvePaginationFlow resolves pagination.tableElementId to a table or band flow anchor.
func resolvePaginationFlow(tpl *DocumentTemplate) (*PaginationFlow, error) {
	if tpl == nil {
		return nil, fmt.Errorf("template tidak valid")
	}
	targetID := strings.TrimSpace(tpl.Pagination.TableElementID)

	var target *TemplateElement
	var tables []*TemplateElement
	var bands []*TemplateElement

	for i := range tpl.Elements {
		el := &tpl.Elements[i]
		switch el.Type {
		case "table":
			tables = append(tables, el)
		case "band":
			bands = append(bands, el)
		}
		if targetID != "" && el.ID == targetID {
			target = el
		}
	}

	if targetID != "" {
		if target == nil {
			return nil, fmt.Errorf("pagination.tableElementId '%s' tidak ditemukan", targetID)
		}
		return paginationFlowFromElement(tpl, target)
	}

	// Auto-resolve when target omitted
	if len(tables)+len(bands) == 0 {
		return nil, fmt.Errorf("pagination membutuhkan minimal satu elemen table atau band")
	}
	if len(tables)+len(bands) > 1 {
		return nil, fmt.Errorf("pagination.tableElementId wajib diisi jika template memiliki lebih dari satu table/band")
	}
	if len(bands) == 1 {
		return paginationFlowFromElement(tpl, bands[0])
	}
	return paginationFlowFromElement(tpl, tables[0])
}

func paginationFlowFromElement(tpl *DocumentTemplate, el *TemplateElement) (*PaginationFlow, error) {
	switch el.Type {
	case "table":
		return &PaginationFlow{
			Kind:        PaginationFlowTable,
			Anchor:      el,
			DetailTable: el,
		}, nil
	case "band":
		children := collectBandChildren(tpl, el)
		var detail *TemplateElement
		var headerKids []TemplateElement
		for i := range children {
			ch := children[i]
			if bandChildIsTable(ch) {
				if detail != nil {
					return nil, fmt.Errorf("band flow '%s' hanya boleh memiliki satu tabel detail", el.ID)
				}
				c := ch
				detail = &c
			} else {
				headerKids = append(headerKids, ch)
			}
		}
		if detail == nil {
			return nil, fmt.Errorf("band flow '%s' membutuhkan satu tabel detail (dataKey array nested)", el.ID)
		}
		return &PaginationFlow{
			Kind:               PaginationFlowBand,
			Anchor:             el,
			Band:               el,
			DetailTable:        detail,
			BandHeaderChildren: headerKids,
		}, nil
	default:
		return nil, fmt.Errorf("pagination.tableElementId '%s' harus merujuk ke table atau band", el.ID)
	}
}

// validatePaginationBands ensures non-flow bands are not present when pagination is enabled.
func validatePaginationBands(tpl *DocumentTemplate, flow *PaginationFlow) error {
	if tpl == nil || flow == nil {
		return nil
	}
	for i := range tpl.Elements {
		el := &tpl.Elements[i]
		if el.Type != "band" {
			continue
		}
		if flow.IsBand() && flow.Band != nil && el.ID == flow.Band.ID {
			continue
		}
		return fmt.Errorf("pagination hanya mendukung satu band sebagai flow; band '%s' tidak digunakan", el.ID)
	}
	return nil
}

// mergeItemDoc merges root document with one band item row.
func mergeItemDoc(doc DocumentData, item map[string]interface{}) DocumentData {
	out := make(DocumentData, len(doc)+len(item))
	for k, v := range doc {
		out[k] = v
	}
	for k, v := range item {
		out[k] = v
	}
	return out
}

func bandItemRows(doc DocumentData, band *TemplateElement) []map[string]interface{} {
	dataKey := band.DataKey
	if dataKey == "" {
		dataKey = "data"
	}
	return tableDataRows(doc, dataKey)
}

func tableColumnHeaderHeightMm(table *TemplateElement) float64 {
	if table == nil || !table.ShowHeader || len(table.Columns) == 0 {
		return 0
	}
	rowHeight := table.RowHeight
	if rowHeight <= 0 {
		rowHeight = 5.5
	}
	h := rowHeight
	if !table.FullBorder {
		h += 1.0
	}
	return h
}

// measureBandItemHeaderBlockMm returns the height of non-table band children relative to band top.
func measureBandItemHeaderBlockMm(gdi *winapi.GDIPrinter, band *TemplateElement, headerChildren []TemplateElement, doc DocumentData) float64 {
	if band == nil || len(headerChildren) == 0 {
		return 0
	}
	maxBottom := 0.0
	for _, ch := range headerChildren {
		relBottom := (ch.Y - band.Y) + measureElementHeightMm(gdi, ch, doc)
		if relBottom > maxBottom {
			maxBottom = relBottom
		}
	}
	return maxBottom
}

// bandItemHeaderSectionMm is vertical space from band top to table top in design (includes gap below header text).
func bandItemHeaderSectionMm(
	gdi *winapi.GDIPrinter,
	band *TemplateElement,
	headerChildren []TemplateElement,
	detailTable *TemplateElement,
	doc DocumentData,
) float64 {
	hdr := measureBandItemHeaderBlockMm(gdi, band, headerChildren, doc)
	tableTopRel := 0.0
	if band != nil && detailTable != nil {
		tableTopRel = detailTable.Y - band.Y
		if tableTopRel < 0 {
			tableTopRel = 0
		}
	}
	section := hdr
	if tableTopRel > section {
		section = tableTopRel
	}
	if section < 0.5 {
		return 4.0
	}
	return section
}

func measureElementHeightMm(gdi *winapi.GDIPrinter, el TemplateElement, doc DocumentData) float64 {
	switch el.Type {
	case "text":
		text := el.Text
		for k, v := range doc {
			text = strings.ReplaceAll(text, "{{"+k+"}}", fmt.Sprintf("%v", v))
		}
		fontSizePx := el.FontSize
		if fontSizePx <= 0 {
			fontSizePx = 10.0
		}
		if el.Height > 0 {
			return el.Height
		}
		if el.Width > 0 && gdi != nil {
			fontName := strings.TrimSpace(el.FontFamily)
			if fontName == "" {
				fontName = "Arial"
			}
			hFont := gdi.CreateFont(fontName, fontSizePx*0.75, el.Bold)
			wPx := gdi.MmToPxX(el.Width)
			hPx := gdi.MeasureTextBoxPx(text, hFont, wPx)
			gdi.DeleteFont(hFont)
			return gdi.PxToMmY(hPx) * 1.05
		}
		return fontSizePx * 0.75 * 0.352778 * 1.3
	case "line":
		return 1.0
	case "shape":
		if el.Height > 0 {
			return el.Height
		}
		return 15.0
	default:
		return elementBottomMm(el) - el.Y
	}
}

// buildFlowSegments builds the vertical segment list for band flow pagination.
func buildFlowSegments(
	tpl *DocumentTemplate,
	flow *PaginationFlow,
	doc DocumentData,
	measureRow func(table TemplateElement, row map[string]interface{}) float64,
	gdi *winapi.GDIPrinter,
) []FlowSegment {
	if flow == nil || !flow.IsBand() || flow.Band == nil || flow.DetailTable == nil {
		return nil
	}
	band := flow.Band
	table := flow.DetailTable
	detailKey := table.DataKey
	if detailKey == "" {
		detailKey = "data"
	}
	items := bandItemRows(doc, band)
	if len(items) == 0 {
		return nil
	}
	if measureRow == nil {
		measureRow = func(tableEl TemplateElement, row map[string]interface{}) float64 {
			if gdi != nil {
				return measureTableRowHeightMm(gdi, tableEl, row)
			}
			return measureTableRowHeightHeuristic(tableEl, row)
		}
	}
	hdrH := tableColumnHeaderHeightMm(table)
	var segments []FlowSegment
	for itemIdx, item := range items {
		merged := mergeItemDoc(doc, item)
		itemHdrH := bandItemHeaderSectionMm(gdi, band, flow.BandHeaderChildren, table, merged)
		segments = append(segments, FlowSegment{
			Kind: FlowSegItemHeader, ItemIndex: itemIdx, HeightMm: itemHdrH,
		})
		segments = append(segments, FlowSegment{
			Kind: FlowSegTableHeader, ItemIndex: itemIdx, HeightMm: hdrH,
		})
		offerRows := nestedArrayRows(item, detailKey)
		for rowIdx, row := range offerRows {
			h := measureRow(*table, row)
			if h <= 0 {
				h = 5.5
			}
			segments = append(segments, FlowSegment{
				Kind: FlowSegTableRow, ItemIndex: itemIdx, RowIndex: rowIdx, HeightMm: h,
			})
		}
		if itemIdx < len(items)-1 {
			if gap := bandItemGapMm(band); gap > 0 {
				segments = append(segments, FlowSegment{
					Kind: FlowSegItemGap, ItemIndex: itemIdx, HeightMm: gap,
				})
			}
		}
	}
	_ = tpl
	return segments
}

func nestedArrayRows(item map[string]interface{}, dataKey string) []map[string]interface{} {
	raw, ok := item[dataKey]
	if !ok {
		return nil
	}
	slice, ok := raw.([]interface{})
	if !ok {
		return nil
	}
	out := make([]map[string]interface{}, 0, len(slice))
	for _, it := range slice {
		if m, ok := it.(map[string]interface{}); ok {
			out = append(out, m)
		}
	}
	return out
}

func measureBandItemHeightMm(
	gdi *winapi.GDIPrinter,
	flow *PaginationFlow,
	item map[string]interface{},
	doc DocumentData,
	measureRow func(table TemplateElement, row map[string]interface{}) float64,
	itemIndex int,
	itemCount int,
) float64 {
	if flow == nil || !flow.IsBand() || flow.Band == nil || flow.DetailTable == nil {
		return defaultBandDesignHeightMm
	}
	merged := mergeItemDoc(doc, item)
	table := flow.DetailTable
	hdr := bandItemHeaderSectionMm(gdi, flow.Band, flow.BandHeaderChildren, table, merged)
	detailKey := table.DataKey
	if detailKey == "" {
		detailKey = "data"
	}
	total := hdr + tableColumnHeaderHeightMm(table)
	offerRows := nestedArrayRows(item, detailKey)
	if measureRow == nil {
		measureRow = func(tableEl TemplateElement, row map[string]interface{}) float64 {
			if gdi != nil {
				return measureTableRowHeightMm(gdi, tableEl, row)
			}
			return measureTableRowHeightHeuristic(tableEl, row)
		}
	}
	for _, row := range offerRows {
		h := measureRow(*table, row)
		if h <= 0 {
			h = 5.5
		}
		total += h
	}
	if total < hdr+4 {
		total = hdr + 4
	}
	if itemIndex >= 0 && itemIndex < itemCount-1 {
		total += bandItemGapMm(flow.Band)
	}
	return total
}

func sumSegmentHeights(segments []FlowSegment, start, end int) float64 {
	total := 0.0
	for i := start; i < end && i < len(segments); i++ {
		total += segments[i].HeightMm
	}
	return total
}

// bandPageAvail returns vertical budget for band segments on one page.
func bandPageAvail(pl PaginationLayout, tableStartY float64, isFirstPage, isLastPage bool) float64 {
	bottom := pl.FooterTopY
	if isLastPage {
		bottom = pl.FooterTopY - pl.TailBlockHeightMm - pl.TailGapFromTableMm
		if bottom < tableStartY+1 {
			bottom = tableStartY + 1
		}
	}
	if isFirstPage && pl.FirstPageReservedTop > 0 && pl.FirstPageReservedTop < bottom {
		bottom = pl.FirstPageReservedTop
	}
	avail := bottom - tableStartY - pl.SafetyPaddingMm
	if avail < 1 {
		return 1
	}
	return avail
}

func bandPageAvailForChunk(pl PaginationLayout, tableStartY float64, isFirstPage bool, remainH float64, isLastPageCandidate bool) (avail float64, tailOnThisPage bool) {
	availFull := bandPageAvail(pl, tableStartY, isFirstPage, false)
	availLast := bandPageAvail(pl, tableStartY, isFirstPage, true)
	if isLastPageCandidate && remainH <= availLast+1e-6 {
		return availLast, true
	}
	return availFull, false
}