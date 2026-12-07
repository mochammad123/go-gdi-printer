package templating

import (
	"fmt"
	"sort"
	"strings"

	"print-service/winapi"
)

type tableDrawFonts struct {
	normal uintptr
	bold   uintptr
}

func createTableFonts(gdi *winapi.GDIPrinter, el TemplateElement) tableDrawFonts {
	fontName := tableFontName(gdi, el)
	fontSizePx := el.FontSize
	if fontSizePx <= 0 {
		fontSizePx = 9.0
	}
	fontSizePt := fontSizePx * 0.75
	return tableDrawFonts{
		normal: gdi.CreateFont(fontName, fontSizePt, false),
		bold:   gdi.CreateFont(fontName, fontSizePt, true),
	}
}

func (f tableDrawFonts) delete(gdi *winapi.GDIPrinter) {
	gdi.DeleteFont(f.normal)
	gdi.DeleteFont(f.bold)
}

func tableFontName(gdi *winapi.GDIPrinter, el TemplateElement) string {
	fontName := strings.TrimSpace(el.FontFamily)
	if fontName == "" {
		if gdi.DpiY <= 180 {
			fontName = "Tahoma"
		} else {
			fontName = "Arial"
		}
	}
	return fontName
}

func tableRowHeightMm(gdi *winapi.GDIPrinter, el TemplateElement, itemMap map[string]interface{}, rowHeightMm, padMm float64, padPxX, padPxY int32, hFontNormal uintptr) float64 {
	current := rowHeightMm
	if !el.AutoRowHeight {
		return current
	}
	for i, col := range el.Columns {
		wCol := columnWidthAt(el, i)
		val := ""
		if v, exists := itemMap[col.Key]; exists {
			val = fmt.Sprintf("%v", v)
		}
		if val != "" && col.CellShape == "" {
			wPx := gdi.MmToPxX(wCol) - 2*padPxX
			if wPx < 1 {
				wPx = 1
			}
			hPxNeeded := gdi.MeasureTextBoxPx(val, hFontNormal, wPx)
			hMmNeeded := gdi.PxToMmY(hPxNeeded + 2*padPxY)
			if hMmNeeded > current {
				current = hMmNeeded
			}
		}
		if col.CellShape != "" {
			h := measureCellShapeRowMin(col, wCol, rowHeightMm, padMm)
			if h > current {
				current = h
			}
		}
	}
	return current
}

func measureCellShapeRowMin(col TableColumn, wCol, rowHeight, padMm float64) float64 {
	_, h := cellShapeSize(col, wCol, rowHeight, padMm)
	return h + 2*padMm
}

// drawTableColumnHeader draws the column title row at curY; returns Y after header.
func drawTableColumnHeader(gdi *winapi.GDIPrinter, el TemplateElement, curY float64, fonts tableDrawFonts, rowHeightMm, padMm float64) float64 {
	if !el.ShowHeader || len(el.Columns) == 0 {
		return curY
	}
	padPxX := gdi.MmToPxX(padMm)
	padPxY := gdi.MmToPxY(padMm * 0.3)
	colWidths := resolvedColumnWidthsMm(el)
	curX := el.X
	for i, col := range el.Columns {
		wCol := colWidths[i]
		hdrAlign, hdrValign := tableHeaderAlign(col, el)
		rc := winapi.RECT{
			Left:   gdi.MmToPxX(curX) + padPxX,
			Top:    gdi.MmToPxY(curY) + padPxY,
			Right:  gdi.MmToPxX(curX+wCol) - padPxX,
			Bottom: gdi.MmToPxY(curY+rowHeightMm) - padPxY,
		}
		gdi.DrawTextBoxValign(col.Title, fonts.bold, rc, hdrAlign, hdrValign)
		if el.FullBorder {
			gdi.DrawRectMm(curX, curY, wCol, rowHeightMm)
		}
		curX += wCol
	}
	curY += rowHeightMm
	if !el.FullBorder {
		totalW := curX - el.X
		gdi.DrawLine(el.X, curY, el.X+totalW, curY, false)
		curY += 1.0
	}
	return curY
}

func tableHeaderAlign(col TableColumn, el TemplateElement) (align, valign string) {
	align = col.HeaderAlign
	if align == "" {
		align = el.HeaderAlign
	}
	if align == "" {
		align = col.Align
	}
	valign = col.HeaderValign
	if valign == "" {
		valign = "middle"
	}
	return align, valign
}

// drawTableDataRow draws one data row at curY; returns new curY.
func drawTableDataRow(gdi *winapi.GDIPrinter, el TemplateElement, curY float64, itemMap map[string]interface{}, fonts tableDrawFonts, rowHeightMm, currentRowHeightMm, padMm float64, padPxX, padPxY int32) float64 {
	colWidths := resolvedColumnWidthsMm(el)
	curX := el.X
	for i, col := range el.Columns {
		wCol := colWidths[i]
		val := ""
		if v, exists := itemMap[col.Key]; exists {
			val = fmt.Sprintf("%v", v)
		}
		rc := winapi.RECT{
			Left:   gdi.MmToPxX(curX) + padPxX,
			Top:    gdi.MmToPxY(curY) + padPxY,
			Right:  gdi.MmToPxX(curX+wCol) - padPxX,
			Bottom: gdi.MmToPxY(curY+currentRowHeightMm) - padPxY,
		}
		cellValign := col.Valign
		if cellValign == "" {
			cellValign = "middle"
		}
		if col.CellShape != "" {
			drawCellShape(gdi, col, col.Align, cellValign, curX, curY, wCol, currentRowHeightMm, padMm)
		} else {
			gdi.DrawTextBoxValign(val, fonts.normal, rc, col.Align, cellValign)
		}
		if el.FullBorder {
			gdi.DrawRectMm(curX, curY, wCol, currentRowHeightMm)
		}
		curX += wCol
	}
	return curY + currentRowHeightMm
}

// renderTableSlice draws column header (optional) and data rows [rowStart, rowEnd).
func renderTableSlice(gdi *winapi.GDIPrinter, el TemplateElement, rows []map[string]interface{}, rowStart, rowEnd int, startY float64, drawHeader bool) float64 {
	rowHeightMm := el.RowHeight
	if rowHeightMm <= 0 {
		rowHeightMm = 5.5
	}
	padMm := el.CellPadding
	if padMm <= 0 {
		padMm = 1.0
	}
	padPxX := gdi.MmToPxX(padMm)
	padPxY := gdi.MmToPxY(padMm * 0.3)
	fonts := createTableFonts(gdi, el)
	defer fonts.delete(gdi)

	curY := startY
	if drawHeader {
		curY = drawTableColumnHeader(gdi, el, curY, fonts, rowHeightMm, padMm)
	}
	for i := rowStart; i < rowEnd && i < len(rows); i++ {
		itemMap := rows[i]
		currentRowHeightMm := tableRowHeightMm(gdi, el, itemMap, rowHeightMm, padMm, padPxX, padPxY, fonts.normal)
		curY = drawTableDataRow(gdi, el, curY, itemMap, fonts, rowHeightMm, currentRowHeightMm, padMm, padPxX, padPxY)
	}
	return curY
}

// PreparePagination resolves flow anchor, regions, and layout for paginated rendering.
func PreparePagination(tpl *DocumentTemplate) (*PaginationFlow, ResolvedRegions, PaginationLayout, error) {
	flow, err := resolvePaginationFlow(tpl)
	if err != nil {
		return nil, nil, PaginationLayout{}, err
	}
	regions := ResolvePrintRegions(tpl, flow)
	pl := buildPaginationLayout(tpl, flow, regions)
	return flow, regions, pl, nil
}

// RenderPage draws one paginated A4 page.
func RenderPage(gdi *winapi.GDIPrinter, tpl *DocumentTemplate, doc DocumentData, plan PagePlan, flow *PaginationFlow, regions ResolvedRegions, pl PaginationLayout) {
	if flow == nil || flow.DetailTable == nil {
		return
	}
	tableEl := flow.DetailTable
	dataKey := tableEl.DataKey
	if dataKey == "" {
		dataKey = "data"
	}
	rows := tableDataRows(doc, dataKey)
	pageDoc := EnrichDocumentPageTokens(doc, &plan)
	anchorID := flow.Anchor.ID

	for _, el := range tpl.Elements {
		r := regions[el.ID]
		switch r {
		case PrintRegionPageHeader:
			renderSingleElement(gdi, el, el.Y, pageDoc, tpl.WidthMm)
		case PrintRegionPageFooter:
			renderSingleElement(gdi, el, el.Y, pageDoc, tpl.WidthMm)
		case PrintRegionFirstPageOnly:
			if plan.PageIndex == 0 {
				renderSingleElement(gdi, el, el.Y, pageDoc, tpl.WidthMm)
			}
		case PrintRegionLastPageOnly:
			// drawn after flow content on the last page
		case PrintRegionFlow:
			if el.ID != anchorID {
				continue
			}
		default:
			if el.ID != anchorID && el.Type != "table" {
				continue
			}
		}
	}

	tableStartY := plan.TableStartY
	if tableStartY <= 0 {
		tableStartY = TableStartYForPage(pl, plan.PageIndex == 0)
	}

	var tableEndY float64
	if plan.FlowBandMode {
		tableEndY = renderBandFlowPage(gdi, tpl, doc, plan, flow, pageDoc, tableStartY)
	} else if plan.TableRowEnd > plan.TableRowStart {
		drawHeader := false
		if tpl.RepeatTableHeaderOnPage() {
			drawHeader = tableEl.ShowHeader
		} else if plan.PageIndex == 0 {
			drawHeader = tableEl.ShowHeader
		}
		tableEndY = renderTableSlice(gdi, *tableEl, rows, plan.TableRowStart, plan.TableRowEnd, tableStartY, drawHeader)
	} else if plan.TableRowStart == 0 && plan.TableRowEnd == 0 && tableEl.ShowHeader && plan.PageIndex == 0 {
		fonts := createTableFonts(gdi, *tableEl)
		rowHeightMm := tableEl.RowHeight
		if rowHeightMm <= 0 {
			rowHeightMm = 5.5
		}
		padMm := tableEl.CellPadding
		if padMm <= 0 {
			padMm = 1.0
		}
		tableEndY = drawTableColumnHeader(gdi, *tableEl, tableStartY, fonts, rowHeightMm, padMm)
		fonts.delete(gdi)
	} else {
		tableEndY = tableStartY
	}

	if plan.IsLastPage && pl.TailBlockHeightMm > 0 {
		tail := make([]TemplateElement, 0)
		for _, el := range tpl.Elements {
			if regions[el.ID] == PrintRegionLastPageOnly {
				tail = append(tail, el)
			}
		}
		sort.Slice(tail, func(i, j int) bool { return tail[i].Y < tail[j].Y })
		anchor := pl.TailAnchorY
		tailBaseY := tableEndY + pl.TailGapFromTableMm
		for _, el := range tail {
			y := tailBaseY + (el.Y - anchor)
			renderSingleElement(gdi, el, y, pageDoc, tpl.WidthMm)
		}
	}
}

// PlanPagesWithGDI measures row heights with the printer/preview DC.
func PlanPagesWithGDI(gdi *winapi.GDIPrinter, tpl *DocumentTemplate, doc DocumentData, paper Paper) ([]PagePlan, error) {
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
	measureRow := func(table TemplateElement, row map[string]interface{}) float64 {
		return measureTableRowHeightMm(gdi, table, row)
	}
	if flow.IsBand() {
		regions := ResolvePrintRegions(tpl, flow)
		pl := buildPaginationLayout(tpl, flow, regions)
		segments := buildFlowSegments(tpl, flow, doc, measureRow, gdi)
		return PlanBandFlowPages(tpl, doc, paper, flow, pl, segments, tpl.RepeatTableHeaderOnPage())
	}
	return PlanPages(tpl, doc, paper, measureRow)
}

func renderBandFlowPage(
	gdi *winapi.GDIPrinter,
	tpl *DocumentTemplate,
	doc DocumentData,
	plan PagePlan,
	flow *PaginationFlow,
	pageDoc DocumentData,
	startY float64,
) float64 {
	if flow == nil || !flow.IsBand() || flow.Band == nil || flow.DetailTable == nil {
		return startY
	}
	measureRow := func(table TemplateElement, row map[string]interface{}) float64 {
		return measureTableRowHeightMm(gdi, table, row)
	}
	segments := buildFlowSegments(tpl, flow, doc, measureRow, gdi)
	items := bandItemRows(doc, flow.Band)
	table := *flow.DetailTable
	band := flow.Band
	detailKey := table.DataKey
	if detailKey == "" {
		detailKey = "data"
	}

	curY := startY
	segStart := plan.FlowSegmentStart
	segEnd := plan.FlowSegmentEnd
	if segStart < 0 {
		segStart = 0
	}
	if segEnd > len(segments) {
		segEnd = len(segments)
	}

	if segStart < len(segments) && segments[segStart].Kind == FlowSegTableRow && tpl.RepeatTableHeaderOnPage() {
		rowHeightMm := table.RowHeight
		if rowHeightMm <= 0 {
			rowHeightMm = 5.5
		}
		padMm := table.CellPadding
		if padMm <= 0 {
			padMm = 1.0
		}
		fonts := createTableFonts(gdi, table)
		curY = drawTableColumnHeader(gdi, table, curY, fonts, rowHeightMm, padMm)
		fonts.delete(gdi)
	}

	rowHeightMm := table.RowHeight
	if rowHeightMm <= 0 {
		rowHeightMm = 5.5
	}
	padMm := table.CellPadding
	if padMm <= 0 {
		padMm = 1.0
	}
	padPxX := gdi.MmToPxX(padMm)
	padPxY := gdi.MmToPxY(padMm * 0.3)
	fonts := createTableFonts(gdi, table)

	for i := segStart; i < segEnd && i < len(segments); i++ {
		seg := segments[i]
		switch seg.Kind {
		case FlowSegItemGap:
			curY += seg.HeightMm
			continue
		case FlowSegItemHeader, FlowSegTableHeader, FlowSegTableRow:
			// draw below
		default:
			continue
		}
		if seg.ItemIndex < 0 || seg.ItemIndex >= len(items) {
			continue
		}
		item := items[seg.ItemIndex]
		switch seg.Kind {
		case FlowSegItemHeader:
			merged := mergeItemDoc(doc, item)
			for _, ch := range flow.BandHeaderChildren {
				relY := ch.Y - band.Y
				renderSingleElement(gdi, ch, curY+relY, merged, tpl.WidthMm)
			}
			curY += seg.HeightMm
		case FlowSegTableHeader:
			curY = drawTableColumnHeader(gdi, table, curY, fonts, rowHeightMm, padMm)
		case FlowSegTableRow:
			offerRows := nestedArrayRows(item, detailKey)
			if seg.RowIndex < 0 || seg.RowIndex >= len(offerRows) {
				continue
			}
			rowMap := offerRows[seg.RowIndex]
			currentRowHeightMm := tableRowHeightMm(gdi, table, rowMap, rowHeightMm, padMm, padPxX, padPxY, fonts.normal)
			curY = drawTableDataRow(gdi, table, curY, rowMap, fonts, rowHeightMm, currentRowHeightMm, padMm, padPxX, padPxY)
		}
	}
	fonts.delete(gdi)
	return curY
}