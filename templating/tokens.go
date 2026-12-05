package templating

// EnrichDocumentPageTokens copies doc and adds 1-based page number tokens for text/barcode merge.
// plan nil → page 1 of 1 (non-paginated or single page).
func EnrichDocumentPageTokens(doc DocumentData, plan *PagePlan) DocumentData {
	pageNum := 1
	pageCount := 1
	if plan != nil {
		pageNum = plan.PageIndex + 1
		pageCount = plan.PageCount
		if pageCount < 1 {
			pageCount = 1
		}
		if pageNum < 1 {
			pageNum = 1
		}
	}
	out := make(DocumentData, len(doc)+4)
	for k, v := range doc {
		out[k] = v
	}
	out["page"] = pageNum
	out["page_number"] = pageNum
	out["page_count"] = pageCount
	out["page_total"] = pageCount
	return out
}