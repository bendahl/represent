package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func newTestServer() *Server {
	slides := []Slide{
		{
			IsFrontPage: true,
			Title:       "Test Presentation",
			Content:     []string{"Test subtitle"},
			Notes:       []string{"Introduction notes"},
		},
		{
			Title:   "Second Slide",
			Content: []string{"Second slide content"},
			Notes:   []string{"Second slide notes"},
		},
	}

	return NewServer(slides, "light", "light")
}

func TestServerViewer(t *testing.T) {
	srv := newTestServer()

	req := httptest.NewRequest(http.MethodGet, "/slides", nil)
	rec := httptest.NewRecorder()

	srv.viewer(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want HTML content type", got)
	}

	body := rec.Body.String()

	if !strings.Contains(body, "Test Presentation") {
		t.Error("viewer response should contain presentation title")
	}

	if !strings.Contains(body, "Test subtitle") {
		t.Error("viewer response should contain subtitle")
	}

	if !strings.Contains(body, `id="footer" hidden`) {
		t.Error("viewer response should hide presenter notes")
	}
}

func TestServerPresenter(t *testing.T) {
	srv := newTestServer()

	req := httptest.NewRequest(http.MethodGet, "/presenter", nil)
	rec := httptest.NewRecorder()

	srv.presenter(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	body := rec.Body.String()

	if !strings.Contains(body, "Test Presentation") {
		t.Error("presenter response should contain presentation title")
	}

	if !strings.Contains(body, "Introduction notes") {
		t.Error("presenter response should contain presenter notes")
	}
	if !strings.Contains(body, `id="footer"`) {
		t.Error("presenter response should contain notes footer")
	}

	if strings.Contains(body, `id="footer" hidden`) {
		t.Error("presenter notes should not be hidden")
	}

	if !strings.Contains(body, "Introduction notes") {
		t.Error("presenter response should contain presenter notes")
	}
}

func TestServerNavigation(t *testing.T) {
	tests := []struct {
		name     string
		start    int
		delta    int
		expected int
	}{
		{"next slide", 1, 1, 2},
		{"previous slide", 2, -1, 1},
		{"cannot advance beyond last slide", 2, 1, 2},
		{"cannot go before first slide", 1, -1, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newTestServer()
			srv.slideNum = tt.start

			got := srv.changeSlide(tt.delta)

			if got != tt.expected {
				t.Errorf("changeSlide(%d) = %d, want %d",
					tt.delta, got, tt.expected)
			}

			if got := srv.currentSlide(); got != tt.expected {
				t.Errorf("currentSlide() = %d, want %d",
					got, tt.expected)
			}
		})
	}
}

func TestServerNextAndPrevious(t *testing.T) {
	srv := newTestServer()

	t.Run("next", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/next", nil)
		rec := httptest.NewRecorder()

		srv.next(rec, req)

		if got := srv.currentSlide(); got != 2 {
			t.Errorf("currentSlide() = %d, want 2", got)
		}

		if !strings.Contains(rec.Body.String(), "Second Slide") {
			t.Error("next response should contain second slide")
		}
	})

	t.Run("previous", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/prev", nil)
		rec := httptest.NewRecorder()

		srv.prev(rec, req)

		if got := srv.currentSlide(); got != 1 {
			t.Errorf("currentSlide() = %d, want 1", got)
		}

		if !strings.Contains(rec.Body.String(), "Test Presentation") {
			t.Error("previous response should contain first slide")
		}
	})
}

func TestServerEventsHandler(t *testing.T) {
	srv := newTestServer()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	req := httptest.NewRequest(http.MethodGet, "/events", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	srv.eventsHandler(rec, req)

	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", got)
	}

	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}

	if got := rec.Header().Get("X-Accel-Buffering"); got != "no" {
		t.Errorf("X-Accel-Buffering = %q, want no", got)
	}
}

func TestServerReloadsMarkdownOnRequests(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		start   int
		handler func(*Server, http.ResponseWriter, *http.Request)
		want    string
	}{
		{"viewer", "/slides", 1, (*Server).viewer, "Updated title"},
		{"presenter", "/presenter", 1, (*Server).presenter, "Updated title"},
		{"next", "/next", 1, (*Server).next, "Updated second"},
		{"previous", "/prev", 2, (*Server).prev, "Updated title"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "slides.md")
			if err := os.WriteFile(path, []byte("# Updated title\nNew subtitle\n## Updated second\nNew content\n"), 0600); err != nil {
				t.Fatal(err)
			}
			srv := newTestServer()
			srv.inputMd = path
			srv.slideNum = tt.start
			rec := httptest.NewRecorder()
			tt.handler(srv, rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tt.want) {
				t.Fatalf("request did not use edited Markdown: status %d, body %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestServerReloadKeepsLastGoodDeck(t *testing.T) {
	for _, name := range []string{"missing file", "invalid notes", "empty file", "no headings"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "slides.md")
			if err := os.WriteFile(path, []byte("# Warm title\nSubtitle\n"), 0600); err != nil {
				t.Fatal(err)
			}
			srv := newTestServer()
			srv.inputMd = path
			srv.reloadSlides()
			var err error
			switch name {
			case "missing file":
				err = os.Remove(path)
			case "invalid notes":
				err = os.WriteFile(path, []byte("# Broken\n:notes-start\n:notes-start\n"), 0600)
			case "empty file":
				err = os.WriteFile(path, nil, 0600)
			case "no headings":
				err = os.WriteFile(path, []byte("Still typing a title"), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			srv.viewer(rec, httptest.NewRequest(http.MethodGet, "/slides", nil))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Warm title") {
				t.Fatalf("last good deck was not preserved: status %d, body %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestServerReloadClampsShortenedDeck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slides.md")
	if err := os.WriteFile(path, []byte("# Only slide\nContent\n"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := newTestServer()
	srv.inputMd = path
	srv.slideNum = 2
	rec := httptest.NewRecorder()
	srv.presenter(rec, httptest.NewRequest(http.MethodGet, "/presenter", nil))
	if srv.currentSlide() != 1 || !strings.Contains(rec.Body.String(), "Only slide") || !strings.Contains(rec.Body.String(), "1/1") {
		t.Fatalf("shortened deck was not clamped: slide %d, body %s", srv.currentSlide(), rec.Body.String())
	}
}

func TestServerReloadAndRenderConcurrently(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slides.md")
	if err := os.WriteFile(path, []byte("# Current title\nSubtitle\n## Current second\nContent\n"), 0600); err != nil {
		t.Fatal(err)
	}
	srv := newTestServer()
	srv.inputMd = path
	var workers sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := 0; i < 100; i++ {
				srv.reloadSlides()
				rec := httptest.NewRecorder()
				srv.serveSlide(rec, 2, false)
				if rec.Code != http.StatusOK {
					t.Errorf("render status = %d", rec.Code)
					return
				}
			}
		}()
	}
	workers.Wait()
}
