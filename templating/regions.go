package templating

import (
	"fmt"
	"strings"
)

// ResolvedRegions maps each element ID to its effective print region when pagination is active.
type ResolvedRegions map[string]string

// resolvePaginationTable returns the paginated flat table element or an error.
func resolvePaginationTable(tpl *DocumentTemplate) (*TemplateElement, error) {
	flow, err := resolvePaginationFlow(tpl)
	if err != nil {
		return nil, err
	}
	if flow.IsBand() {
		return nil, fmt.Errorf("pagination.tableElementId '%s' adalah band, bukan table", flow.Anchor.ID)
	}
	return flow.DetailTable, nil
}

func elementBottomMm(el TemplateElement) float64 {
	h := el.Height
	switch el.Type {
	case "text":
		if h <= 0 {
			fs := el.FontSize
			if fs <= 0 {
				fs = 10
			}
			h = fs * 0.75 * 0.352778 * 1.3
		}
	case "line":
		h = 1.0
	case "barcode":
		if h <= 0 {
			h = 7.5
		}
	case "image", "shape":
		if h <= 0 {
			h = 15.0
		}
	case "table":
		if h <= 0 {
			h = defaultTableDesignHeightMm
		}
	}
	return el.Y + h
}

// ResolvePrintRegions assigns printRegion for each element when pagination is enabled.
// Explicit printRegion on an element wins; otherwise infer from Y relative to flow anchor/footer/signature.
func ResolvePrintRegions(tpl *DocumentTemplate, flow *PaginationFlow) ResolvedRegions {
	regions := make(ResolvedRegions, len(tpl.Elements))
	if flow == nil || flow.Anchor == nil {
		return regions
	}
	anchor := flow.Anchor
	bandChildIDs := map[string]bool{}
	if flow.IsBand() && flow.Band != nil {
		for _, ch := range collectBandChildren(tpl, flow.Band) {
			bandChildIDs[ch.ID] = true
		}
	}

	footerTop := 0.0
	hasFooter := false
	lastPageTop := 0.0
	hasLastPage := false
	for _, el := range tpl.Elements {
		r := strings.TrimSpace(el.PrintRegion)
		if r == PrintRegionPageFooter {
			if !hasFooter || el.Y < footerTop {
				footerTop = el.Y
				hasFooter = true
			}
		}
		if r == PrintRegionLastPageOnly {
			if !hasLastPage || el.Y < lastPageTop {
				lastPageTop = el.Y
				hasLastPage = true
			}
		}
	}
	if !hasFooter {
		footerTop = tpl.HeightMm - 12.0
	}
	if !hasLastPage {
		lastPageTop = footerTop - 40.0
		if lastPageTop < anchor.Y+20 {
			lastPageTop = anchor.Y + 20
		}
	}

	for _, el := range tpl.Elements {
		if bandChildIDs[el.ID] {
			regions[el.ID] = ""
			continue
		}
		if el.ID == anchor.ID {
			regions[el.ID] = PrintRegionFlow
			continue
		}
		explicit := strings.TrimSpace(el.PrintRegion)
		if explicit != "" {
			regions[el.ID] = explicit
			continue
		}
		if el.Type == "band" {
			regions[el.ID] = ""
			continue
		}
		if el.Y >= footerTop-0.5 {
			regions[el.ID] = PrintRegionPageFooter
			continue
		}
		if el.Y >= lastPageTop-0.5 && el.Y < footerTop-0.5 {
			regions[el.ID] = PrintRegionLastPageOnly
			continue
		}
		if el.Y < anchor.Y+0.5 {
			regions[el.ID] = PrintRegionPageHeader
			continue
		}
		if el.Y > anchor.Y+0.5 {
			regions[el.ID] = PrintRegionLastPageOnly
		}
	}
	return regions
}

const continuationHeaderGapMm = 0.5

// PaginationLayout holds vertical zones for page planning.
type PaginationLayout struct {
	TableStartY              float64 // same as FirstPageTableStartY (design table Y)
	FirstPageTableStartY     float64
	ContinuationTableStartY  float64
	TableColumnHeaderMm      float64
	FooterTopY               float64
	LastPageReservedTop      float64 // legacy infer; not used as table bottom on last page
	TailAnchorY              float64
	TailGapFromTableMm       float64 // jarak desain antara bottom kotak tabel & anchor lastPageOnly
	TailBlockHeightMm        float64
	FirstPageReservedTop     float64 // min Y of firstPageOnly below table; 0 = tidak membatasi halaman 1
	PageHeightMm             float64
	SafetyPaddingMm          float64
}

func computeContinuationTableStartY(tpl *DocumentTemplate, anchor TemplateElement, regions ResolvedRegions) float64 {
	var repeatingBottom float64
	hasRepeating := false
	topMargin := anchor.Y
	for _, el := range tpl.Elements {
		if el.ID == anchor.ID {
			continue
		}
		if el.Y >= anchor.Y-0.5 {
			continue
		}
		if regions[el.ID] == "" {
			continue
		}
		if el.Y < topMargin {
			topMargin = el.Y
		}
		if regions[el.ID] == PrintRegionPageHeader {
			hasRepeating = true
			bottom := elementBottomMm(el)
			if bottom > repeatingBottom {
				repeatingBottom = bottom
			}
		}
	}
	if hasRepeating {
		return repeatingBottom + continuationHeaderGapMm
	}
	return topMargin
}

func buildPaginationLayout(tpl *DocumentTemplate, flow *PaginationFlow, regions ResolvedRegions) PaginationLayout {
	if flow == nil || flow.Anchor == nil {
		return PaginationLayout{PageHeightMm: tpl.HeightMm, SafetyPaddingMm: 2.0}
	}
	anchor := *flow.Anchor
	layout := PaginationLayout{
		TableStartY:             anchor.Y,
		FirstPageTableStartY:    anchor.Y,
		ContinuationTableStartY: computeContinuationTableStartY(tpl, anchor, regions),
		PageHeightMm:            tpl.HeightMm,
		SafetyPaddingMm:         2.0,
	}
	tableEl := flow.DetailTable
	if tableEl == nil {
		return layout
	}
	if !flow.IsBand() {
		rowHeight := tableEl.RowHeight
		if rowHeight <= 0 {
			rowHeight = 5.5
		}
		if tableEl.ShowHeader && len(tableEl.Columns) > 0 {
			layout.TableColumnHeaderMm = rowHeight
			if !tableEl.FullBorder {
				layout.TableColumnHeaderMm += 1.0
			}
		}
	}

	footerTop := tpl.HeightMm
	lastTop := tpl.HeightMm
	firstBelowTop := 0.0
	hasFooter, hasLast, hasFirstBelow := false, false, false
	for _, el := range tpl.Elements {
		r := regions[el.ID]
		switch r {
		case PrintRegionPageFooter:
			if !hasFooter || el.Y < footerTop {
				footerTop = el.Y
				hasFooter = true
			}
		case PrintRegionLastPageOnly:
			if !hasLast || el.Y < lastTop {
				lastTop = el.Y
				hasLast = true
			}
		case PrintRegionFirstPageOnly:
			if el.Y > anchor.Y+0.5 {
				if !hasFirstBelow || el.Y < firstBelowTop {
					firstBelowTop = el.Y
					hasFirstBelow = true
				}
			}
		}
	}
	if hasFooter {
		layout.FooterTopY = footerTop
	} else {
		layout.FooterTopY = tpl.HeightMm - 10.0
	}
	if hasLast {
		layout.LastPageReservedTop = lastTop
	} else {
		layout.LastPageReservedTop = layout.FooterTopY - 40.0
	}
	if hasFirstBelow {
		layout.FirstPageReservedTop = firstBelowTop
	}

	tailAnchor := 0.0
	tailBottom := 0.0
	hasTail := false
	for _, el := range tpl.Elements {
		if regions[el.ID] != PrintRegionLastPageOnly {
			continue
		}
		if !hasTail || el.Y < tailAnchor {
			tailAnchor = el.Y
			hasTail = true
		}
		bottom := elementBottomMm(el)
		if bottom > tailBottom {
			tailBottom = bottom
		}
	}
	if hasTail {
		layout.TailAnchorY = tailAnchor
		layout.TailBlockHeightMm = tailBottom - tailAnchor + layout.SafetyPaddingMm
		flowBottom := elementBottomMm(anchor)
		if flow.IsBand() && flow.Band != nil {
			flowBottom = flow.Band.Y + bandDesignHeight(flow.Band)
		}
		if gap := tailAnchor - flowBottom; gap > 0 {
			layout.TailGapFromTableMm = gap
		}
	}
	return layout
}

// TableStartYForPage returns the table origin Y for the given page index.
func TableStartYForPage(pl PaginationLayout, isFirstPage bool) float64 {
	if isFirstPage {
		return pl.FirstPageTableStartY
	}
	return pl.ContinuationTableStartY
}

// tablePageAvailForChunk returns the row-height budget for the current page. tailOnThisPage is
// true when all remaining rows plus lastPageOnly fit on this sheet (use reduced height).
func tablePageAvailForChunk(pl PaginationLayout, tableStartY float64, isFirstPage bool, remainH float64) (avail float64, tailOnThisPage bool) {
	availFull := tableAvailableHeightMm(pl, tableStartY, isFirstPage, false)
	availLast := tableAvailableHeightMm(pl, tableStartY, isFirstPage, true)
	if remainH <= availLast+1e-6 {
		return availLast, true
	}
	return availFull, false
}

func tableAvailableHeightMm(pl PaginationLayout, tableStartY float64, isFirstPage, isLastPage bool) float64 {
	bottom := pl.FooterTopY
	if isLastPage {
		bottom = pl.FooterTopY - pl.TailBlockHeightMm - pl.TailGapFromTableMm
		if bottom < tableStartY+pl.TableColumnHeaderMm+1 {
			bottom = tableStartY + pl.TableColumnHeaderMm + 1
		}
	}
	if isFirstPage && pl.FirstPageReservedTop > 0 && pl.FirstPageReservedTop < bottom {
		bottom = pl.FirstPageReservedTop
	}
	avail := bottom - tableStartY - pl.TableColumnHeaderMm - pl.SafetyPaddingMm
	if avail < 1 {
		return 1
	}
	return avail
}