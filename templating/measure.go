package templating

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"print-service/winapi"
)

// NewMeasureGDIPrinter creates a throwaway memory DC used only to measure text.
func NewMeasureGDIPrinter(dpi int32) (*winapi.GDIPrinter, func()) {
	return newMeasureGDIPrinter(dpi)
}

// newMeasureGDIPrinter creates a throwaway memory DC used only to measure text
func newMeasureGDIPrinter(dpi int32) (*winapi.GDIPrinter, func()) {
	hdc, _, _ := winapi.ProcCreateCompatibleDC.Call(0)
	if hdc == 0 {
		return nil, func() {}
	}
	blackBrush, _, _ := winapi.ProcGetStockObject.Call(winapi.BLACK_BRUSH)
	g := &winapi.GDIPrinter{HDC: hdc, DpiX: dpi, DpiY: dpi, BlackBr: blackBrush}
	return g, func() { winapi.ProcDeleteDC.Call(hdc) }
}

// measureTableHeightMm menghitung tinggi tabel PERSIS seperti saat render
func measureTableHeightMm(gdi *winapi.GDIPrinter, el TemplateElement, doc DocumentData) float64 {
	dataKey := el.DataKey
	if dataKey == "" {
		dataKey = "data"
	}
	rowHeight := el.RowHeight
	if rowHeight <= 0 {
		rowHeight = 5.5
	}
	padMm := el.CellPadding
	if padMm <= 0 {
		padMm = 1.0
	}
	padPxX := gdi.MmToPxX(padMm)
	padPxY := gdi.MmToPxY(padMm * 0.3)

	headerHeight := 0.0
	if el.ShowHeader && len(el.Columns) > 0 {
		headerHeight = rowHeight
		if !el.FullBorder {
			headerHeight += 1.0
		}
	}

	rawArr, ok := doc[dataKey]
	if !ok {
		return headerHeight
	}
	slice, ok := rawArr.([]interface{})
	if !ok {
		return headerHeight
	}

	fontName := strings.TrimSpace(el.FontFamily)
	if fontName == "" {
		if gdi.DpiY <= 180 {
			fontName = "Tahoma"
		} else {
			fontName = "Arial"
		}
	}
	fontSizePx := el.FontSize
	if fontSizePx <= 0 {
		fontSizePx = 9.0
	}
	hFont := gdi.CreateFont(fontName, fontSizePx*0.75, false)
	defer gdi.DeleteFont(hFont)

	colWidths := resolvedColumnWidthsMm(el)
	totalTableH := headerHeight
	for _, item := range slice {
		itemMap, ok := item.(map[string]interface{})
		if !ok {
			totalTableH += rowHeight
			continue
		}

		rowH := rowHeight
		if el.AutoRowHeight {
			for i, col := range el.Columns {
				wCol := colWidths[i]
				val := ""
				if v, exists := itemMap[col.Key]; exists {
					val = fmt.Sprintf("%v", v)
				}
				if val == "" || col.CellShape != "" {
					continue
				}
				wPx := gdi.MmToPxX(wCol) - 2*padPxX
				if wPx < 1 {
					wPx = 1
				}
				hPx := gdi.MeasureTextBoxPx(val, hFont, wPx)
				hMm := gdi.PxToMmY(hPx + 2*padPxY)
				if hMm > rowH {
					rowH = hMm
				}
			}
		}
		totalTableH += rowH
	}

	return totalTableH
}

// measureTableRowHeightMm returns the height of a single table data row in mm.
func measureTableRowHeightMm(gdi *winapi.GDIPrinter, el TemplateElement, itemMap map[string]interface{}) float64 {
	rowHeight := el.RowHeight
	if rowHeight <= 0 {
		rowHeight = 5.5
	}
	if !el.AutoRowHeight {
		for _, col := range el.Columns {
			if col.CellShapeHeight > rowHeight {
				rowHeight = col.CellShapeHeight + 2*el.CellPadding
			}
		}
		return rowHeight
	}
	padMm := el.CellPadding
	if padMm <= 0 {
		padMm = 1.0
	}
	padPxX := gdi.MmToPxX(padMm)
	padPxY := gdi.MmToPxY(padMm * 0.3)
	fontName := strings.TrimSpace(el.FontFamily)
	if fontName == "" {
		if gdi.DpiY <= 180 {
			fontName = "Tahoma"
		} else {
			fontName = "Arial"
		}
	}
	fontSizePx := el.FontSize
	if fontSizePx <= 0 {
		fontSizePx = 9.0
	}
	hFont := gdi.CreateFont(fontName, fontSizePx*0.75, false)
	defer gdi.DeleteFont(hFont)

	rowH := rowHeight
	for i, col := range el.Columns {
		wCol := columnWidthAt(el, i)
		if col.CellShape != "" {
			shapeH := col.CellShapeHeight
			if shapeH <= 0 {
				shapeH = rowHeight - 2*padMm
			}
			if shapeH+2*padMm > rowH {
				rowH = shapeH + 2*padMm
			}
			continue
		}
		val := ""
		if v, exists := itemMap[col.Key]; exists {
			val = fmt.Sprintf("%v", v)
		}
		if val == "" {
			continue
		}
		wPx := gdi.MmToPxX(wCol) - 2*padPxX
		if wPx < 1 {
			wPx = 1
		}
		hPx := gdi.MeasureTextBoxPx(val, hFont, wPx)
		hMm := gdi.PxToMmY(hPx + 2*padPxY)
		if hMm > rowH {
			rowH = hMm
		}
	}
	return rowH
}

// MeasureTableRowHeightMm measures one row using a throwaway GDI DC.
func MeasureTableRowHeightMm(el TemplateElement, row map[string]interface{}) float64 {
	if g, cleanup := newMeasureGDIPrinter(203); g != nil {
		defer cleanup()
		return measureTableRowHeightMm(g, el, row)
	}
	return measureTableRowHeightHeuristic(el, row)
}

func measureTableRowHeightHeuristic(el TemplateElement, itemMap map[string]interface{}) float64 {
	doc := DocumentData{"data": []interface{}{itemMap}}
	total := calculateTableHeightMmHeuristic(el, doc)
	rowHeight := el.RowHeight
	if rowHeight <= 0 {
		rowHeight = 5.5
	}
	header := 0.0
	if el.ShowHeader {
		header = rowHeight
		if !el.FullBorder {
			header += 1.0
		}
	}
	if total > header {
		return total - header
	}
	return rowHeight
}

// CalculateTableHeightMm calculates total dynamic table height in mm using real GDI measurement
func CalculateTableHeightMm(el TemplateElement, doc DocumentData) float64 {
	if g, cleanup := newMeasureGDIPrinter(203); g != nil {
		defer cleanup()
		return measureTableHeightMm(g, el, doc)
	}
	return calculateTableHeightMmHeuristic(el, doc)
}

// calculateTableHeightMmHeuristic is the fallback used only when a measuring DC cannot be created
func calculateTableHeightMmHeuristic(el TemplateElement, doc DocumentData) float64 {
	dataKey := el.DataKey
	if dataKey == "" {
		dataKey = "data"
	}
	rowHeight := el.RowHeight
	if rowHeight <= 0 {
		rowHeight = 5.5
	}
	headerHeight := 0.0
	if el.ShowHeader {
		headerHeight = rowHeight + 1.0
	}

	rawArr, ok := doc[dataKey]
	if !ok {
		return headerHeight
	}
	slice, ok := rawArr.([]interface{})
	if !ok {
		return headerHeight
	}

	if !el.AutoRowHeight {
		return headerHeight + float64(len(slice))*rowHeight
	}

	fontSizePx := el.FontSize
	if fontSizePx <= 0 {
		fontSizePx = 9.0
	}
	fontSizePt := fontSizePx * 0.75
	charWidthMm := fontSizePt * 0.352778 * 0.55
	if charWidthMm <= 0 {
		charWidthMm = 1.5
	}
	lineHeightMm := fontSizePt * 0.352778 * 1.3

	totalTableH := headerHeight
	for _, item := range slice {
		itemMap, ok := item.(map[string]interface{})
		if !ok {
			totalTableH += rowHeight
			continue
		}

		maxRowH := rowHeight
		for i, col := range el.Columns {
			wCol := columnWidthAt(el, i)
			val := ""
			if v, exists := itemMap[col.Key]; exists {
				val = fmt.Sprintf("%v", v)
			}
			if val == "" || col.CellShape != "" {
				continue
			}

			charsPerLine := math.Max(1.0, math.Floor(wCol/charWidthMm))
			lines := math.Ceil(float64(utf8.RuneCountInString(val)) / charsPerLine)
			if lines < 1 {
				lines = 1
			}
			neededH := lines * lineHeightMm
			if neededH > maxRowH {
				maxRowH = neededH
			}
		}
		totalTableH += maxRowH
	}

	return totalTableH
}

// CalculateDocumentHeightMm menghitung panjang fisik kertas (dalam mm) yang dibutuhkan
func CalculateDocumentHeightMm(tpl *DocumentTemplate, doc DocumentData) float64 {
	// 1. Cek apakah ada elemen band (Area Data Berulang)
	var loopBand *TemplateElement
	isChildOfBand := make(map[string]bool)
	for i := range tpl.Elements {
		if tpl.Elements[i].Type == "band" {
			loopBand = &tpl.Elements[i]
			break
		}
	}

	bandHeight := 0.0
	if loopBand != nil {
		bandHeight = loopBand.Height
		if bandHeight <= 0 {
			bandHeight = defaultBandDesignHeightMm
		}

		for _, child := range tpl.Elements {
			if child.ID != loopBand.ID && child.Type != "band" {
				if child.BandID == loopBand.ID || (child.Y >= loopBand.Y && child.Y < loopBand.Y+bandHeight) {
					isChildOfBand[child.ID] = true
				}
			}
		}
	}

	// 2. Ukur semua blok dinamis (band + setiap tabel) untuk pergeseran Y kumulatif
	layout := ComputeLayout(tpl, doc, func(el TemplateElement) float64 {
		return CalculateTableHeightMm(el, doc)
	})

	maxBottomY := 0.0
	if loopBand != nil {
		bandBottom := loopBand.Y + layout.TableOffset(loopBand.ID) + layout.BlockActualHeight(loopBand.ID)
		if bandBottom > maxBottomY {
			maxBottomY = bandBottom
		}
	}

	for _, el := range tpl.Elements {
		if isChildOfBand[el.ID] || el.Type == "band" {
			continue
		}

		bottomY := el.Y + layout.ShiftForY(el.Y)

		switch el.Type {
		case "table":
			bottomY = el.Y + layout.TableOffset(el.ID) + layout.BlockActualHeight(el.ID)
		case "text":
			fontSizePt := el.FontSize * 0.75
			if fontSizePt <= 0 {
				fontSizePt = 7.5
			}
			fontHeightMm := fontSizePt * 0.352778
			if el.Height > 0 {
				bottomY += el.Height
			} else {
				bottomY += fontHeightMm * 1.3
			}
		case "barcode":
			h := el.Height
			if h <= 0 {
				h = 7.5
			}
			bottomY += h
		case "image":
			h := el.Height
			if h <= 0 {
				h = 15.0
			}
			bottomY += h
		case "shape":
			h := el.Height
			if h <= 0 {
				h = 20.0
			}
			bottomY += h
		case "line":
			bottomY += 1.0
		}
		if bottomY > maxBottomY {
			maxBottomY = bottomY
		}
	}
	safetyMarginMm := 8.0
	return maxBottomY + safetyMarginMm
}
