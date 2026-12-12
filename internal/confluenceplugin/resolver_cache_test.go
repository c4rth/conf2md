package confluenceplugin

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

func TestResolverParsesEachPageOnceAndReturnsCopies(t *testing.T) {
	page := &goconfluence.Content{ID: "7", Body: goconfluence.Body{Storage: goconfluence.Storage{Value: `<p>hi</p>
<ac:structured-macro ac:name="gliffy"><ac:parameter ac:name="pageid">9</ac:parameter><ac:parameter ac:name="name">d</ac:parameter></ac:structured-macro>`}}}
	resolver := NewResolver(nil)

	first, err := resolver.parsedBody(context.Background(), page)
	if err != nil {
		t.Fatal(err)
	}
	first.RemoveChild(first.FirstChild)
	page.Body.Storage.Value = "changed after the first parse"

	second, err := resolver.parsedBody(context.Background(), page)
	if err != nil {
		t.Fatal(err)
	}
	if first == second || second.FirstChild == nil || second.FirstChild.Data != "p" {
		t.Fatalf("second parsedBody() should return an untouched copy of the cached tree, got %+v", second.FirstChild)
	}

	want := []GliffyReference{{PageID: "9", Name: "d"}}
	if got, err := resolver.GliffyReferences(page); err != nil || len(got) != 1 || got[0] != want[0] {
		t.Errorf("GliffyReferences(7) = %v, %v, want %v", got, err, want)
	}
}

type blockingResolverSource struct {
	page *goconfluence.Content

	getCalls     atomic.Int32
	resolveCalls atomic.Int32

	getStarted     chan struct{}
	releaseGet     chan struct{}
	resolveStarted chan struct{}
	releaseResolve chan struct{}

	getStartedOnce     sync.Once
	releaseGetOnce     sync.Once
	resolveStartedOnce sync.Once
	releaseResolveOnce sync.Once
}

func newBlockingResolverSource(page *goconfluence.Content) *blockingResolverSource {
	return &blockingResolverSource{
		page:           page,
		getStarted:     make(chan struct{}),
		releaseGet:     make(chan struct{}),
		resolveStarted: make(chan struct{}),
		releaseResolve: make(chan struct{}),
	}
}

func (s *blockingResolverSource) ResolvePageID(ctx context.Context, _, _ string) (string, error) {
	s.resolveCalls.Add(1)
	s.resolveStartedOnce.Do(func() { close(s.resolveStarted) })
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-s.releaseResolve:
		return s.page.ID, nil
	}
}

func (s *blockingResolverSource) GetPage(ctx context.Context, _ string, _ bool) (*goconfluence.Content, error) {
	s.getCalls.Add(1)
	s.getStartedOnce.Do(func() { close(s.getStarted) })
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.releaseGet:
		return s.page, nil
	}
}

func (s *blockingResolverSource) Search(context.Context, goconfluence.SearchQuery) (*goconfluence.Search, error) {
	return nil, nil
}

func (s *blockingResolverSource) unblockGet() {
	s.releaseGetOnce.Do(func() { close(s.releaseGet) })
}

func (s *blockingResolverSource) unblockResolve() {
	s.releaseResolveOnce.Do(func() { close(s.releaseResolve) })
}

func TestResolverGetPageDeduplicatesConcurrentLoads(t *testing.T) {
	page := testPage("7", "SPACE", "<p>target</p>")
	source := newBlockingResolverSource(page)
	defer source.unblockGet()
	resolver := NewResolver(source)

	leaderResult := make(chan error, 1)
	go func() {
		_, err := resolver.getPage(t.Context(), page.ID)
		leaderResult <- err
	}()
	<-source.getStarted

	ctx, cancel := context.WithCancel(t.Context())
	waiterStarted := make(chan struct{})
	waiterResult := make(chan error, 1)
	go func() {
		close(waiterStarted)
		_, err := resolver.getPage(ctx, page.ID)
		waiterResult <- err
	}()
	<-waiterStarted
	cancel()
	if err := <-waiterResult; !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting getPage() error = %v, want context.Canceled", err)
	}

	source.unblockGet()
	if err := <-leaderResult; err != nil {
		t.Fatalf("leading getPage() error = %v", err)
	}
	if got := source.getCalls.Load(); got != 1 {
		t.Errorf("GetPage() calls = %d, want 1", got)
	}
}

func TestResolverPageReferenceDeduplicatesConcurrentLookups(t *testing.T) {
	page := testPage("7", "SPACE", "<p>target</p>")
	source := newBlockingResolverSource(page)
	defer source.unblockResolve()
	source.unblockGet()
	resolver := NewResolver(source)

	doc, err := parseStorage(`<ac:structured-macro ac:name="include"><ac:parameter ac:name="page">Title</ac:parameter></ac:structured-macro>`)
	if err != nil {
		t.Fatal(err)
	}
	macro := findFirstElement(doc, "ac:structured-macro")

	leaderResult := make(chan error, 1)
	go func() {
		_, err := resolver.resolvePageReference(t.Context(), macro, "SPACE")
		leaderResult <- err
	}()
	<-source.resolveStarted

	ctx, cancel := context.WithCancel(t.Context())
	waiterStarted := make(chan struct{})
	waiterResult := make(chan error, 1)
	go func() {
		close(waiterStarted)
		_, err := resolver.resolvePageReference(ctx, macro, "SPACE")
		waiterResult <- err
	}()
	<-waiterStarted
	cancel()
	if err := <-waiterResult; !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting resolvePageReference() error = %v, want context.Canceled", err)
	}

	source.unblockResolve()
	if err := <-leaderResult; err != nil {
		t.Fatalf("leading resolvePageReference() error = %v", err)
	}
	if got := source.resolveCalls.Load(); got != 1 {
		t.Errorf("ResolvePageID() calls = %d, want 1", got)
	}
}

type observedWaiterContext struct {
	context.Context
	doneCalled chan struct{}
	doneOnce   sync.Once
}

func (c *observedWaiterContext) Done() <-chan struct{} {
	c.doneOnce.Do(func() { close(c.doneCalled) })
	return c.Context.Done()
}

func TestResolverCallForwardsPanicsToWaiters(t *testing.T) {
	resolver := NewResolver(nil)
	started := make(chan struct{})
	unblock := make(chan struct{})
	leaderPanic := make(chan any, 1)
	var unblockOnce sync.Once
	releaseLeader := func() { unblockOnce.Do(func() { close(unblock) }) }
	defer releaseLeader()

	go func() {
		defer func() { leaderPanic <- recover() }()
		_, _ = call(resolver, t.Context(), "panic", func() (string, error) {
			close(started)
			<-unblock
			panic("shared panic")
		})
	}()
	<-started

	waiterCtx := &observedWaiterContext{
		Context:    t.Context(),
		doneCalled: make(chan struct{}),
	}
	waiterPanic := make(chan any, 1)
	go func() {
		defer func() { waiterPanic <- recover() }()
		_, _ = call(resolver, waiterCtx, "panic", func() (string, error) {
			return "unexpected", nil
		})
	}()
	select {
	case <-waiterCtx.doneCalled:
	case got := <-waiterPanic:
		releaseLeader()
		<-leaderPanic
		t.Fatalf("waiter completed before joining the in-flight call with panic %v", got)
	case <-time.After(5 * time.Second):
		releaseLeader()
		<-leaderPanic
		t.Fatal("waiter did not join the in-flight call")
	}
	releaseLeader()

	if got := <-leaderPanic; got != "shared panic" {
		t.Errorf("leader panic = %v, want %q", got, "shared panic")
	}
	if got := <-waiterPanic; got != "shared panic" {
		t.Errorf("waiter panic = %v, want %q", got, "shared panic")
	}
}

func TestResolverForgetDropsPageCaches(t *testing.T) {
	page := &goconfluence.Content{ID: "7", Body: goconfluence.Body{Storage: goconfluence.Storage{Value: "<p>hi</p>"}}}
	resolver := NewResolver(nil)
	resolver.pages["7"] = page
	resolver.refs["space:Title"] = "7"
	resolver.refs["space:Other"] = "8"
	if _, err := resolver.parsedBody(context.Background(), page); err != nil {
		t.Fatal(err)
	}

	resolver.Forget("7")
	var nilResolver *Resolver
	nilResolver.Forget("7")

	if len(resolver.pages) != 0 || len(resolver.parsed) != 0 {
		t.Errorf("Forget left pages=%d parsed=%d entries", len(resolver.pages), len(resolver.parsed))
	}
	if _, ok := resolver.refs["space:Title"]; ok || resolver.refs["space:Other"] != "8" {
		t.Errorf("Forget should only drop title lookups of the forgotten page, got %v", resolver.refs)
	}
}
