package main

import (
	"strings"
	"testing"
)

func TestSplitParsesThemeDirective(t *testing.T) {
	md := "# Title\n\nsubtitle\n\n## A slide\n\n<!-- theme: terminal -->\n\ncontent\n"
	slides, err := split(strings.NewReader(md))
	if err != nil {
		t.Fatalf("split returned error: %v", err)
	}
	if len(slides) != 2 {
		t.Fatalf("want 2 slides, got %d", len(slides))
	}
	if slides[0].ThemeClass != "" {
		t.Errorf("front page should have no theme class, got %q", slides[0].ThemeClass)
	}
	if slides[1].ThemeClass != "terminal" {
		t.Errorf("want theme class %q, got %q", "terminal", slides[1].ThemeClass)
	}
	if html := slides[1].ContentAsHtml(); strings.Contains(html, "theme:") {
		t.Errorf("theme directive leaked into rendered content: %s", html)
	}
}

func TestSplitIgnoresThemeDirectiveInsideCodeFence(t *testing.T) {
	md := "## A slide\n\n```bash\n<!-- theme: not-a-theme -->\n```\n"
	slides, err := split(strings.NewReader(md))
	if err != nil {
		t.Fatalf("split returned error: %v", err)
	}
	if len(slides) != 2 { // empty leading slide + the real one
		t.Fatalf("want 2 slides, got %d", len(slides))
	}
	if slides[1].ThemeClass != "" {
		t.Errorf("directive inside code fence must not set theme class, got %q", slides[1].ThemeClass)
	}
}
