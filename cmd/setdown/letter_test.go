package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// Where letter: din-lang puts things, in mm from the page's top left corner (see letter-head in the template): the
// window with the letter at rest at the bottom of a DIN lang envelope (39 to 84 mm) and the part of it that shows
// wherever the letter slides (from 50 mm), each less 1 mm to spare at its edges; the fold, the date's baseline and
// the top of the first line below the fold.
const (
	restTop, restBottom = 40.0, 83.0
	alwaysTop           = 51.0
	windowMiddle        = 61.5
	windowRight         = 100.0
	foldAt              = 99.0
	dateBaseline        = 90.0
	bodyTop             = 108.0
	senderBaseline      = 23.2
	// Source Serif 4's cap height in em, to find the top of a line from its baseline.
	serifCap = 0.67
	// How far a position may be off, in mm.
	slack = 0.05
)

// ptToMM converts points to millimeters.
func ptToMM(pt float64) float64 { return pt * 25.4 / 72 }

// A textLine is the runs set on one baseline on one side of the page, joined, in mm.
type textLine struct {
	text string
	x, y float64 // the start of the baseline, in mm from the page's left and top edges
	size float64 // the first run's, in pt
	font string  // the first run's
}

// top is where the line's capitals begin, in mm from the page's top edge.
func (l textLine) top() float64 { return l.y - serifCap*ptToMM(l.size) }

// textLines joins the runs of a page that share a baseline and a side of the page (left of the envelope's window's
// right edge or not), from the top of the page down.
func textLines(runs []placedRun) []textLine {
	var lines []textLine
	for _, r := range runs {
		x, y := ptToMM(r.x), ptToMM(r.y)
		joined := false
		for i, l := range lines {
			if math.Abs(l.y-y) < 0.01 && (l.x < windowRight) == (x < windowRight) {
				if x < l.x {
					lines[i].text, lines[i].x = r.text+l.text, x
				} else {
					lines[i].text += r.text
				}
				joined = true
				break
			}
		}
		if !joined {
			lines = append(lines, textLine{r.text, x, y, r.size, r.font})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].y != lines[j].y {
			return lines[i].y < lines[j].y
		}
		return lines[i].x < lines[j].x
	})
	return lines
}

const (
	testFrom = "from: [Erika Mustermann, Heidestraße 17, 51147 Köln]\n"
	testDate = "date: 9. Dezember 2026\n"
)

// recipient returns an address of n lines, its town last.
func recipient(n int) []string {
	all := []string{"Setzerei Beispiel GmbH", "Kundenservice", "Herrn Max Mustermann", "Postfach 12 34",
		"Am Bleisatz 3", "Hinterhaus", "12345 Musterstadt"}
	return append(append([]string{}, all[:n-1]...), all[len(all)-1])
}

// letterMarkdown is a letter with these front matter lines and to, and a short body.
func letterMarkdown(frontMatter string, to []string) string {
	var b strings.Builder
	b.WriteString("---\nletter: din-lang\n" + frontMatter)
	if to != nil {
		b.WriteString("to:\n")
		for _, l := range to {
			b.WriteString("  - " + l + "\n")
		}
	}
	b.WriteString("---\n\nSehr geehrte Damen und Herren,\n\nanbei die Unterlagen.\n")
	return b.String()
}

// TestLetterWindow checks where a letter puts the return address and the recipient: centered in the window with the
// letter at rest, but never so high that the recipient's lines leave what shows wherever the letter slides; the date
// and the first line below the fold stay in place whatever the address, the fold has its mark and the return address
// its rule.
func TestLetterWindow(t *testing.T) {
	for _, tt := range []struct {
		name     string
		front    string
		lines    int
		size     float64 // the recipient's, in pt
		ret      bool    // with a return address
		centered bool    // in the window at rest; else as high as the recipient's lines may go
	}{
		{"1 line", testFrom, 1, 10, true, true},
		{"3 lines", testFrom, 3, 10, true, true},
		{"5 lines", testFrom, 5, 10, true, true},
		{"7 lines", testFrom, 7, 10, true, false},
		{"no return address", testFrom + "return-address: none\n", 5, 10, false, false},
		{"no sender", "", 3, 10, false, true},
		{"smaller", testFrom + "scale: 0.9\n", 5, 9, true, true},
		{"larger", testFrom + "scale: 1.4\n", 5, 14, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := convertPDF(t, letterMarkdown(tt.front+testDate, recipient(tt.lines)))
			var ret, date, first *textLine
			var rec []textLine
			lines := textLines(p.placed[0])
			for i, l := range lines {
				inWindow := l.y > restTop-2 && l.y < restBottom+2 && l.x < windowRight
				switch {
				case inWindow && strings.Contains(l.font, "Bold"):
					rec = append(rec, l)
				case inWindow:
					ret = &lines[i]
				case l.x > windowRight && l.y > restTop && l.y < foldAt:
					date = &lines[i]
				case l.y > foldAt && first == nil:
					first = &lines[i]
				}
			}
			var texts []string
			for _, l := range rec {
				texts = append(texts, l.text)
				if math.Abs(l.size-tt.size) > 0.01 {
					t.Errorf("%q at %.2fpt, want %.2fpt", l.text, l.size, tt.size)
				}
			}
			if !reflect.DeepEqual(texts, recipient(tt.lines)) {
				t.Fatalf("the window's bold lines are %q, want %q", texts, recipient(tt.lines))
			}
			if (ret != nil) != tt.ret {
				t.Fatalf("return address %v, want one: %v", ret, tt.ret)
			}
			top, bottom := rec[0].top(), rec[len(rec)-1].y
			if ret != nil {
				top = ret.top()
			}
			if rec[0].top() < alwaysTop-slack || bottom > restBottom+slack || top < restTop-slack {
				t.Errorf("the block takes %.2f to %.2f mm, the recipient from %.2f mm; want the block within %.0f to "+
					"%.0f mm and the recipient below %.0f mm", top, bottom, rec[0].top(), restTop, restBottom, alwaysTop)
			}
			if middle := (top + bottom) / 2; tt.centered && math.Abs(middle-windowMiddle) > slack {
				t.Errorf("the block's middle is at %.2f mm, want %.2f mm", middle, windowMiddle)
			}
			if !tt.centered && math.Abs(rec[0].top()-alwaysTop) > slack {
				t.Errorf("the recipient begins at %.2f mm, want %.2f mm", rec[0].top(), alwaysTop)
			}
			if date == nil || date.text != "9. Dezember 2026" || math.Abs(date.y-dateBaseline) > slack ||
				date.x < windowRight+10 {
				t.Errorf("date %+v, want its baseline at %.1f mm, at the right", date, dateBaseline)
			}
			if first == nil || first.text != "Sehr geehrte Damen und Herren," || math.Abs(first.top()-bodyTop) > slack {
				t.Errorf("first line below the fold %+v, want the salutation from %.1f mm", first, bodyTop)
			}
			var marks, rules []segment
			for _, s := range p.segments[0] {
				if ptToMM(s.x0) < 20 {
					marks = append(marks, s)
				} else if ptToMM(s.y0) < restBottom {
					rules = append(rules, s)
				}
			}
			if len(marks) != 1 || math.Abs(ptToMM(marks[0].y0)-foldAt) > slack ||
				math.Abs(ptToMM(marks[0].x1-marks[0].x0)-3) > slack {
				t.Errorf("fold marks %v, want one 3 mm long at %.0f mm", marks, foldAt)
			}
			if tt.ret {
				// 0.6em below the return address, from the margin to the window's right edge.
				if len(rules) != 1 || math.Abs(ptToMM(rules[0].y0)-ret.y-ptToMM(0.6*tt.size)) > slack ||
					math.Abs(ptToMM(rules[0].x0)-22) > slack || math.Abs(ptToMM(rules[0].x1)-windowRight) > slack {
					t.Errorf("rules %v, want one 0.6em below the return address, from 22 to %.0f mm", rules,
						windowRight)
				}
			} else if len(rules) != 0 {
				t.Errorf("rules %v without a return address", rules)
			}
		})
	}
}

// TestLetterSender checks the sender's lines at the top, the date line, the subject and the closing.
func TestLetterSender(t *testing.T) {
	const all = testFrom + "email: erika@example.org\nphone: 0221 4710 123\nplace: Köln\n" + testDate +
		"closing: Mit freundlichen Grüßen\n"
	from := []string{"Erika Mustermann", "Heidestraße 17", "51147 Köln"}
	body := []string{"Sehr geehrte Damen und Herren,", "anbei die Unterlagen."}
	for _, tt := range []struct {
		name, front  string
		left, right  []string // the lines at the top
		date         string   // the line at the right above the fold, "" for none
		end          []string // the lines below the fold
		subjectAbove float64  // the subject's baseline above the salutation's, in mm; 0 for no subject
	}{
		{"all", all, from, []string{"erika@example.org", "0221 4710 123"}, "Köln, 9. Dezember 2026",
			append(body, "Mit freundlichen Grüßen", "Erika Mustermann"), 0},
		{"phone only", testFrom + "phone: 0221 4710 123\n" + testDate, from, []string{"0221 4710 123"},
			"9. Dezember 2026", body, 0},
		{"place without date", testFrom + "place: Köln\n", from, nil, "", body, 0},
		{"no sender", "email: erika@example.org\nclosing: Viele Grüße\n", nil, []string{"erika@example.org"}, "",
			append(body, "Viele Grüße"), 0},
		{"subject", all + "title: Ihre Bestellung\n", from, []string{"erika@example.org", "0221 4710 123"},
			"Köln, 9. Dezember 2026", append([]string{"Ihre Bestellung"}, append(body, "Mit freundlichen Grüßen",
				"Erika Mustermann")...), 13.3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := convertPDF(t, letterMarkdown(tt.front, recipient(3)))
			var left, right, end []string
			var leftAt, rightAt, endAt []float64
			date := ""
			for _, l := range textLines(p.placed[0]) {
				switch {
				case l.y < restTop && l.x < windowRight:
					left, leftAt = append(left, l.text), append(leftAt, l.y)
				case l.y < restTop:
					right, rightAt = append(right, l.text), append(rightAt, l.y)
				case l.y < foldAt && l.x > windowRight:
					date = l.text
				case l.y > foldAt:
					end, endAt = append(end, l.text), append(endAt, l.y)
				}
			}
			if !reflect.DeepEqual(left, tt.left) || !reflect.DeepEqual(right, tt.right) {
				t.Errorf("at the top %q and %q, want %q and %q", left, right, tt.left, tt.right)
			}
			// A line every 1.35em of 10pt, the first at the same height on both sides.
			for _, at := range [][]float64{leftAt, rightAt} {
				for i, y := range at {
					if want := senderBaseline + float64(i)*ptToMM(13.5); math.Abs(y-want) > slack {
						t.Errorf("line %d at the top at %.2f mm, want %.2f mm", i+1, y, want)
					}
				}
			}
			if date != tt.date {
				t.Errorf("date line %q, want %q", date, tt.date)
			}
			if !reflect.DeepEqual(end, tt.end) {
				t.Fatalf("below the fold %q, want %q", end, tt.end)
			}
			if tt.subjectAbove > 0 && math.Abs(endAt[1]-endAt[0]-tt.subjectAbove) > slack {
				t.Errorf("the salutation is %.2f mm below the subject, want %.1f mm", endAt[1]-endAt[0], tt.subjectAbove)
			}
			// Room for the signature: the name's baseline 21.3 mm below the closing's.
			if n := len(end); n > 2 && end[n-1] == "Erika Mustermann" && math.Abs(endAt[n-1]-endAt[n-2]-21.3) > slack {
				t.Errorf("the name is %.2f mm below the closing, want 21.3 mm", endAt[n-1]-endAt[n-2])
			}
		})
	}
}

// TestLetterReturnAddress checks that a return address too long for the window at 8pt is set smaller to fit it.
func TestLetterReturnAddress(t *testing.T) {
	long := "Dr. Erika Mustermann • Heidestraße 17 a, Hinterhaus • 51147 Köln-Porz"
	for _, tt := range []struct {
		front    string
		text     string
		min, max float64 // its size, in pt
	}{
		{testFrom, "Erika Mustermann • Heidestraße 17 • 51147 Köln", 8, 8},
		{testFrom + "scale: 0.9\n", "Erika Mustermann • Heidestraße 17 • 51147 Köln", 7.2, 7.2},
		{"return-address: " + long + "\n", long, 6, 7.9},
	} {
		p := convertPDF(t, letterMarkdown(tt.front, recipient(3)))
		found := false
		for _, l := range textLines(p.placed[0]) {
			if l.y > restTop-2 && l.y < restBottom && !strings.Contains(l.font, "Bold") {
				found = true
				if l.text != tt.text || l.size < tt.min-0.01 || l.size > tt.max+0.01 {
					t.Errorf("return address %q at %.2fpt, want %q at %.1f to %.1fpt", l.text, l.size, tt.text, tt.min,
						tt.max)
				}
			}
		}
		if !found {
			t.Errorf("%q: no return address", tt.text)
		}
	}
}

// convertFailure converts Markdown that setdown should refuse and returns what it and Typst said.
func convertFailure(t *testing.T, markdown string, args ...string) string {
	t.Helper()
	work := sandbox(t)
	in := filepath.Join(work, "doc.md")
	if err := os.WriteFile(in, []byte(markdown), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code, _ := run(append(args, in), &stdout, &stderr); code == 0 {
		t.Fatalf("converted, want an error")
	}
	return stderr.String()
}

func TestLetterErrors(t *testing.T) {
	to := toYAMLFlow(recipient(3))
	for _, tt := range []struct {
		markdown string
		args     []string
		want     string
	}{
		{"---\nletter: din-a\n" + to + "---\n", nil, "letter must be din-lang, for a DIN lang window envelope"},
		{"---\nletter: true\n" + to + "---\n", nil, "letter must be din-lang"},
		{"---\nletter: din-lang\n---\n", nil, "letter: din-lang needs to, the recipient's address"},
		{"---\nletter: din-lang\nto: {name: Max}\n---\n", nil, "to must be text"},
		{letterMarkdown(testFrom, append(recipient(7), "Deutschland")), nil, "the recipient's address is 35.7mm tall, " +
			"but only 32mm of the envelope's window show wherever the letter slides"},
		{letterMarkdown(testFrom+"scale: 1.45\n", recipient(5)), nil, "the return address and the recipient's " +
			"address are"},
		{letterMarkdown(testFrom, []string{"Setzerei Beispiel GmbH, Abteilung Einkauf und Lager", "12345 Musterstadt"}),
			nil, "each line of to must fit the envelope's window, 78mm wide at this margin"},
		{letterMarkdown("return-address: Dr. Erika Mustermann, Praxis für Allgemeinmedizin • Heidestraße 17 a • "+
			"51147 Köln-Porz\n", recipient(3)), nil, "return-address must fit the envelope's window"},
		{letterMarkdown("from: [A, B, C, D, E]\n", recipient(3)), nil, "from has more lines than fit above the " +
			"envelope's window"},
		{letterMarkdown("", recipient(3)), []string{"--margin", "20mm 15mm"}, "letter: din-lang needs a left margin " +
			"of at least 20mm"},
		{letterMarkdown("", recipient(3)), []string{"--paper", "a5"}, "letter: din-lang is laid out for A4 paper"},
		{letterMarkdown("", recipient(3)), []string{"--landscape"}, "letter: din-lang is laid out for A4 paper"},
	} {
		if msg := convertFailure(t, tt.markdown, tt.args...); !strings.Contains(msg, tt.want) {
			t.Errorf("%q %q: stderr %q, want %q", tt.markdown, tt.args, msg, tt.want)
		}
	}
}

// TestLetterDefaults checks that the user's defaults for the pages of other documents leave a letter's form alone, and
// that first-margin-top, which is not for letters, does not stop one. Other defaults apply, here the font.
func TestLetterDefaults(t *testing.T) {
	doc := letterMarkdown(testFrom+testDate, recipient(3))
	want := convertPDF(t, doc, "--sans")
	writeConfig(t, "margin: 15mm\npaper: us-letter\nlandscape: true\nfirst-margin-top: 16mm\nfont: sans\n")
	for _, args := range [][]string{nil, {"--first-margin-top", "10mm"}} {
		if got := convertPDF(t, doc, args...); !reflect.DeepEqual(got.placed, want.placed) || got.width != want.width {
			t.Errorf("%q: with defaults for other documents, %v\n%v\nwant %v\n%v", args, got, got.placed, want, want.placed)
		}
	}
	// The letter's own settings and options still count.
	if msg := convertFailure(t, doc, "--margin", "15mm"); !strings.Contains(msg, "needs a left margin of at least 20mm") {
		t.Errorf("--margin 15mm: stderr %q", msg)
	}
}

// TestLetterPhone checks the link of a phone number, without the (0) of a number that has the country's code.
func TestLetterPhone(t *testing.T) {
	for phone, want := range map[string]string{"0221 4710-123": "tel:02214710123",
		"+49 (0)221 4710-123": "tel:+492214710123", "(0221) 4710 123": "tel:02214710123"} {
		work := sandbox(t)
		in := filepath.Join(work, "letter.md")
		if err := os.WriteFile(in, []byte(letterMarkdown("phone: "+phone+"\n", recipient(3))), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code, _ := run([]string{in}, &stdout, &stderr); code != 0 {
			t.Fatalf("%s: exit %d\n%s", phone, code, stderr.String())
		}
		if content := pdfContent(t, filepath.Join(work, "letter.pdf")); !bytes.Contains(content, []byte("("+want+")")) {
			t.Errorf("%s: no link to %s", phone, want)
		}
	}
}

// toYAMLFlow is to as a front matter line with a flow sequence.
func toYAMLFlow(lines []string) string { return "to: [" + strings.Join(lines, ", ") + "]\n" }

// TestLetterLevels converts a letter at the tagged PDF levels, where Typst checks the standards, among them that the
// subject is the level 1 heading PDF/UA wants first and that the decoration (rule and fold mark) is no content.
func TestLetterLevels(t *testing.T) {
	doc := letterMarkdown(testFrom+"email: erika@example.org\n"+testDate+"title: Ihre Bestellung\n"+
		"closing: Mit freundlichen Grüßen\n", recipient(5))
	for _, level := range []string{"a3b", "ua1"} {
		t.Run(level, func(t *testing.T) {
			convertPDF(t, doc, "--pdf-level", level)
		})
	}
}

// TestNotALetter checks that without letter, the letter's keys mean nothing, whatever they hold, so that a style
// can use them for itself.
func TestNotALetter(t *testing.T) {
	p := convertPDF(t, "---\ntitle: Kein Brief\nto: {name: Max}\nfrom: 3\nclosing: Tschüss\n---\n\nText.\n")
	var texts []string
	for _, l := range textLines(p.placed[0]) {
		texts = append(texts, l.text)
	}
	if !reflect.DeepEqual(texts, []string{"Kein Brief", "Text."}) || p.placed[0][0].size < 19 {
		t.Errorf("text %q, the first line at %.1fpt; want the title as a title and the body", texts,
			p.placed[0][0].size)
	}
}
