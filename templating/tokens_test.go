package templating

import (
	"fmt"
	"strings"
	"testing"
)

func TestEnrichDocumentPageTokens(t *testing.T) {
	doc := EnrichDocumentPageTokens(DocumentData{"nama": "Ana"}, &PagePlan{PageIndex: 1, PageCount: 3})
	if doc["page"] != 2 || doc["page_count"] != 3 {
		t.Fatalf("unexpected tokens: %+v", doc)
	}
	text := "{{page}}/{{page_count}}"
	for k, v := range doc {
		if k == "nama" {
			continue
		}
		text = strings.ReplaceAll(text, "{{"+k+"}}", fmt.Sprintf("%v", v))
	}
	if text != "2/3" {
		t.Fatalf("merge result %q", text)
	}
	single := EnrichDocumentPageTokens(DocumentData{}, nil)
	if single["page"] != 1 || single["page_count"] != 1 {
		t.Fatalf("single page: %+v", single)
	}
}