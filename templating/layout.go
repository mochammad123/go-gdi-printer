package templating

import "sort"

const (
	defaultTableDesignHeightMm = 15.0
	defaultBandDesignHeightMm  = 8.0
)

// layoutBlock represents a vertically growing region (repeating band or dynamic table).
type layoutBlock struct {
	ID       string
	Y        float64
	DesignH  float64
	ActualH  float64
	IsTable  bool
	sequence int
}

// verticalLayout holds cumulative Y offsets caused by dynamic blocks.
type verticalLayout struct {
	blocks  []layoutBlock
	offsets map[string]float64
}

// ComputeLayout measures every dynamic table and the (single) repeating band,
// then resolves how far each block and each following element must shift.
func bandNestedTableIDs(tpl *DocumentTemplate) map[string]bool {
	ids := make(map[string]bool)
	for i := range tpl.Elements {
		if tpl.Elements[i].Type != "band" {
			continue
		}
		for _, ch := range collectBandChildren(tpl, &tpl.Elements[i]) {
			if ch.Type == "table" {
				ids[ch.ID] = true
			}
		}
		break
	}
	return ids
}

func ComputeLayout(tpl *DocumentTemplate, doc DocumentData, measureTable func(TemplateElement) float64) verticalLayout {
	blocks := make([]layoutBlock, 0, len(tpl.Elements))
	bandTableIDs := bandNestedTableIDs(tpl)

	for i := range tpl.Elements {
		el := tpl.Elements[i]
		if el.Type == "band" {
			bandHeight := el.Height
			if bandHeight <= 0 {
				bandHeight = defaultBandDesignHeightMm
			}
			actualH := bandHeight
			items := bandItemRows(doc, &el)
			if flow, err := paginationFlowFromElement(tpl, &el); err == nil && flow.IsBand() {
				measureRow := func(tableEl TemplateElement, row map[string]interface{}) float64 {
					return MeasureTableRowHeightMm(tableEl, row)
				}
				segments := buildFlowSegments(tpl, flow, doc, measureRow, nil)
				if h := sumSegmentHeights(segments, 0, len(segments)); h > 0 {
					actualH = h
				}
			} else if n := len(items); n > 0 {
				actualH = float64(n) * bandHeight
			}
			blocks = append(blocks, layoutBlock{
				ID: el.ID, Y: el.Y, DesignH: bandHeight,
				ActualH: actualH,
			})
			break
		}
	}

	for i := range tpl.Elements {
		el := tpl.Elements[i]
		if el.Type != "table" {
			continue
		}
		if bandTableIDs[el.ID] {
			continue
		}
		designH := el.Height
		if designH <= 0 {
			designH = defaultTableDesignHeightMm
		}
		actualH := designH
		if measureTable != nil {
			actualH = measureTable(el)
		}
		blocks = append(blocks, layoutBlock{
			ID: el.ID, Y: el.Y, DesignH: designH, ActualH: actualH, IsTable: true,
		})
	}

	sort.SliceStable(blocks, func(i, j int) bool { return blocks[i].Y < blocks[j].Y })
	for i := range blocks {
		blocks[i].sequence = i
	}

	layout := verticalLayout{
		blocks:  blocks,
		offsets: make(map[string]float64, len(blocks)),
	}

	cumulative := 0.0
	for _, b := range blocks {
		layout.offsets[b.ID] = cumulative
		cumulative += blockDelta(b)
	}
	return layout
}

// blockDelta returns the extra vertical space a block consumes.
// Tables never shrink below their design height; bands may collapse to zero rows.
func blockDelta(b layoutBlock) float64 {
	delta := b.ActualH - b.DesignH
	if b.IsTable && delta < 0 {
		return 0
	}
	return delta
}

// TableOffset returns the Y offset for a table element (excluding its own growth).
func (l verticalLayout) TableOffset(id string) float64 {
	return l.offsets[id]
}

// BlockActualHeight returns the measured height of a dynamic block.
func (l verticalLayout) BlockActualHeight(id string) float64 {
	for _, b := range l.blocks {
		if b.ID == id {
			return b.ActualH
		}
	}
	return 0
}

// ShiftForY returns how far an element at design Y must move because of blocks above it.
func (l verticalLayout) ShiftForY(y float64) float64 {
	shift := 0.0
	for _, b := range l.blocks {
		if y+1e-9 >= b.Y+b.DesignH {
			shift += blockDelta(b)
		}
	}
	return shift
}
