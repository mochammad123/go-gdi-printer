package templating

import (
	"fmt"
	"strings"

	"print-service/winapi"
)

// renderSingleElement draws an individual element to GDI
func renderSingleElement(gdi *winapi.GDIPrinter, el TemplateElement, elY float64, doc DocumentData, tplWidthMm float64) {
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
		fontSizePt := fontSizePx * 0.75

		fontName := strings.TrimSpace(el.FontFamily)
		if fontName == "" {
			if gdi.DpiY <= 180 {
				fontName = "Tahoma"
			} else {
				fontName = "Arial"
			}
		}

		minPt := 3.5
		if gdi.DpiY <= 180 {
			minPt = 6.0
		}

		if el.Width > 0 && el.Height > 0 {
			xPx := gdi.MmToPxX(el.X)
			yPx := gdi.MmToPxY(elY)
			wPx := gdi.MmToPxX(el.Width)
			hPx := gdi.MmToPxY(el.Height)

			currentPt := fontSizePt
			hFont := gdi.CreateFont(fontName, currentPt, el.Bold)
			neededHPx := gdi.MeasureTextBoxPx(text, hFont, wPx)

			for neededHPx > hPx && currentPt > minPt {
				gdi.DeleteFont(hFont)
				currentPt -= 0.5
				if currentPt < minPt {
					currentPt = minPt
				}
				hFont = gdi.CreateFont(fontName, currentPt, el.Bold)
				neededHPx = gdi.MeasureTextBoxPx(text, hFont, wPx)
			}

			rc := winapi.RECT{
				Left:   xPx,
				Top:    yPx,
				Right:  xPx + wPx,
				Bottom: yPx + hPx,
			}
			gdi.DrawTextBox(text, hFont, rc, el.Align)
			gdi.DeleteFont(hFont)

		} else if el.Width > 0 {
			xPx := gdi.MmToPxX(el.X)
			yPx := gdi.MmToPxY(elY)
			wPx := gdi.MmToPxX(el.Width)

			hFont := gdi.CreateFont(fontName, fontSizePt, el.Bold)
			neededHPx := gdi.MeasureTextBoxPx(text, hFont, wPx)
			rc := winapi.RECT{
				Left:   xPx,
				Top:    yPx,
				Right:  xPx + wPx,
				Bottom: yPx + neededHPx,
			}
			gdi.DrawTextBox(text, hFont, rc, el.Align)
			gdi.DeleteFont(hFont)

		} else {
			hFont := gdi.CreateFont(fontName, fontSizePt, el.Bold)
			xPrint := el.X
			gdi.DrawText(xPrint, elY, text, hFont, el.Align)
			gdi.DeleteFont(hFont)
		}

	case "barcode":
		barcodeValue := el.Text
		for k, v := range doc {
			barcodeValue = strings.ReplaceAll(barcodeValue, "{{"+k+"}}", fmt.Sprintf("%v", v))
		}
		w := el.Width
		if w <= 0 {
			w = 34.0
		}
		h := el.Height
		if h <= 0 {
			h = 7.5
		}
		gdi.DrawBarcode128Ex(el.X, elY, w, h, barcodeValue, el.DotWidth)

	case "line":
		w := el.Width
		if w <= 0 {
			w = tplWidthMm - 4.0
		}
		gdi.DrawLine(el.X, elY, el.X+w, elY, el.Dashed)

	case "shape":
		w := el.Width
		h := el.Height
		if w <= 0 {
			w = 20.0
		}
		if h <= 0 {
			h = 20.0
		}
		gdi.DrawShapeMm(el.Shape, el.X, elY, w, h, el.Dashed)

	case "image":
		src := strings.TrimSpace(el.Src)
		if src == "" {
			src = strings.TrimSpace(el.Text)
		}
		for k, v := range doc {
			src = strings.ReplaceAll(src, "{{"+k+"}}", fmt.Sprintf("%v", v))
		}
		if src == "" {
			return
		}

		img, err := LoadImage(src)
		if err != nil {
			fmt.Printf("[GDI Image] Gagal memuat gambar (%s): %v\n", src, err)
			return
		}

		w := el.Width
		h := el.Height
		if w <= 0 {
			w = 15.0
		}
		if h <= 0 {
			h = 15.0
		}

		if err := gdi.DrawImage(img, el.X, elY, w, h); err != nil {
			fmt.Printf("[GDI Image] Gagal mencetak gambar: %v\n", err)
		}
	}
}

// cellShapeSize menormalkan ukuran bentuk sel: 0 = otomatis dari tinggi baris,
// hanya satu sisi diisi = bentuk persegi, dan tidak pernah melebihi area sel.
func cellShapeSize(col TableColumn, wCol, hRow, padMm float64) (float64, float64) {
	w := col.CellShapeWidth
	h := col.CellShapeHeight
	if w <= 0 && h <= 0 {
		size := hRow - 2*padMm
		if wCol-2*padMm < size {
			size = wCol - 2*padMm
		}
		if size < 1.5 {
			size = 1.5
		}
		return size, size
	}
	if w <= 0 {
		w = h
	}
	if h <= 0 {
		h = w
	}
	if maxW := wCol - 2*padMm; maxW > 0 && w > maxW {
		w = maxW
	}
	if maxH := hRow - 2*padMm; maxH > 0 && h > maxH {
		h = maxH
	}
	return w, h
}

// drawCellShape menggambar bentuk (box/circle) di dalam sel. Ukuran manual dari
// cellShapeWidth/cellShapeHeight bila diisi; jika tidak, mengikuti tinggi baris.
func drawCellShape(gdi *winapi.GDIPrinter, col TableColumn, align, valign string, cellX, cellY, wCol, hRow, padMm float64) {
	w, h := cellShapeSize(col, wCol, hRow, padMm)

	x := cellX + padMm
	switch strings.ToLower(strings.TrimSpace(align)) {
	case "center":
		x = cellX + (wCol-w)/2
	case "right":
		x = cellX + wCol - padMm - w
	}
	y := cellY + (hRow-h)/2
	switch strings.ToLower(strings.TrimSpace(valign)) {
	case "top":
		y = cellY + padMm
	case "bottom":
		y = cellY + hRow - padMm - h
	}

	gdi.DrawShapeMm(col.CellShape, x, y, w, h, false)
}

// RenderTemplate draws the template elements to GDI dynamically
func RenderTemplate(gdi *winapi.GDIPrinter, tpl *DocumentTemplate, doc DocumentData) {
	doc = EnrichDocumentPageTokens(doc, nil)
	// 1. Cek apakah ada elemen band (Area Data Berulang)
	var loopBand *TemplateElement
	var bandChildren []TemplateElement
	isChildOfBand := make(map[string]bool)
	var bandItems []map[string]interface{}
	bandHeight := 8.0

	for i := range tpl.Elements {
		if tpl.Elements[i].Type == "band" {
			loopBand = &tpl.Elements[i]
			break
		}
	}

	if loopBand != nil {
		bandHeight = loopBand.Height
		if bandHeight <= 0 {
			bandHeight = 8.0
		}
		dataKey := loopBand.DataKey
		if dataKey == "" {
			dataKey = "data"
		}
		if rawArr, ok := doc[dataKey]; ok {
			if slice, ok := rawArr.([]interface{}); ok {
				for _, it := range slice {
					if m, ok := it.(map[string]interface{}); ok {
						bandItems = append(bandItems, m)
					}
				}
			}
		}

		for _, el := range tpl.Elements {
			if el.ID != loopBand.ID && el.Type != "band" {
				if el.BandID == loopBand.ID || (el.Y >= loopBand.Y && el.Y < loopBand.Y+bandHeight) {
					bandChildren = append(bandChildren, el)
					isChildOfBand[el.ID] = true
				}
			}
		}

	}

	// 2. Ukur semua blok dinamis (band + setiap tabel) untuk pergeseran Y kumulatif
	layout := ComputeLayout(tpl, doc, func(el TemplateElement) float64 {
		return measureTableHeightMm(gdi, el, doc)
	})

	for _, el := range tpl.Elements {
		if isChildOfBand[el.ID] {
			continue
		}

		if el.Type == "band" {
			if loopBand == nil || el.ID != loopBand.ID {
				continue
			}
			bandBaseY := loopBand.Y + layout.TableOffset(loopBand.ID)
			itemTopY := bandBaseY
			measureRow := func(tableEl TemplateElement, row map[string]interface{}) float64 {
				return measureTableRowHeightMm(gdi, tableEl, row)
			}
			var bandFlow *PaginationFlow
			if f, err := paginationFlowFromElement(tpl, loopBand); err == nil {
				bandFlow = f
			}
			for itemIdx, rowData := range bandItems {
				mergedDoc := make(DocumentData)
				for k, v := range doc {
					mergedDoc[k] = v
				}
				for k, v := range rowData {
					mergedDoc[k] = v
				}

				for _, child := range bandChildren {
					childRelY := child.Y - loopBand.Y
					actualChildY := itemTopY + childRelY
					renderSingleElement(gdi, child, actualChildY, mergedDoc, tpl.WidthMm)
				}
				itemH := bandHeight
				if bandFlow != nil {
					itemH = measureBandItemHeightMm(gdi, bandFlow, rowData, doc, measureRow, itemIdx, len(bandItems))
				}
				itemTopY += itemH
			}
			continue
		}

		// Hitung posisi Y efektif (band + seluruh tabel di atas elemen ini)
		elY := el.Y + layout.ShiftForY(el.Y)

		switch el.Type {
		case "table":
			dataKey := el.DataKey
			if dataKey == "" {
				dataKey = "data"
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
			fontSizePt := fontSizePx * 0.75
			rowHeightMm := el.RowHeight
			if rowHeightMm <= 0 {
				rowHeightMm = 5.5
			}

			hFontNormal := gdi.CreateFont(fontName, fontSizePt, false)
			hFontBold := gdi.CreateFont(fontName, fontSizePt, true)

			curY := el.Y + layout.TableOffset(el.ID)

			padMm := el.CellPadding
			if padMm <= 0 {
				padMm = 1.0
			}
			padPxX := gdi.MmToPxX(padMm)
			padPxY := gdi.MmToPxY(padMm * 0.3)

			colWidths := resolvedColumnWidthsMm(el)

			// A. Header Kolom Tabel
			if el.ShowHeader && len(el.Columns) > 0 {
				curX := el.X
				for i, col := range el.Columns {
					wCol := colWidths[i]
					xPx := gdi.MmToPxX(curX)
					yPx := gdi.MmToPxY(curY)
					wPx := gdi.MmToPxX(wCol)
					hPx := gdi.MmToPxY(rowHeightMm)

					hdrAlign := col.HeaderAlign
					if hdrAlign == "" {
						hdrAlign = el.HeaderAlign
					}
					if hdrAlign == "" {
						hdrAlign = col.Align
					}
					hdrValign := col.HeaderValign
					if hdrValign == "" {
						hdrValign = "middle"
					}

					rc := winapi.RECT{
						Left:   xPx + padPxX,
						Top:    yPx + padPxY,
						Right:  xPx + wPx - padPxX,
						Bottom: yPx + hPx - padPxY,
					}
					gdi.DrawTextBoxValign(col.Title, hFontBold, rc, hdrAlign, hdrValign)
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
			}

			// B. Looping Baris Data Dinamis
			if rawArr, ok := doc[dataKey]; ok {
				if slice, ok := rawArr.([]interface{}); ok {
					for _, item := range slice {
						itemMap, ok := item.(map[string]interface{})
						if !ok {
							continue
						}

						currentRowHeightMm := rowHeightMm
						if el.AutoRowHeight {
							for i, col := range el.Columns {
								wCol := colWidths[i]
								val := ""
								if v, exists := itemMap[col.Key]; exists {
									val = fmt.Sprintf("%v", v)
								}
								// Kolom bentuk tidak dirender sebagai teks, jadi tidak menambah tinggi baris
								if val != "" && col.CellShape == "" {
									wPx := gdi.MmToPxX(wCol) - 2*padPxX
									if wPx < 1 {
										wPx = 1
									}
									hPxNeeded := gdi.MeasureTextBoxPx(val, hFontNormal, wPx)
									hMmNeeded := gdi.PxToMmY(hPxNeeded + 2*padPxY)
									if hMmNeeded > currentRowHeightMm {
										currentRowHeightMm = hMmNeeded
									}
								}
							}
						}

						curX := el.X
						for i, col := range el.Columns {
							wCol := colWidths[i]
							val := ""
							if v, exists := itemMap[col.Key]; exists {
								val = fmt.Sprintf("%v", v)
							}

							xPx := gdi.MmToPxX(curX)
							yPx := gdi.MmToPxY(curY)
							wPx := gdi.MmToPxX(wCol)
							hPx := gdi.MmToPxY(currentRowHeightMm)

							rc := winapi.RECT{
								Left:   xPx + padPxX,
								Top:    yPx + padPxY,
								Right:  xPx + wPx - padPxX,
								Bottom: yPx + hPx - padPxY,
							}
							cellValign := col.Valign
							if cellValign == "" {
								cellValign = "middle"
							}
							if col.CellShape != "" {
								drawCellShape(gdi, col, col.Align, cellValign, curX, curY, wCol, currentRowHeightMm, padMm)
							} else {
								gdi.DrawTextBoxValign(val, hFontNormal, rc, col.Align, cellValign)
							}
							if el.FullBorder {
								gdi.DrawRectMm(curX, curY, wCol, currentRowHeightMm)
							}
							curX += wCol
						}
						curY += currentRowHeightMm
					}
				}
			}

			gdi.DeleteFont(hFontNormal)
			gdi.DeleteFont(hFontBold)

		default:
			renderSingleElement(gdi, el, elY, doc, tpl.WidthMm)
		}
	}
}
