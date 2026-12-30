package graph

import "errors"

var errEmptyChapterPageList = errors.New("source returned no pages for chapter")

// requireNonEmptyChapterPages makes an empty source response retryable by
// titles.Try, which can then attempt only the chapter's verified same-language
// alternatives. If every candidate is empty, Pages maps the sentinel back to
// the normal empty-page result shown by the reader.
func requireNonEmptyChapterPages(pages []string) ([]string, error) {
	if len(pages) == 0 {
		return nil, errEmptyChapterPageList
	}
	return pages, nil
}
