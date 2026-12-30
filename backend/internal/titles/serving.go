package titles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"tsunagu/backend/internal/db/sqlcgen"
)

type Fetch = sqlcgen.GetChapterDownloadContextRow

// ErrNoSource means no source of the chapter's title can be asked for it.
var ErrNoSource = errors.New("no installed source has this chapter")

// Serving decides which source a chapter is fetched from.
type Serving struct {
	q        *sqlcgen.Queries
	mu       sync.Mutex
	fallback map[int64]served // chapters being served by another source than their own
}

type served struct {
	fetch Fetch
	at    time.Time
}

const (
	// servedFor is how long a chapter keeps coming from the source that served it instead of its own.
	servedFor = 30 * time.Minute
	// maxFallbacks bounds what Serving remembers; past it, it starts over.
	maxFallbacks = 1024
)

func NewServing(q *sqlcgen.Queries) *Serving {
	return &Serving{q: q, fallback: map[int64]served{}}
}

func (s *Serving) remembered(chapterID int64) (Fetch, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.fallback[chapterID]
	if ok && time.Since(f.at) > servedFor {
		delete(s.fallback, chapterID)
		return Fetch{}, false
	}
	return f.fetch, ok
}

func (s *Serving) remember(chapterID int64, f Fetch) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for id, e := range s.fallback {
		if now.Sub(e.at) > servedFor {
			delete(s.fallback, id)
		}
	}
	if len(s.fallback) >= maxFallbacks {
		s.fallback = map[int64]served{}
	}
	s.fallback[chapterID] = served{fetch: f, at: now}
}

func (s *Serving) forget(chapterID int64) {
	s.mu.Lock()
	delete(s.fallback, chapterID)
	s.mu.Unlock()
}

// own is how to fetch a chapter from its own source; ok is false when that source has no extension.
func (s *Serving) own(ctx context.Context, chapterID int64) (Fetch, bool, error) {
	f, err := s.q.GetChapterDownloadContext(ctx, chapterID)
	if errors.Is(err, sql.ErrNoRows) {
		return f, false, nil
	}
	return f, err == nil, err
}

func (s *Serving) alternates(ctx context.Context, chapterID int64, own Fetch, haveOwn bool) ([]Fetch, error) {
	rows, err := s.q.ListChapterAlternates(ctx, chapterID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	if !haveOwn {
		ch, err := s.q.GetChapter(ctx, chapterID)
		if err != nil {
			return nil, err
		}
		own = Fetch{ChapterID: ch.ID, ChapterTitle: ch.Title, ChapterNumber: ch.Number}
	}
	out := make([]Fetch, 0, len(rows))
	for _, alt := range rows {
		f, err := s.q.GetChapterDownloadContext(ctx, alt.ID)
		if err != nil {
			continue
		}
		g := own
		g.SourceEntryID, g.SourceChapterID, g.ExtensionPackageName = f.SourceEntryID, f.SourceChapterID, f.ExtensionPackageName
		if !haveOwn {
			g.LibraryTitle, g.ContentType, g.NameClash = f.LibraryTitle, f.ContentType, f.NameClash
		}
		out = append(out, g)
	}
	return out, nil
}

func sameFetchRoute(a, b Fetch) bool {
	return a.ExtensionPackageName == b.ExtensionPackageName &&
		a.SourceEntryID == b.SourceEntryID &&
		a.SourceChapterID == b.SourceChapterID
}

func (s *Serving) Candidates(ctx context.Context, chapterID int64) ([]Fetch, error) {
	own, haveOwn, err := s.own(ctx, chapterID)
	if err != nil {
		return nil, err
	}
	alts, err := s.alternates(ctx, chapterID, own, haveOwn)
	if err != nil {
		return nil, err
	}

	var out []Fetch
	if remembered, ok := s.remembered(chapterID); ok {
		// The fallback cache is only a hint. Revalidate it against current,
		// language-filtered alternatives before using it for downloads.
		valid := false
		for _, alt := range alts {
			if sameFetchRoute(remembered, alt) {
				out = append(out, remembered)
				valid = true
				break
			}
		}
		if !valid {
			s.forget(chapterID)
		}
	}
	if haveOwn {
		out = append(out, own)
	}
	out = append(out, alts...)
	if len(out) == 0 {
		return nil, fmt.Errorf("chapter %d: %w", chapterID, ErrNoSource)
	}

	seen := make(map[[3]string]bool, len(out))
	uniq := out[:0]
	for _, f := range out {
		k := [3]string{f.ExtensionPackageName, f.SourceEntryID, f.SourceChapterID}
		if !seen[k] {
			seen[k] = true
			uniq = append(uniq, f)
		}
	}
	return uniq, nil
}

// Current is how a chapter is being fetched now: the source serving it instead of its own, else its own.
func (s *Serving) Current(ctx context.Context, chapterID int64) (Fetch, error) {
	c, err := s.Candidates(ctx, chapterID)
	if err != nil {
		return Fetch{}, err
	}
	return c[0], nil
}

// Worked records the way a chapter was fetched, for a caller that went through Candidates itself.
func (s *Serving) Worked(chapterID int64, f Fetch) {
	if own, ok, err := s.own(context.Background(), chapterID); err == nil && ok && own == f {
		s.forget(chapterID)
		return
	}
	s.remember(chapterID, f)
}

func Try[T any](ctx context.Context, s *Serving, chapterID int64, fn func(Fetch) (T, error)) (T, Fetch, error) {
	var zero T
	var firstErr error
	own, haveOwn, err := s.own(ctx, chapterID)
	if err != nil {
		return zero, Fetch{}, err
	}

	remembered, hasRemembered := s.remembered(chapterID)
	var alts []Fetch
	altsLoaded := false
	if hasRemembered {
		// A remembered fallback may outlive a source-language or availability
		// change. Validate it before the cached route can serve another chapter.
		alts, err = s.alternates(ctx, chapterID, own, haveOwn)
		altsLoaded = true
		if err != nil {
			s.forget(chapterID)
			firstErr = err
		} else {
			valid := false
			for _, alt := range alts {
				if sameFetchRoute(remembered, alt) {
					valid = true
					break
				}
			}
			if valid {
				if v, fetchErr := fn(remembered); fetchErr == nil {
					return v, remembered, nil
				} else {
					if ctx.Err() != nil {
						return zero, remembered, ctx.Err()
					}
					firstErr = fetchErr
				}
			}
			if !valid || firstErr != nil {
				s.forget(chapterID)
			}
		}
	}

	if haveOwn {
		v, ownErr := fn(own)
		if ownErr == nil {
			return v, own, nil
		}
		if ctx.Err() != nil {
			return zero, own, ctx.Err()
		}
		if firstErr == nil {
			firstErr = ownErr
		}
	}

	if !altsLoaded {
		alts, err = s.alternates(ctx, chapterID, own, haveOwn)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			alts = nil
		}
	}
	for _, alt := range alts {
		if hasRemembered && sameFetchRoute(alt, remembered) {
			continue
		}
		v, fetchErr := fn(alt)
		if fetchErr == nil {
			s.remember(chapterID, alt)
			return v, alt, nil
		}
		if ctx.Err() != nil {
			return zero, alt, ctx.Err()
		}
		if firstErr == nil {
			firstErr = fetchErr
		}
	}
	if firstErr == nil {
		firstErr = fmt.Errorf("chapter %d: %w", chapterID, ErrNoSource)
	}
	return zero, own, firstErr
}
