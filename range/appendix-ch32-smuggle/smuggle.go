package smugglerange

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// This file implements the range's honest CL.TE desync model. Two parsers see
// the same bytes and disagree about where request #1 ends:
//
//   - the SIMULATED FRONT-END is deliberately naive: it trusts Content-Length
//     when present (even alongside Transfer-Encoding) and forwards both framing
//     headers unchanged to the origin;
//   - the BACKEND is Go's real net/http request parser (http.ReadRequest, the
//     same routine the server uses): Transfer-Encoding: chunked wins and the
//     Content-Length header is dropped (RFC 9112 §6.3). It does NOT reject the
//     ambiguous request — it parses it deterministically, which is exactly the
//     measured behavior the chapter describes.
//
// The desync is not a magic header: it is the difference between what the
// front-end intended and what the backend actually parsed.

// Header is one header field in wire order.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// FrontEndRequest is one request as the naive front-end understood it.
type FrontEndRequest struct {
	Method  string   `json:"method"`
	Target  string   `json:"target"`
	Headers []Header `json:"headers"`
	// Body is the bytes the front-end treated as the request body and forwarded.
	Body []byte `json:"-"`
	// Framing records which rule decided the body boundary, e.g.
	// "content-length (Transfer-Encoding ignored)".
	Framing string `json:"framing"`
	// Wire is exactly what the front-end forwards: the original header block
	// (both framing headers included) followed by Body.
	Wire []byte `json:"-"`
}

// FrontEndView is the JSON-friendly summary of one front-end request.
type FrontEndView struct {
	Method    string `json:"method"`
	Target    string `json:"target"`
	BodyBytes int    `json:"body_bytes"`
	Framing   string `json:"framing"`
}

// BackendRequest is one request as Go's net/http parser saw it.
type BackendRequest struct {
	Method           string   `json:"method"`
	Target           string   `json:"target"`
	ContentLength    int64    `json:"content_length"`
	TransferEncoding []string `json:"transfer_encoding,omitempty"`
	ContentLengthHdr string   `json:"content_length_header,omitempty"`
}

// DesyncReport is the outcome of running one attack stream through the model.
type DesyncReport struct {
	FrontEnd []FrontEndView   `json:"front_end_saw"`
	Backend  []BackendRequest `json:"backend_saw"`
	Smuggled []BackendRequest `json:"smuggled_requests,omitempty"`
	// BackendParseNote records a backend parser error on bytes the front-end
	// forwarded (e.g. duplicated Content-Length, which Go rejects with 400).
	BackendParseNote string `json:"backend_parse_note,omitempty"`
	Desynced         bool   `json:"desynced"`
	Explanation      string `json:"explanation"`
}

// ParseNaiveFrontEnd parses one HTTP/1.1 request the way the deliberately
// lenient front-end does:
//   - conflicting framing headers are never rejected;
//   - when Content-Length is present it trusts it and ignores Transfer-Encoding;
//   - otherwise a Transfer-Encoding: chunked header is honored;
//   - both headers are forwarded to the backend untouched.
//
// It returns the parsed request and the unread remainder of the stream.
func ParseNaiveFrontEnd(raw []byte) (FrontEndRequest, []byte, error) {
	headEnd := bytes.Index(raw, []byte("\r\n\r\n"))
	if headEnd < 0 {
		return FrontEndRequest{}, nil, errors.New("naive front-end: incomplete header block")
	}
	head := string(raw[:headEnd])
	rest := raw[headEnd+4:]

	lines := strings.Split(head, "\r\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) == "" {
		return FrontEndRequest{}, nil, errors.New("naive front-end: empty request")
	}
	parts := strings.SplitN(lines[0], " ", 3)
	if len(parts) < 2 {
		return FrontEndRequest{}, nil, fmt.Errorf("naive front-end: malformed request line %q", lines[0])
	}
	req := FrontEndRequest{Method: parts[0], Target: parts[1]}

	var contentLength int64 = -1
	hasCL, hasTE := false, false
	for _, line := range lines[1:] {
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		req.Headers = append(req.Headers, Header{Name: name, Value: value})
		switch http.CanonicalHeaderKey(name) {
		case "Content-Length":
			hasCL = true
			if n, err := strconv.ParseInt(value, 10, 64); err == nil {
				contentLength = n
			}
		case "Transfer-Encoding":
			if strings.Contains(strings.ToLower(value), "chunked") {
				hasTE = true
			}
		}
	}

	var bodyLen int
	switch {
	case hasCL && contentLength >= 0:
		bodyLen = int(contentLength)
		if hasTE {
			req.Framing = "content-length (Transfer-Encoding present but ignored by the front-end)"
		} else {
			req.Framing = "content-length"
		}
	case hasTE:
		n, err := chunkedBodyLen(rest)
		if err != nil {
			return FrontEndRequest{}, nil, err
		}
		bodyLen = n
		req.Framing = "chunked"
	default:
		bodyLen = 0
		req.Framing = "no body framing"
	}
	if len(rest) < bodyLen {
		return FrontEndRequest{}, nil, fmt.Errorf("naive front-end: body truncated (content-length says %d, %d bytes present)", bodyLen, len(rest))
	}

	req.Body = rest[:bodyLen]
	req.Wire = append(append([]byte{}, raw[:headEnd+4]...), req.Body...)
	return req, rest[bodyLen:], nil
}

// chunkedBodyLen returns the on-wire length of a chunked body at the start of b.
func chunkedBodyLen(b []byte) (int, error) {
	pos := 0
	for {
		i := bytes.Index(b[pos:], []byte("\r\n"))
		if i < 0 {
			return 0, errors.New("chunked: missing chunk-size line")
		}
		line := strings.TrimSpace(string(b[pos : pos+i]))
		if semi := strings.IndexByte(line, ';'); semi >= 0 {
			line = line[:semi] // chunk extensions
		}
		size, err := strconv.ParseInt(line, 16, 64)
		if err != nil {
			return 0, fmt.Errorf("chunked: bad chunk size %q", line)
		}
		pos += i + 2
		if size == 0 {
			if bytes.HasPrefix(b[pos:], []byte("\r\n")) {
				return pos + 2, nil
			}
			j := bytes.Index(b[pos:], []byte("\r\n\r\n"))
			if j < 0 {
				return 0, errors.New("chunked: missing trailer terminator")
			}
			return pos + j + 4, nil
		}
		if int64(len(b)-pos) < size+2 {
			return 0, errors.New("chunked: truncated chunk data")
		}
		pos += int(size) + 2
	}
}

// ParseBackend reproduces the origin's view of bytes that arrive over one
// reused keep-alive connection, using net/http's own request parser.
func ParseBackend(forwarded []byte) ([]BackendRequest, error) {
	br := bufio.NewReader(bytes.NewReader(forwarded))
	var out []BackendRequest
	for {
		req, err := http.ReadRequest(br)
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			if len(out) == 0 {
				return out, err
			}
			return out, fmt.Errorf("net/http parser stopped after %d request(s): %w", len(out), err)
		}
		out = append(out, BackendRequest{
			Method:           req.Method,
			Target:           req.URL.RequestURI(),
			ContentLength:    req.ContentLength,
			TransferEncoding: req.TransferEncoding,
			ContentLengthHdr: req.Header.Get("Content-Length"),
		})
		// A Go server consumes each request body before reading the next; do the
		// same so the shared connection buffer advances correctly.
		io.Copy(io.Discard, req.Body)
		req.Body.Close()
	}
}

// parseFrontEndStream runs the naive front-end over the whole stream, returning
// the requests it saw and the concatenated bytes it would forward to the origin
// over one reused connection.
func parseFrontEndStream(stream string) ([]FrontEndRequest, []byte, error) {
	rest := []byte(stream)
	var reqs []FrontEndRequest
	var forwarded []byte
	for len(bytes.TrimSpace(rest)) > 0 {
		req, next, err := ParseNaiveFrontEnd(rest)
		if err != nil {
			return nil, nil, err
		}
		reqs = append(reqs, req)
		forwarded = append(forwarded, req.Wire...)
		rest = next
	}
	if len(reqs) == 0 {
		return nil, nil, errors.New("no HTTP request found in the stream")
	}
	return reqs, forwarded, nil
}

// SimulateCLTE runs the two-parser model over a raw client stream:
// the front-end's view, the bytes it forwards, and what Go's parser then sees.
func SimulateCLTE(stream string) (*DesyncReport, error) {
	feReqs, forwarded, err := parseFrontEndStream(stream)
	if err != nil {
		return nil, err
	}

	report := &DesyncReport{}
	for _, req := range feReqs {
		report.FrontEnd = append(report.FrontEnd, FrontEndView{
			Method:    req.Method,
			Target:    req.Target,
			BodyBytes: len(req.Body),
			Framing:   req.Framing,
		})
	}

	backend, beErr := ParseBackend(forwarded)
	report.Backend = backend
	if beErr != nil {
		report.BackendParseNote = beErr.Error()
	}

	// A smuggled request is any request the backend parsed that was never a
	// front-end request: it existed only as bytes inside another request's
	// "body" according to the front-end.
	i := 0
	for _, be := range backend {
		if i < len(feReqs) && be.Method == feReqs[i].Method && be.Target == feReqs[i].Target {
			i++
			continue
		}
		report.Smuggled = append(report.Smuggled, be)
	}
	report.Desynced = len(report.Smuggled) > 0

	if report.Desynced {
		report.Explanation = fmt.Sprintf(
			"the front-end framed %d request(s); the Go backend (http.ReadRequest) parsed %d. %d request(s) existed only inside a front-end body: the front-end trusted Content-Length, forwarded it together with Transfer-Encoding, and net/http honored Transfer-Encoding — dropping Content-Length and ending the body at the zero chunk (RFC 9112 §6.3). The leftover bytes became the start of the next request on the reused connection.",
			len(feReqs), len(backend), len(report.Smuggled))
	} else {
		report.Explanation = "the front-end and the Go backend agreed on every request boundary; no bytes crossed from one request into another."
	}
	return report, nil
}

// StrictFrontEndCheck implements the hardened edge: it refuses to forward any
// request whose framing is ambiguous, so the two parsers can never disagree.
// It returns the requests that would be forwarded, or the reason for refusal.
func StrictFrontEndCheck(stream string) ([]FrontEndRequest, error) {
	rest := []byte(stream)
	var reqs []FrontEndRequest
	for len(bytes.TrimSpace(rest)) > 0 {
		req, next, err := ParseNaiveFrontEnd(rest)
		if err != nil {
			return nil, err
		}

		clCount, teCount := 0, 0
		var clValues []string
		for _, h := range req.Headers {
			switch http.CanonicalHeaderKey(h.Name) {
			case "Content-Length":
				clCount++
				clValues = append(clValues, h.Value)
			case "Transfer-Encoding":
				teCount++
			}
		}
		if clCount > 0 && teCount > 0 {
			return nil, fmt.Errorf("request #%d %s %s carries both Content-Length and Transfer-Encoding: refused before forwarding", len(reqs)+1, req.Method, req.Target)
		}
		if len(clValues) > 1 && clValues[0] != clValues[1] {
			return nil, fmt.Errorf("request #%d %s %s carries conflicting Content-Length values %v: refused before forwarding", len(reqs)+1, req.Method, req.Target, clValues)
		}
		reqs = append(reqs, req)
		rest = next
	}
	if len(reqs) == 0 {
		return nil, errors.New("no HTTP request found in the stream")
	}
	return reqs, nil
}
