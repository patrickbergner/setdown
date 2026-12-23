package main

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// convertText converts Markdown with the given options and returns the text of each page of the PDF.
func convertText(t *testing.T, markdown string, args ...string) [][]string {
	t.Helper()
	return convertPDF(t, markdown, args...).text
}

// convertPDF converts Markdown with the given options and returns what the PDF holds. It fails the test if the
// conversion fails or Typst warns.
func convertPDF(t *testing.T, markdown string, args ...string) pdfProps {
	t.Helper()
	work := sandbox(t)
	in := filepath.Join(work, "doc.md")
	if err := os.WriteFile(in, []byte(markdown), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code, sig := run(append(args, in), &stdout, &stderr); code != 0 || sig != nil {
		t.Fatalf("exit %d, signal %v\n%s", code, sig, stderr.String())
	}
	if strings.Contains(stderr.String(), "warning:") {
		t.Errorf("Typst warns:\n%s", stderr.String())
	}
	p, err := readPDF(filepath.Join(work, "doc.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// markers returns the runs of text that are list markers, in order.
func markers(pages [][]string, candidates ...string) []string {
	var found []string
	for _, runs := range pages {
		for _, r := range runs {
			for _, c := range candidates {
				if r == c {
					found = append(found, r)
				}
			}
		}
	}
	return found
}

const markersDoc = `---
bullet: •
numbering: 1)
---

From the front matter:

- one
  - nested

1. first
   1. nested

<!--raw-typst #set enum(numbering: "a)")-->

From here on lettered:

1. alpha
2. beta

<!--raw-typst #set enum(numbering: "1.a.i.")-->

1. one
   1. two
      1. three
      2. three again

<!--raw-typst #set list(marker: ([▸], [–]))-->

- arrow
  - dash

- outer
  <!--raw-typst #set list(marker: [★])-->
  - only in this item
- outer again
  - back to the level's marker
`

func TestListMarkers(t *testing.T) {
	got := markers(convertText(t, markersDoc), "•", "–", "▸", "★", "1)", "a)", "b)", "1.", "a.", "i.", "ii.")
	want := []string{
		"•", "•", "1)", "1)", // the front matter's bullet and numbering, at every level
		"a)", "b)", // a set rule in a comment, from there on
		"1.", "a.", "i.", "ii.", // a pattern with a counting symbol per level
		"▸", "–", // a marker per level
		"▸", "★", "▸", "–", // a set rule inside an item applies to that item only
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("markers %q\nwant    %q", got, want)
	}
}

func TestListMarkerOptions(t *testing.T) {
	doc := "---\nbullet: •\nnumbering: i.\n---\n\n- one\n\n1. first\n"
	got := markers(convertText(t, doc, "--bullet", "▸", "--numbering=(a)"), "•", "▸", "i.", "(a)")
	if want := []string{"▸", "(a)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("markers %q, want %q: the options win over the front matter", got, want)
	}
}

func TestListMarkerErrors(t *testing.T) {
	work := sandbox(t)
	in := filepath.Join(work, "doc.md")
	if err := os.WriteFile(in, []byte("---\nnumbering: 1.\n---\n\n1. one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	// YAML reads an unquoted 1. as a number.
	if code, _ := run([]string{in}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "numbering must be a pattern in quotes") {
		t.Errorf("exit %d, stderr %q", code, stderr.String())
	}
}

// TestItemsWithoutText converts lists with items that hold nothing, or nothing cmarker says what it is: the template
// looks into the items to lay the lists out.
func TestItemsWithoutText(t *testing.T) {
	doc := "-\n- two\n- three\n\n1. one\n2.\n3. three\n\n<ul><li></li><li>b</li><li>c</li></ul>\n\n" +
		"Lead-in:\n\n<!--raw-typst #let unused = 1-->\n\n- <code>a</code>\n- b\n- c\n\n<pre><code>x</code></pre>\n"
	got := markers(convertText(t, doc), "–", "1.", "2.", "3.")
	if want := []string{"–", "–", "–", "1.", "2.", "3.", "–", "–", "–", "–", "–", "–"}; !reflect.DeepEqual(got, want) {
		t.Errorf("markers %q, want %q", got, want)
	}
}

// itemsDoc has list items in which a paragraph that leads into a nested list or a table follows a paragraph, a code
// block and a quote.
const itemsDoc = `1. A first paragraph.

   A second one:

   - nested
   - nested too

2. Some code:

   ~~~
   code
   ~~~

   Then a table:

   | a | b |
   |---|---|
   | 1 | 2 |

3. Last.

   > A quote.

   After it:

   - nested
`

// TestItemParagraphs checks that such a paragraph keeps its distance to what stands above it: no two lines are closer
// than the text is large. Both ways of laying out lists count, the template's and, with tags, Typst's own.
func TestItemParagraphs(t *testing.T) {
	for _, level := range []string{"default", "a3b"} {
		p := convertPDF(t, itemsDoc, "--pdf-level", level)
		var ys []float64
		for _, r := range p.placed[0] {
			ys = append(ys, r.y)
		}
		sort.Float64s(ys)
		for i := 1; i < len(ys); i++ {
			if d := ys[i] - ys[i-1]; d > 1 && d < 11 {
				t.Errorf("%s: a line at %.1f pt and the next %.1f pt below it, which overlap", level, ys[i-1], d)
			}
		}
	}
}

// TestLeadInWidth checks that a paragraph that leads into a list is as wide as any other, in an item as well: a bold
// word at the end of its justified first line stands where it does in the same paragraph without a list.
func TestLeadInWidth(t *testing.T) {
	const text = "A paragraph that ends in a colon introduces the list or table that follows, and the two are **kept** " +
		"together"
	for _, tt := range []struct{ name, plain, leadIn string }{
		{"paragraph", text + ".\n", text + ":\n\n- a\n- b\n"},
		{"item", "- An item: " + text + ".\n- b\n", "- An item: " + text + ":\n  - a\n- b\n"},
	} {
		at := func(markdown string) float64 {
			for _, r := range convertPDF(t, markdown).placed[0] {
				if strings.HasSuffix(r.font, "-Bold") {
					return r.x
				}
			}
			t.Fatalf("%s: no bold word", tt.name)
			return 0
		}
		if plain, leadIn := at(tt.plain), at(tt.leadIn); math.Abs(plain-leadIn) > 0.1 {
			t.Errorf("%s: the bold word starts at %.2f pt in the lead-in, %.2f pt without a list", tt.name, leadIn, plain)
		}
	}
}

// TestSingleItems checks that a list of items of up to three lines leaves none of them alone on a page, also where
// letters take more than one byte each and on landscape paper. As above, each case is further down its page.
func TestSingleItems(t *testing.T) {
	latin := strings.Repeat("An item of this list covers more than two lines. ", 8)
	cyrillic := strings.Repeat("Этот пункт занимает больше двух строк. ", 6)
	for _, tt := range []struct {
		name, frontMatter, item string
		from, to                int // the space above the list, in pt
	}{
		{"Cyrillic", "lang: ru\n", cyrillic, 580, 740},
		{"landscape", "landscape: true\n", latin, 320, 480},
	} {
		var doc strings.Builder
		doc.WriteString("---\n" + tt.frontMatter + "---\n\n")
		for space := tt.from; space <= tt.to; space += 10 {
			fmt.Fprintf(&doc, "<!--raw-typst #block(width: 100%%, height: %dpt)-->\n\n", space)
			for item := 1; item <= 4; item++ {
				fmt.Fprintf(&doc, "- %d/%d. %s\n", space, item, tt.item)
			}
			doc.WriteString("\n<!--raw-typst #pagebreak()-->\n\n")
		}
		pageOf := map[string]int{}
		p := convertPDF(t, doc.String())
		for page := range p.placed {
			for _, line := range lineTexts(p, page+1) {
				if name, _, ok := strings.Cut(strings.TrimPrefix(line, "–"), "."); ok && strings.Contains(name, "/") {
					pageOf[strings.TrimSpace(name)] = page + 1
				}
			}
		}
		for space := tt.from; space <= tt.to; space += 10 {
			at := func(item int) int { return pageOf[fmt.Sprintf("%d/%d", space, item)] }
			if at(1) == 0 || at(1) != at(2) || at(3) != at(4) {
				t.Errorf("%s: after %d pt, the items start on pages %d, %d, %d and %d", tt.name, space, at(1), at(2),
					at(3), at(4))
			}
		}
	}
}

// A paragraph ending in a colon stays on the page of the list it introduces, with and without a set rule between
// them. Each case pushes its lead-in further down the page, so some of them land at its foot.
func TestLeadInStaysWithList(t *testing.T) {
	var doc strings.Builder
	cases := 0
	for space := 600; space <= 730; space += 5 {
		for _, rule := range []string{"", "<!--raw-typst #set enum(numbering: \"1.\")-->\n\n"} {
			cases++
			fmt.Fprintf(&doc, "<!--raw-typst #block(width: 100%%, height: %dpt)-->\n\nLead %d:\n\n%s1. item %d\n2. second\n3. third\n\n"+
				"<!--raw-typst #pagebreak()-->\n\n", space, cases, rule, cases)
		}
	}
	pages := convertText(t, doc.String())
	pageOf := func(prefix string) int {
		for i, runs := range pages {
			for _, r := range runs {
				if strings.HasPrefix(r, prefix) {
					return i + 1
				}
			}
		}
		return 0
	}
	for c := 1; c <= cases; c++ {
		lead, item := pageOf(fmt.Sprintf("Lead %d:", c)), pageOf(fmt.Sprintf("item %d", c))
		if lead == 0 || lead != item {
			t.Errorf("case %d: the lead-in is on page %d, its list starts on page %d", c, lead, item)
		}
	}
}
