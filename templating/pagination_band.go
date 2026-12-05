package templating

// PlanBandFlowPages splits band flow segments across A4 pages.
func PlanBandFlowPages(
	tpl *DocumentTemplate,
	doc DocumentData,
	paper Paper,
	flow *PaginationFlow,
	pl PaginationLayout,
	segments []FlowSegment,
	repeatTableHeader bool,
) ([]PagePlan, error) {
	if len(segments) == 0 {
		return []PagePlan{{
			PageIndex: 0, PageCount: 1, IsLastPage: true,
			TableStartY: pl.FirstPageTableStartY, FlowBandMode: true,
			FlowSegmentStart: 0, FlowSegmentEnd: 0,
		}}, nil
	}
	hdrMm := 0.0
	if flow != nil && flow.DetailTable != nil {
		hdrMm = tableColumnHeaderHeightMm(flow.DetailTable)
	}

	var plans []PagePlan
	segIdx := 0
	for segIdx < len(segments) {
		isFirstPage := len(plans) == 0
		tableStartY := TableStartYForPage(pl, isFirstPage)
		remainH := sumSegmentHeights(segments, segIdx, len(segments))
		isLastCandidate := len(plans) == 0 && remainH <= bandPageAvail(pl, tableStartY, isFirstPage, true)+1e-6
		avail, tailOnPage := bandPageAvailForChunk(pl, tableStartY, isFirstPage, remainH, isLastCandidate)
		availLast := bandPageAvail(pl, tableStartY, isFirstPage, true)

		start := segIdx
		used := 0.0
		if segIdx < len(segments) && segments[segIdx].Kind == FlowSegTableRow && repeatTableHeader && hdrMm > 0 {
			used = hdrMm
		}
		for segIdx < len(segments) {
			h := segments[segIdx].HeightMm
			if used > 0 && used+h > avail+1e-6 {
				break
			}
			if used == 0 && h > avail {
				segIdx++
				break
			}
			restAfter := sumSegmentHeights(segments, segIdx+1, len(segments))
			if !tailOnPage && remainH > availLast+1e-6 && restAfter <= 1e-6 {
				break
			}
			used += h
			segIdx++
		}
		if start == segIdx {
			segIdx++
		}
		plans = append(plans, PagePlan{
			FlowBandMode:     true,
			FlowSegmentStart: start,
			FlowSegmentEnd:   segIdx,
			TableStartY:      tableStartY,
		})
	}

	pageCount := len(plans)
	for i := range plans {
		plans[i].PageIndex = i
		plans[i].PageCount = pageCount
		plans[i].IsLastPage = i == pageCount-1
	}
	_ = tpl
	_ = doc
	_ = paper
	return plans, nil
}