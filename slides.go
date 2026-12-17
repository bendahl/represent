package main

import (
	"bufio"
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/template"

	"github.com/gomarkdown/markdown"
	mdhtml "github.com/gomarkdown/markdown/html"
	"github.com/gomarkdown/markdown/parser"
)

//go:embed libs/*
var templateFs embed.FS

//go:embed slide.html
var slideHtml []byte

type Slide struct {
	IsFrontPage bool
	Title       string
	Content     []string
	Notes       []string
	ThemeClass  string
}

func (s Slide) ContentAsHtml() string {
	mergedLines := strings.Join(s.Content, "\n")
	return renderHTML(mergedLines)
}

func (s Slide) NotesAsHtml() string {
	mergedLines := strings.Join(s.Notes, "\n")
	return renderHTML(mergedLines)
}

// ClassAttr returns the CSS classes for the slide container,
// joined cleanly: "title-slide" for the front page plus any
// per-slide theme class set via a `<!-- theme: NAME -->` directive.
func (s Slide) ClassAttr() string {
	classes := make([]string, 0, 2)
	if s.IsFrontPage {
		classes = append(classes, "title-slide")
	}
	if s.ThemeClass != "" {
		classes = append(classes, s.ThemeClass)
	}
	return strings.Join(classes, " ")
}

func generateSlides(outDir string, inputMd string, theme string, hljsTheme string) error {
	err := os.MkdirAll(outDir, 0755)
	if err != nil {
		return err
	}
	inFile, err := os.Open(inputMd)
	if err != nil {
		return err
	}
	defer inFile.Close()
	slides, err := split(io.Reader(inFile))
	if err != nil {
		return err
	}
	for idx, slide := range slides {
		slideNum := idx + 1
		outFile := filepath.Join(outDir, "content-"+strconv.Itoa(slideNum)+".html")
		renderedSlide, err := renderSlide(slide, false, slideNum, len(slides), theme, hljsTheme)
		if err != nil {
			return err
		}
		err = os.WriteFile(outFile, []byte(renderedSlide), 0755)
		if err != nil {
			return err
		}
	}
	err = copyLibs(outDir)
	if err != nil {
		return fmt.Errorf("failed to copy libs: %w", err)
	}
	srcDir := filepath.Join(filepath.Dir(inputMd), "assets")
	if _, err := os.Stat(srcDir); errors.Is(err, os.ErrNotExist) {
		fmt.Printf("assets dir not found. skipping... (expected path: %s)\n", srcDir)
		return nil
	}
	targetDir := filepath.Join(outDir, "assets")
	err = copyAssets(srcDir, targetDir)
	if err != nil {
		return fmt.Errorf("failed to copy assets: %w", err)
	}
	return nil
}

type RenderParams struct {
	IsPresenter  bool
	CurrentSlide int
	TotalSlides  int
	NextSlide    int
	PrevSlide    int
	Slide        Slide
	Theme        string
	HljsTheme    string
}

func toRenderParams(slide Slide, isPresenter bool, currentSlide int, totalSlides int, theme string, hljsTheme string) RenderParams {
	renderParams := RenderParams{
		IsPresenter:  isPresenter,
		CurrentSlide: currentSlide,
		TotalSlides:  totalSlides,
		Slide:        slide,
		Theme:        theme,
		HljsTheme:    hljsTheme,
	}
	if currentSlide < 2 {
		renderParams.PrevSlide = 1
	} else {
		renderParams.PrevSlide = currentSlide - 1
	}

	if currentSlide >= totalSlides {
		renderParams.NextSlide = totalSlides
	} else {
		renderParams.NextSlide = currentSlide + 1
	}

	return renderParams
}

func renderSlide(slide Slide, isPresenter bool, currentSlide int, totalSlides int, theme string, hljsTheme string) (string, error) {
	renderParams := toRenderParams(slide, isPresenter, currentSlide, totalSlides, theme, hljsTheme)
	tpl := template.Must(template.New("slide").Parse(string(slideHtml)))
	var buff bytes.Buffer
	err := tpl.Execute(&buff, renderParams)
	return buff.String(), err
}

func copyAssets(srcDir string, targetDir string) error {
	err := os.MkdirAll(targetDir, 0755)
	if err != nil {
		return err
	}
	return os.CopyFS(targetDir, os.DirFS(srcDir))
}

func copyLibs(targetDir string) error {
	return os.CopyFS(targetDir, templateFs)
}

func renderHTML(mergedLines string) string {
	extensions := parser.CommonExtensions |
		parser.AutoHeadingIDs

	p := parser.NewWithExtensions(extensions)
	renderer := mdhtml.NewRenderer(mdhtml.RendererOptions{
		Flags: mdhtml.CommonFlags,
	})
	res := string(markdown.ToHTML([]byte(mergedLines), p, renderer))
	return res
}

var (
	h1             = regexp.MustCompile(`^[\s]*#\s.*$`)
	h2             = regexp.MustCompile(`^[\s]*##\s.*$`)
	startNotes     = regexp.MustCompile("^:notes-start")
	endNotes       = regexp.MustCompile("^:notes-end")
	themeDirective = regexp.MustCompile(`<!--\s*theme:\s*([A-Za-z0-9_-]+)\s*-->`)
)

func split(md io.Reader) ([]Slide, error) {
	// Markdown code fences (``` and ~~~)
	codeFence := regexp.MustCompile(`^\s*(` + "`" + `{3,}|~{3,})`)

	// HTML code block tags
	htmlCodeTag := regexp.MustCompile(`(?i)</?(pre|code)\b[^>]*>`)

	mdScanner := bufio.NewScanner(md)
	inNotesSection := false
	inCodeBlock := false
	codeFenceMarker := ""
	htmlCodeDepth := 0

	// ignore leading blank lines
	onSlide := false
	var slide Slide
	var slides []Slide
	lineNum := 0

	for mdScanner.Scan() {
		curLine := mdScanner.Bytes()
		lineNum += 1

		// Handle Markdown code fences
		if inCodeBlock && codeFenceMarker != "" {
			line := strings.TrimSpace(string(curLine))
			if strings.HasPrefix(line, codeFenceMarker) &&
				(len(line) == len(codeFenceMarker) ||
					strings.TrimSpace(line[len(codeFenceMarker):]) == "") {
				inCodeBlock = false
				codeFenceMarker = ""
			}
			if onSlide {
				slide.Content = append(slide.Content, string(curLine))
			}
			continue
		}

		if !inCodeBlock {
			if match := codeFence.FindSubmatch(curLine); match != nil {
				codeFenceMarker = string(match[1])
				inCodeBlock = true
				if onSlide {
					slide.Content = append(slide.Content, string(curLine))
				}
				continue
			}
		}

		// Handle HTML code blocks (<pre>, <code>)
		htmlTags := htmlCodeTag.FindAll(curLine, -1)
		if inCodeBlock || htmlCodeDepth > 0 || len(htmlTags) > 0 {
			for _, tag := range htmlTags {
				if strings.HasPrefix(string(tag), "</") {
					if htmlCodeDepth > 0 {
						htmlCodeDepth--
					}
				} else if !strings.HasSuffix(string(tag), "/>") {
					htmlCodeDepth++
				}
			}

			inCodeBlock = htmlCodeDepth > 0

			if onSlide {
				slide.Content = append(slide.Content, string(curLine))
			}
			continue
		}

		switch {
		case startNotes.Match(curLine):
			if inNotesSection {
				return nil, fmt.Errorf("error on line %d: Nested notes are not allowed", lineNum)
			}
			inNotesSection = true
			continue
		case endNotes.Match(curLine):
			if !inNotesSection {
				return nil, fmt.Errorf("error on line %d: Superfluous :end-notes", lineNum)
			}
			inNotesSection = false
			continue
		case inNotesSection:
			slide.Notes = append(slide.Notes, string(curLine))
			continue
		case h1.Match(curLine):
			// handle special case where multiple presentations are combined in one md file
			if len(slide.Title) > 0 {
				slides = append(slides, slide)
			}
			onSlide = true
			normalizedTitle := normalizeTitle(string(curLine))
			slide = Slide{
				IsFrontPage: true,
				Title:       normalizedTitle,
			}
		case h2.Match(curLine):
			slides = append(slides, slide)
			onSlide = true
			normalizedTitle := normalizeTitle(string(curLine))
			slide = Slide{
				IsFrontPage: false,
				Title:       normalizedTitle,
			}
		case onSlide && themeDirective.Match(curLine):
			if m := themeDirective.FindSubmatch(curLine); m != nil {
				slide.ThemeClass = string(m[1])
			}
		case onSlide:
			slide.Content = append(slide.Content, string(curLine))
		}
	}

	err := mdScanner.Err()
	if err != nil {
		return nil, fmt.Errorf("failed to scan markdown: %w", err)
	}

	slides = append(slides, slide)
	return slides, nil
}

func normalizeTitle(rawTitle string) string {
	return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(rawTitle), "#"))
}
