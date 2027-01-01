package paper_test

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"meridian/internal/paper"
)

func TestPDF(t *testing.T) {
	text := "Statement (one) for Café Noël\n" + strings.Repeat("line\n", 130)
	first, err := paper.PDF(text)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := paper.PDF(text); err != nil || !bytes.Equal(first, again) {
		t.Errorf("the same text gives another file, %v", err)
	}
	if !bytes.HasPrefix(first, []byte("%PDF-1.4\n")) || !bytes.Contains(first, []byte("/Count 3 ")) || !bytes.Contains(first, []byte(`Statement \(one\) for Caf`+"\xe9 No\xebl")) {
		t.Errorf("131 lines should be a PDF of 3 pages with the first line on it")
	}
	// The table at the end has to say where the objects really are.
	var at, size int
	tail := first[bytes.LastIndex(first, []byte("startxref")):]
	if _, err := fmt.Sscanf(string(tail), "startxref\n%d", &at); err != nil || !bytes.HasPrefix(first[at:], []byte("xref\n")) {
		t.Fatalf("the file says that its table is at %d, %v", at, err)
	}
	rows := strings.Split(string(first[at:]), "\n")
	fmt.Sscanf(rows[1], "0 %d", &size)
	for i := 1; i < size; i++ {
		var start int
		fmt.Sscanf(rows[2+i], "%d", &start)
		if !bytes.HasPrefix(first[start:], fmt.Appendf(nil, "%d 0 obj\n", i)) {
			t.Errorf("object %d isn't at %d", i, start)
		}
	}
	if _, err := paper.PDF("Łódź Café"); !errors.Is(err, paper.ErrLetter) {
		t.Errorf("a letter that the font doesn't have: %v, want ErrLetter. A name mustn't be printed wrong", err)
	}
}
