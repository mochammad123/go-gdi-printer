package templating

// resolvedColumnWidthsMm returns per-column widths in mm, scaled to el.Width when set.
func resolvedColumnWidthsMm(el TemplateElement) []float64 {
	if len(el.Columns) == 0 {
		return nil
	}
	widths := make([]float64, len(el.Columns))
	sum := 0.0
	for i, col := range el.Columns {
		w := col.Width
		if w <= 0 {
			w = 20.0
		}
		widths[i] = w
		sum += w
	}
	target := sum
	if el.Width > 0 {
		target = el.Width
	}
	if sum > 0 && target > 0 && absMm(target-sum) > 0.01 {
		scale := target / sum
		for i := range widths {
			widths[i] *= scale
		}
	}
	return widths
}

func columnWidthAt(el TemplateElement, colIdx int) float64 {
	widths := resolvedColumnWidthsMm(el)
	if colIdx < 0 || colIdx >= len(widths) {
		return 20.0
	}
	return widths[colIdx]
}

func absMm(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}