package sandbox

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"

	sandboxv1 "tsunagu/backend/internal/sandbox/gen/sandbox/v1"
)

type pageListTestServer struct {
	sandboxv1.UnimplementedExtensionServiceServer
	urls  []string
	calls atomic.Int32
}

func (s *pageListTestServer) LoadExtensions(_ context.Context, request *sandboxv1.LoadExtensionsRequest) (*sandboxv1.ExtensionList, error) {
	loaded := &sandboxv1.ExtensionList{}
	for _, extension := range request.GetExtensions() {
		loaded.Extensions = append(loaded.Extensions, &sandboxv1.Extension{
			Id: extension.GetExtensionId(), SourceId: 1, ContentType: sandboxv1.ContentType_MANGA,
		})
	}
	return loaded, nil
}

func (s *pageListTestServer) GetPages(_ context.Context, _ *sandboxv1.ChapterRequest) (*sandboxv1.PageList, error) {
	s.calls.Add(1)
	return &sandboxv1.PageList{PageUrls: s.urls}, nil
}

func newPageListTestClient(t *testing.T, implementation *pageListTestServer) *Client {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	server := grpc.NewServer()
	sandboxv1.RegisterExtensionServiceServer(server, implementation)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	client, err := NewClient(listener.Addr().String(), "")
	if err != nil { t.Fatal(err) }
	t.Cleanup(func() { _ = client.Close() })
	client.setExtensionLoadHooks(func(_ context.Context, requested string) (string, *sandboxv1.ExtensionToLoad, error) {
		return requested, &sandboxv1.ExtensionToLoad{
			ExtensionId: requested, JarPath: "/test/extension.jar", ContentType: sandboxv1.ContentType_MANGA,
		}, nil
	}, nil)
	return client
}

func TestGetPageURLsReturnsErrNoPagesAndDoesNotCacheEmptyLists(t *testing.T) {
	implementation := &pageListTestServer{}
	client := newPageListTestClient(t, implementation)
	extensionID, entryID, chapterID := "pagecache-empty-test", "/entry", "/chapter"
	InvalidatePageList(extensionID, entryID, chapterID)
	t.Cleanup(func() { InvalidatePageList(extensionID, entryID, chapterID) })
	for attempt := 0; attempt < 2; attempt++ {
		_, err := client.GetPageURLs(context.Background(), extensionID, entryID, chapterID)
		if !errors.Is(err, ErrNoPages) { t.Fatalf("attempt %d error = %v, want ErrNoPages", attempt+1, err) }
	}
	if got := implementation.calls.Load(); got != 2 { t.Fatalf("sandbox calls = %d, want 2 because empty results must not be cached", got) }
}

func TestGetPageURLsCachesNonEmptyLists(t *testing.T) {
	implementation := &pageListTestServer{urls: []string{"https://example.test/1.jpg", "https://example.test/2.jpg"}}
	client := newPageListTestClient(t, implementation)
	extensionID, entryID, chapterID := "pagecache-positive-test", "/entry", "/chapter"
	InvalidatePageList(extensionID, entryID, chapterID)
	t.Cleanup(func() { InvalidatePageList(extensionID, entryID, chapterID) })
	for attempt := 0; attempt < 2; attempt++ {
		urls, err := client.GetPageURLs(context.Background(), extensionID, entryID, chapterID)
		if err != nil || len(urls) != 2 { t.Fatalf("attempt %d returned %v, err=%v", attempt+1, urls, err) }
	}
	if got := implementation.calls.Load(); got != 1 { t.Fatalf("sandbox calls = %d, want 1 because successful page lists should be cached", got) }
}
