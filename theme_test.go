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

func TestSlideClassAttr(t *testing.T) {
	for _, tt := range []struct {
		name  string
		slide Slide
		want  string
	}{
		{"plain slide", Slide{}, ""},
		{"title slide", Slide{IsFrontPage: true}, "title-slide"},
		{"variant", Slide{ThemeClass: "terminal"}, "terminal"},
		{"title variant", Slide{IsFrontPage: true, ThemeClass: "terminal"}, "title-slide terminal"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.slide.ClassAttr(); got != tt.want {
				t.Errorf("ClassAttr() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderSlideIncludesThemeClass(t *testing.T) {
	for _, presenter := range []bool{false, true} {
		slide := Slide{Title: "Example", ThemeClass: "two-columns"}
		page, err := renderSlide(slide, presenter, 1, 1, "theme.css", "highlight.css")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(page, `class="two-columns"`) {
			t.Errorf("rendered slide is missing its variant class: %s", page)
		}
	}
}

func TestSplitThemeDirectivesStayLocalToSlide(t *testing.T) {
	input := "# Title\n<!-- theme: cover -->\n## First\n<!-- theme: two-columns -->\n## Second\nPlain\n:notes-start\n<!-- theme: notes-only -->\n:notes-end\n"
	slides, err := split(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 3 {
		t.Fatalf("want 3 slides, got %d", len(slides))
	}
	for i, want := range []string{"cover", "two-columns", ""} {
		if slides[i].ThemeClass != want {
			t.Errorf("slide %d theme = %q, want %q", i, slides[i].ThemeClass, want)
		}
	}
}
