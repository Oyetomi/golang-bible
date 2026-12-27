package main

import (
	"embed"
	"path"
)

//go:embed solutions
var embeddedLabSolutions embed.FS

// lookupLabSolution returns the verified reference solution for a chapter lab
// identified by its content-relative key (e.g. "part-1/01-go-fundamentals").
func lookupLabSolution(rel string) string {
	data, err := embeddedLabSolutions.ReadFile(path.Join("solutions", rel+".go.txt"))
	if err != nil {
		return ""
	}
	return string(data)
}

// appendix46Starter provides a genuine broken starter for appendix/46
// (whose MDX carries verify="reference" only because browsers cannot spawn OS
// subprocesses). Running locally with dojo lets the reader actually fix all
// three chapter defects and watch the concurrent pipe check pass.
const appendix46Starter = `package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// EncodePktLine encodes payload into Git pkt-line framing.
// A 0-length payload must produce the flush packet "0000".
// For non-empty payloads, total length = len(data) + 4.
func EncodePktLine(data []byte) []byte {
	// BUG 1: does not emit the "0000" flush packet for empty data,
	// and forgets to include the 4-byte hex prefix in the length!
	hexPrefix := fmt.Sprintf("%04x", len(data))
	res := make([]byte, len(data)+4)
	copy(res[:4], hexPrefix)
	copy(res[4:], data)
	return res
}

// DecodePktLine reads exactly one pkt-line from r.
// Returns (payload, isFlush, error).
func DecodePktLine(r io.Reader) ([]byte, bool, error) {
	prefix := make([]byte, 4)
	if _, err := io.ReadFull(r, prefix); err != nil {
		return nil, false, err
	}
	prefixStr := string(prefix)
	// BUG 2: does not recognize the "0000" flush sentinel before parsing length,
	// and allocates length bytes instead of length-4 bytes for the payload!
	var length int
	if _, err := fmt.Sscanf(prefixStr, "%04x", &length); err != nil {
		return nil, false, fmt.Errorf("invalid hex prefix: %w", err)
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, false, err
	}
	return payload, false, nil
}

// StreamSubprocessSafe executes a command and concurrently streams stdout and stderr
// into the provided buffers without deadlocking on OS kernel pipe buffers.
func StreamSubprocessSafe(ctx context.Context, name string, args []string, stdoutDst, stderrDst io.Writer) (int, error) {
	cmd := exec.CommandContext(ctx, name, args...)

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return -1, err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return -1, err
	}

	if err := cmd.Start(); err != nil {
		return -1, err
	}

	// BUG 3: reads stdout sequentially while ignoring stderr until after stdout closes.
	// If the child fills the OS stderr pipe buffer (~64KB) before exiting, both processes deadlock!
	// Drain stdoutPipe and stderrPipe concurrently with a sync.WaitGroup BEFORE calling cmd.Wait().
	_, _ = io.Copy(stdoutDst, stdoutPipe)
	waitErr := cmd.Wait()
	_, _ = io.Copy(stderrDst, stderrPipe)

	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	return exitCode, waitErr
}

// ── checks: do not edit. Run to verify your fix. ──
func main() {
	allOK := true

	// Check 1: Pkt-line encoding
	enc := EncodePktLine([]byte("want a1b2c3d4e5f6\n"))
	if string(enc) != "0016want a1b2c3d4e5f6\n" {
		fmt.Printf("FAIL Check 1: Expected '0016want a1b2c3d4e5f6\\n', got %q\n", string(enc))
		allOK = false
	} else {
		fmt.Println("PASS Check 1: Pkt-line encoding verified")
	}

	// Check 2: Flush packet encoding
	flushEnc := EncodePktLine(nil)
	if string(flushEnc) != "0000" {
		fmt.Printf("FAIL Check 2: Expected '0000', got %q\n", string(flushEnc))
		allOK = false
	} else {
		fmt.Println("PASS Check 2: Flush encoding verified")
	}

	// Check 3: Pkt-line decoding
	stream := bytes.NewReader([]byte("000ahello\n0000"))
	p1, isFlush1, err1 := DecodePktLine(stream)
	if err1 != nil || isFlush1 || string(p1) != "hello\n" {
		fmt.Printf("FAIL Check 3: Packet 1 decode failed: p=%q, flush=%v, err=%v\n", p1, isFlush1, err1)
		allOK = false
	} else {
		fmt.Println("PASS Check 3: Packet 1 decode verified")
	}

	p2, isFlush2, err2 := DecodePktLine(stream)
	if err2 != nil || !isFlush2 || p2 != nil {
		fmt.Printf("FAIL Check 3b: Flush decode failed: p=%q, flush=%v, err=%v\n", p2, isFlush2, err2)
		allOK = false
	} else {
		fmt.Println("PASS Check 3b: Flush decode verified")
	}

	// Check 4: Subprocess streaming execution
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var stdoutBuf, stderrBuf bytes.Buffer
	code, err := StreamSubprocessSafe(ctx, "echo", []string{"Meridian Bastion OK"}, &stdoutBuf, &stderrBuf)
	if err != nil || code != 0 || stdoutBuf.String() != "Meridian Bastion OK\n" {
		fmt.Printf("FAIL Check 4: Subprocess failed: code=%d, out=%q, err=%v\n", code, stdoutBuf.String(), err)
		allOK = false
	} else {
		fmt.Println("PASS Check 4: Subprocess pipe streaming verified")
	}

	// Check 5: Concurrent stdout+stderr draining (>128KB stderr must not deadlock the kernel pipe)
	ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()

	var bigOut, bigErr bytes.Buffer
	script := "yes stderr-progress-line | head -n 8000 >&2; echo done-stdout"
	code2, err2 := StreamSubprocessSafe(ctx2, "/bin/sh", []string{"-c", script}, &bigOut, &bigErr)
	if err2 != nil || code2 != 0 || strings.TrimSpace(bigOut.String()) != "done-stdout" || bigErr.Len() < 100000 {
		fmt.Printf("FAIL Check 5: Concurrent pipe drain failed (deadlock or truncated stderr): code=%d, out=%q, stderrBytes=%d, err=%v\n",
			code2, strings.TrimSpace(bigOut.String()), bigErr.Len(), err2)
		allOK = false
	} else {
		fmt.Println("PASS Check 5: Concurrent stdout+stderr draining verified without deadlock")
	}

	if allOK {
		fmt.Println("ALL CHECKS PASS")
	}
}
`
