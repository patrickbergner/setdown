setdown for macOS

Converts Markdown to a typographically high-quality PDF. Advanced use cases
like letterheads, e-invoices, archival PDF/A and accessible PDF/UA are just
one option away.

INSTALL
  sudo mkdir -p /usr/local/bin
  sudo install setdown /usr/local/bin/

  setdown is not notarized. If macOS refuses to start it (after a download
  with a browser), run
    xattr -d com.apple.quarantine /usr/local/bin/setdown
  or allow it under System Settings > Privacy & Security > Open Anyway.

USE
  setdown report.md                     writes report.pdf next to it
  setdown report.md out/report.pdf
  setdown --sans --lang de report.md
  setdown --help                        all options
  setdown --version                     the bundled Typst, fonts and cmarker

SETTINGS
  option                   front matter               default
  -s, --sans / --serif     font: sans                 serif
  --font Inter             font: Inter                serif
  --mono-font Iosevka      mono-font: Iosevka         JetBrains Mono
  --scale 90%              scale: 0.9                 1 (11 pt)
  -l, --lang de            lang: de-CH                en
  -p, --paper a5           paper: us-letter           a4
  --landscape              landscape: true            portrait
  -m, --margin 15mm        margin: 1in                20mm
  --first-margin-top 55mm  first-margin-top: 55mm     as the others
  --highlight              highlight: true            off
  --bullet •               bullet: [•, ◦]             –
  --numbering "a)"         numbering: "1."            1.
  --heading-numbering 1.1  heading-numbering: 1.1     none
  --toc, --toc=2           toc: true, toc: 2          none
  --page-numbers none      page-numbers: Page 1 of 5  1 / 5
                           title, author, date        none

  Front matter goes at the top of the Markdown file, between two --- lines.
  Options on the command line win over it. Two to four margins set the
  sides as in CSS: "30mm 20mm" is top and bottom, then left and right;
  "30mm 20mm 25mm 15mm" is top, right, bottom and left. first-margin-top
  is the first page's, e.g. to clear a letterhead. --toc lists the
  heading levels 1 to 3, --toc=2 two. --portrait, --no-toc and
  --no-highlight turn off what front matter or a default turned on.

  --font-path fonts        also take fonts from this directory, for --font
                           and --mono-font; can be given more than once
  --style corp.typ         Typst set and show rules applied after the
                           template's; its paths are relative to the
                           Markdown file
  --background page.svg    a PDF, SVG, PNG, JPEG, GIF or WebP file drawn
                           behind every page, at the page's width from its
                           top; none for none
  --first-background letterhead.pdf
                           the same for the first page, instead of
                           --background
  --pdf-level a3b          PDF/A-3b, for archiving and e-invoices; ua1:
                           PDF/UA-1, accessible; default: the smallest
                           file, without tags for screen readers
  --invoice factur-x.xml   a Factur-X/ZUGFeRD e-invoice: PDF/A-3b with
                           this XML attached (BASIC, EN 16931, EXTENDED
                           or XRECHNUNG)
  -q, --quiet              no "wrote report.pdf" line when all goes well;
                           errors still show

LETTERS
  letter: din-lang in the front matter makes a letter for a DIN lang window
  envelope, on A4 paper folded into thirds. Front matter config:
    to: [Max Mustermann, Am Bleisatz 3, 12345 Musterstadt]   (required)
    from: [Erika Mustermann, Heidestraße 17, 51147 Köln]
    email, phone, place, date, title (the subject), closing (formula), and
    return-address (from's lines by default; none for none)
  The recipient's address shows through the window however the letter
  slides in the envelope; at most the return address can slip out of sight.

DEFAULTS
  Your own defaults go into a config file (see FILES) with the front
  matter's keys and font-path, style, background, first-background,
  pdf-level and quiet, such as
    lang: de
    font: sans
  or into the environment variable SETDOWN_OPTIONS as options, such as
  --sans --lang de. The front matter wins over both, the command line over
  everything. SETDOWN_CONFIG names another config file, empty none.

FILES
  The first run unpacks Typst and the fonts (about 60 MB) into
  ~/Library/Caches/setdown; SETDOWN_CACHE=<dir> puts them elsewhere.
  Your defaults, if you make the file:
  ~/Library/Application Support/setdown/config.yaml

UNINSTALL
  setdown --clean-cache
  sudo rm /usr/local/bin/setdown

LICENSES
  setdown: MIT, see LICENSE. Bundled: Typst (Apache-2.0), Source Serif,
  Source Sans, JetBrains Mono and Noto Emoji (OFL-1.1), cmarker (MIT);
  built with Go and Go modules (BSD-3-Clause, Apache-2.0, MIT). Their
  texts: setdown --licenses

https://github.com/patrickbergner/setdown
