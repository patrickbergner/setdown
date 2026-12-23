package main

import (
	"bytes"
	"cmp"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// lineTexts returns the text of each line of a page from the top down, the runs on one baseline joined.
func lineTexts(p pdfProps, page int) []string {
	runs := slices.Clone(p.placed[page-1])
	slices.SortStableFunc(runs, func(a, b placedRun) int {
		if math.Abs(a.y-b.y) > 1 {
			return cmp.Compare(a.y, b.y)
		}
		return cmp.Compare(a.x, b.x)
	})
	var texts []string
	for i, r := range runs {
		if i > 0 && math.Abs(r.y-runs[i-1].y) <= 1 {
			texts[len(texts)-1] += r.text
		} else {
			texts = append(texts, r.text)
		}
	}
	return texts
}

// TestQuotes sets straight and typed quotes as the language has them. An apostrophe stays one, also after a digit and at
// the start of a word, where Typst's smart quotes would make it a prime or an opening quote.
func TestQuotes(t *testing.T) {
	for _, tt := range []struct{ lang, markdown, want string }{
		{"en", `The 1990's, Apple's '90s, 'single', "version 2" and 'version 3', 5' 10".`,
			"The 1990’s, Apple’s ’90s, ‘single’, “version 2” and ‘version 3’, 5′ 10″."},
		{"en", "Typed: the 1990’s, ’tis, “double” and ‘single’.", "Typed: the 1990’s, ’tis, “double” and ‘single’."},
		{"de", `Andi's "Zitat", 'halbe', „getippte“, “englische” und die 1990'er.`,
			"Andi’s „Zitat“, ‚halbe‘, „getippte“, „englische“ und die 1990’er."},
	} {
		if got := strings.Join(lineTexts(convertPDF(t, tt.markdown+"\n", "--lang", tt.lang), 1), "|"); got != tt.want {
			t.Errorf("%s: %q becomes %q, want %q", tt.lang, tt.markdown, got, tt.want)
		}
	}
}

// TestCodeAsWritten checks that code keeps its characters, quotes and spaces among them, in a block and in a line,
// where the PDF's text holds a space for each space.
func TestCodeAsWritten(t *testing.T) {
	block := []string{`s = „tief“ + “hoch” + ‚x‘ + 'y'`, `re = "[“”„‘’‚]" # § 13 Abs. 3 Nr. 1`, `v = "it’s"`}
	inline := `git commit -m "„§ 5“"`
	p := convertPDF(t, "```\n"+strings.Join(block, "\n")+"\n```\n\n`"+inline+"`\n", "--lang", "de")
	got := lineTexts(p, 1)
	for i, want := range append(block, inline) {
		if i >= len(got) || got[i] != want {
			t.Fatalf("code %q, want %q and %q", got, block, inline)
		}
	}
	// A no-break space would look the same.
	if strings.Contains(strings.Join(got, ""), "\u00a0") {
		t.Errorf("a no-break space in code: %q", got)
	}
}

// TestLinks converts links that Typst alone would stop at: one to a heading the document lacks, one to nowhere, and
// those to and from an HTML anchor. What leads nowhere stays plain text.
func TestLinks(t *testing.T) {
	const doc = "# Größe\n\n[eins](#größe) [zwei](#gr%C3%B6%C3%9Fe) [drei](#ziel) [vier](#fehlt) [fünf](#)\n\n" +
		"<a name=\"ziel\"></a>Ziel <a href=\"#ziel\">sechs</a> <a href=\"#fehlt\">sieben</a> <a>acht</a>\n"
	work := sandbox(t)
	in := filepath.Join(work, "links.md")
	if err := os.WriteFile(in, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code, _ := run([]string{in}, &stdout, &stderr); code != 0 || strings.Contains(stderr.String(), "warning:") {
		t.Fatalf("exit %d\n%s", code, stderr.String())
	}
	out := filepath.Join(work, "links.pdf")
	if n := len(regexp.MustCompile(`/Subtype\s*/Link\b`).FindAll(pdfContent(t, out), -1)); n != 4 {
		t.Errorf("%d links, want 4: eins, zwei, drei and sechs", n)
	}
	p, err := readPDF(out)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(lineTexts(p, 1), "|"), "Größe|eins zwei drei vier fünf|Ziel sechs sieben acht"; got != want {
		t.Errorf("text %q, want %q", got, want)
	}
}

// TestImagePathsAndSizes draws an image whose path is written as a URL and gives its width as HTML does.
func TestImagePathsAndSizes(t *testing.T) {
	work := sandbox(t)
	files := backgroundFiles(t, work)
	if err := os.Rename(files["bg.png"], filepath.Join(work, "ein Bild (ä).png")); err != nil {
		t.Fatal(err)
	}
	textWidth := a4Width - 2*mm20
	const path = "ein%20Bild%20(%C3%A4).png"
	for _, tt := range []struct {
		markdown string
		width    float64 // in pt, 0 for the image's own
	}{
		{"![Ein Bild](" + path + ")", 0},
		{`<img src="` + path + `" width="50">`, 50},
		{`<img src="` + path + `" width="50px">`, 50},
		{`<img src="` + path + `" width="33.5%">`, 0.335 * textWidth},
		{`<img src="` + path + `" width="wide">`, 0}, // not a width, so left out as browsers do
	} {
		in := filepath.Join(work, "image.md")
		if err := os.WriteFile(in, []byte(tt.markdown+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code, _ := run([]string{in}, &stdout, &stderr); code != 0 {
			t.Errorf("%s: exit %d\n%s", tt.markdown, code, stderr.String())
			continue
		}
		p, err := readPDF(filepath.Join(work, "image.pdf"))
		if err != nil {
			t.Fatal(err)
		}
		if len(p.drawn[0]) != 1 {
			t.Errorf("%s: draws %+v, want one image", tt.markdown, p.drawn[0])
		} else if width := p.drawn[0][0].x1 - p.drawn[0][0].x0; tt.width > 0 && math.Abs(width-tt.width) > 0.5 {
			t.Errorf("%s: %.2f pt wide, want %.2f", tt.markdown, width, tt.width)
		}
	}
}

// TestQuoteAttribution keeps the attribution that Typst code in a comment gives a quote.
func TestQuoteAttribution(t *testing.T) {
	doc := "<!--raw-typst #quote(block: true, attribution: [Goethe])[Es irrt der Mensch.]-->\n\n> Ohne Quelle.\n"
	if got := strings.Join(lineTexts(convertPDF(t, doc), 1), "|"); got != "Es irrt der Mensch.|— Goethe|Ohne Quelle." {
		t.Errorf("text %q", got)
	}
}
