// Package paper turns plain text into a PDF, the file that looks the same on every
// computer and on paper. It can do one font and one size, and that's all a statement needs.
package paper

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// ErrLetter means that our font has no such letter. A name on a document has to be right,
// so we don't print a question mark in its place.
var ErrLetter = errors.New("our font doesn't have this letter")

const linesPerPage = 60

// PDF returns a file with this text. The same text gives the same bytes.
func PDF(text string) ([]byte, error) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	var pages []string
	for len(lines) > 0 {
		n := min(len(lines), linesPerPage)
		page, err := draw(lines[:n])
		if err != nil {
			return nil, err
		}
		pages, lines = append(pages, page), lines[n:]
	}
	// A PDF is a list of numbered objects. 1 is the root, 2 the list of pages and 3 the
	// font. After that, each page has two: its size, and what is drawn on it.
	var kids strings.Builder
	for i := range pages {
		fmt.Fprintf(&kids, "%d 0 R ", 4+2*i)
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [ %s] /Count %d >>", kids.String(), len(pages)),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding >>",
	}
	for i, page := range pages {
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+2*i),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(page), page))
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	starts := make([]int, len(objects))
	for i, o := range objects {
		starts[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	// At the end stands where each object begins, so that a reader can jump to it.
	table := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, s := range starts {
		fmt.Fprintf(&b, "%010d 00000 n \n", s)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, table)
	return b.Bytes(), nil
}

// draw writes the commands for one page: a font, a place to begin, and line after line.
func draw(lines []string) (string, error) {
	var b strings.Builder
	b.WriteString("BT /F1 10 Tf 12 TL 72 736 Td\n")
	for _, line := range lines {
		b.WriteByte('(')
		for _, letter := range line {
			switch {
			case letter == '(' || letter == ')' || letter == '\\':
				b.WriteByte('\\') // these three mean something in a PDF
				b.WriteByte(byte(letter))
			case letter >= ' ' && letter <= '~', letter >= 0xA0 && letter <= 0xFF:
				b.WriteByte(byte(letter))
			default:
				return "", fmt.Errorf("%q in %q: %w", letter, line, ErrLetter)
			}
		}
		b.WriteString(") Tj T*\n")
	}
	b.WriteString("ET")
	return b.String(), nil
}
