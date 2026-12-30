package graph

import (
	"errors"
	"testing"
)

func TestRequireNonEmptyChapterPages(t *testing.T) {
	pages := []string{"https://images.example/1.jpg", "https://images.example/2.jpg"}
	got, err := requireNonEmptyChapterPages(pages)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != len(pages) || got[0] != pages[0] || got[1] != pages[1] {
		t.Fatalf("page order changed: got %v, want %v", got, pages)
	}
}

func TestRequireNonEmptyChapterPagesMarksEmptyResponseAsRetryable(t *testing.T) {
	got, err := requireNonEmptyChapterPages([]string{})
	if len(got) != 0 || !errors.Is(err, errEmptyChapterPageList) {
		t.Fatalf("empty result = %v, %v; want retryable empty-page sentinel", got, err)
	}
}
