package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// palette renders crisp dark/light-safe ANSI styling matching a clean terminal trainer.
type palette struct {
	color bool
}

func (p palette) paint(code, s string) string {
	if !p.color || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (p palette) bold(s string) string        { return p.paint("1", s) }
func (p palette) dim(s string) string         { return p.paint("2", s) }
func (p palette) red(s string) string         { return p.paint("31", s) }
func (p palette) green(s string) string       { return p.paint("32", s) }
func (p palette) brightGreen(s string) string { return p.paint("1;92", s) }
func (p palette) yellow(s string) string      { return p.paint("33", s) }
func (p palette) cyan(s string) string        { return p.paint("36", s) }
func (p palette) brightCyan(s string) string  { return p.paint("1;96", s) }
func (p palette) rule() string                { return p.dim("─────────") }
func (p palette) longRule() string {
	return p.dim("────────────────────────────────────────────────────────────")
}

func isTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// keyEvent represents one single-key press in interactive mode.
type keyEvent int

const (
	keyUnknown keyEvent = iota
	keyEnter
	keyQuit
	keyHint
	keyDiff
	keySync
	keyReset
	keyBrief
	keyOpen
	keyNext
	keyRerun
	keyTracks
	keyPath
	keyHelp
	keyPair
	keyVerbose
	keyWatch
	keyLesson
)

// readKey reads a single keypress without requiring ENTER on a real TTY.
// When stdin is redirected (tests or pipes), it falls back to reading one line.
func readKey(in *os.File, reader *bufio.Reader, raw bool) (keyEvent, string, error) {
	if !raw {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF && strings.TrimSpace(line) == "" {
				return keyQuit, "", io.EOF
			}
			if err != io.EOF {
				return keyQuit, "", err
			}
		}
		tok := strings.ToLower(strings.TrimSpace(line))
		return mapTokenToKey(tok), tok, nil
	}

	restore, err := enableRawMode(in)
	if err != nil {
		// Graceful fallback to line mode if stty is unavailable.
		line, rerr := reader.ReadString('\n')
		if rerr != nil {
			return keyQuit, "", rerr
		}
		tok := strings.ToLower(strings.TrimSpace(line))
		return mapTokenToKey(tok), tok, nil
	}
	defer restore()

	return readRawKey(in)
}

// readRawKey waits for one key on a terminal that is already in raw mode.
func readRawKey(in *os.File) (keyEvent, string, error) {
	var buf [1]byte
	n, err := in.Read(buf[:])
	if err != nil || n == 0 {
		return keyQuit, "", io.EOF
	}
	b := buf[0]
	switch b {
	case '\r', '\n':
		return keyEnter, "", nil
	case 3, 4: // Ctrl-C, Ctrl-D
		return keyQuit, "q", nil
	case 27: // Escape sequence — drain remaining arrow bytes if present
		return keyQuit, "esc", nil
	}
	tok := strings.ToLower(string([]byte{b}))
	return mapTokenToKey(tok), tok, nil
}

func mapTokenToKey(tok string) keyEvent {
	switch tok {
	case "":
		return keyEnter
	case "q", "quit", "exit":
		return keyQuit
	case "h", "hint":
		return keyHint
	case "d", "diff":
		return keyDiff
	case "s", "sync", "solution":
		return keySync
	case "r", "rerun", "re-run":
		return keyRerun
	case "x", "reset":
		return keyReset
	case "b", "brief":
		return keyBrief
	case "o", "open":
		return keyOpen
	case "a", "ai", "pair":
		return keyPair
	case "v", "verbose":
		return keyVerbose
	case "w", "watch":
		return keyWatch
	case "l", "lesson", "book":
		return keyLesson
	case "n", "next":
		return keyNext
	case "t", "tracks":
		return keyTracks
	case "p", "path":
		return keyPath
	case "?", "help":
		return keyHelp
	default:
		return keyUnknown
	}
}

// enableRawMode puts the controlling terminal into non-canonical, no-echo mode
// using POSIX stty and returns a restore function guaranteed to revert it.
func enableRawMode(in *os.File) (func(), error) {
	saveCmd := exec.Command("stty", "-g")
	saveCmd.Stdin = in
	savedBytes, err := saveCmd.Output()
	if err != nil {
		return nil, err
	}
	saved := strings.TrimSpace(string(savedBytes))

	setCmd := exec.Command("stty", "-icanon", "-echo", "min", "1", "time", "0")
	setCmd.Stdin = in
	if err := setCmd.Run(); err != nil {
		return nil, err
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			r := exec.Command("stty", saved)
			r.Stdin = in
			_ = r.Run()
		})
	}, nil
}

// spinner shows a subtle Braille animation on TTY while tests compile and run.
// Calling Clear/Stop erases the spinner line cleanly so streaming results never tear.
type spinner struct {
	out    io.Writer
	active bool
	label  string
	mu     sync.Mutex
	stopCh chan struct{}
	doneCh chan struct{}
	shown  bool
	p      palette
}

var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func startSpinner(ctx context.Context, out io.Writer, enabled bool, p palette, label string) *spinner {
	s := &spinner{out: out, active: enabled, label: label, p: p}
	if !enabled {
		return s
	}
	s.stopCh = make(chan struct{})
	s.doneCh = make(chan struct{})
	go func() {
		defer close(s.doneCh)
		tick := time.NewTicker(80 * time.Millisecond)
		defer tick.Stop()
		i := 0
		for {
			select {
			case <-s.stopCh:
				s.clearLocked()
				return
			case <-ctx.Done():
				s.clearLocked()
				return
			case <-tick.C:
				s.mu.Lock()
				fmt.Fprintf(s.out, "\r\x1b[2K%s %s", s.p.cyan(spinFrames[i%len(spinFrames)]), s.p.dim(s.label))
				s.shown = true
				s.mu.Unlock()
				i++
			}
		}
	}()
	return s
}

func (s *spinner) clearLocked() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.shown {
		fmt.Fprint(s.out, "\r\x1b[2K")
		s.shown = false
	}
}

func (s *spinner) Printf(format string, args ...any) {
	if !s.active {
		fmt.Fprintf(s.out, format, args...)
		return
	}
	s.mu.Lock()
	if s.shown {
		fmt.Fprint(s.out, "\r\x1b[2K")
		s.shown = false
	}
	fmt.Fprintf(s.out, format, args...)
	s.mu.Unlock()
}

func (s *spinner) Stop() {
	if !s.active || s.stopCh == nil {
		return
	}
	select {
	case <-s.stopCh:
	default:
		close(s.stopCh)
	}
	<-s.doneCh
}

// wrapText breaks prose at spaces while keeping intentional line breaks intact.
func wrapText(text string, width int) string {
	var out strings.Builder
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			out.WriteByte('\n')
		}
		col := 0
		for _, word := range strings.Fields(line) {
			n := len([]rune(word))
			switch {
			case col == 0:
			case col+1+n > width:
				out.WriteByte('\n')
				col = 0
			default:
				out.WriteByte(' ')
				col++
			}
			out.WriteString(word)
			col += n
		}
	}
	return out.String()
}

func progressBar(done, total, width int, p palette) string {
	if total <= 0 {
		return strings.Repeat("░", width)
	}
	filled := done * width / total
	if filled > width {
		filled = width
	}
	return p.green(strings.Repeat("█", filled)) + p.dim(strings.Repeat("░", width-filled))
}
