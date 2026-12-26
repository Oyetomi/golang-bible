package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

// This file is the stand-in for the provider. It is not a model. It reads
// requests in the Messages API format, asks a script what to say, and
// answers in the Messages API format. Every good and bad answer in this
// program is fixed in advance.

// Call is what the script is told about one request.
type Call struct {
	Model     string
	MaxTokens int
	Subject   string // the dispute id, or the pair id for the grader
	Repair    bool   // this request follows a failed answer
	Raw       string // the whole request body
}

// Reply is one scripted answer.
type Reply struct {
	Text       string
	Stop       string        // default end_turn
	Status     int           // default 200; anything else is an error answer
	ErrType    string        // error type for a bad status
	RetryAfter string        // retry-after header, in seconds
	Category   string        // refusal category
	Delay      time.Duration // wait before answering
	Break      bool          // on a stream: stop halfway with an overloaded error
}

// StandIn is the local server.
type StandIn struct {
	URL    string
	Script func(Call) Reply
	Now    func() time.Time // clock for the prompt cache

	mu    sync.Mutex
	calls map[string]int          // requests per model
	cache map[[32]byte]cacheEntry // prompt cache
	seq   int
	srv   *httptest.Server
}

type cacheEntry struct {
	expires time.Time
	ttl     time.Duration
}

func NewStandIn(script func(Call) Reply) *StandIn {
	s := &StandIn{
		Script: script, Now: time.Now,
		calls: map[string]int{}, cache: map[[32]byte]cacheEntry{},
	}
	s.srv = httptest.NewServer(s)
	s.URL = s.srv.URL
	return s
}

func (s *StandIn) Close() { s.srv.Close() }

// Calls returns how many requests reached the server for a model.
func (s *StandIn) Calls(model string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[model]
}

// minCacheable is the shortest prefix that is cached, in tokens. The
// provider documents 512 for the models used here (23 December 2026).
const minCacheable = 512

// tokens is a made-up tokenizer: one token for every 4 bytes. Real
// tokenizers count differently, so real bills differ too.
func tokens(s string) int { return (len(s) + 3) / 4 }

type wireUsage struct {
	Input  int `json:"input_tokens"`
	Output int `json:"output_tokens"`
	Create int `json:"cache_creation_input_tokens"`
	Read   int `json:"cache_read_input_tokens"`
	Split  struct {
		Write5m int `json:"ephemeral_5m_input_tokens"`
		Write1h int `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

type wireBlock struct {
	Cache *struct {
		TTL string `json:"ttl"`
	} `json:"cache_control"`
}

type wireRequest struct {
	Model     string          `json:"model"`
	MaxTokens int             `json:"max_tokens"`
	Stream    bool            `json:"stream"`
	Tools     json.RawMessage `json:"tools"`
	System    []json.RawMessage
	Messages  []struct {
		Role    string            `json:"role"`
		Content []json.RawMessage `json:"content"`
	} `json:"messages"`
	OutputConfig json.RawMessage `json:"output_config"`
}

func (s *StandIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	var req wireRequest
	if err != nil || json.Unmarshal(body, &req) != nil || r.Method != "POST" || r.URL.Path != "/v1/messages" {
		s.fail(w, 400, "invalid_request_error", "")
		return
	}
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		s.fail(w, 401, "authentication_error", "")
		return
	}
	// Documented on 23 December 2026: these fields are refused.
	var raw map[string]json.RawMessage
	json.Unmarshal(body, &raw)
	for _, gone := range []string{"temperature", "top_p", "top_k"} {
		if _, ok := raw[gone]; ok {
			s.fail(w, 400, "invalid_request_error", "")
			return
		}
	}

	s.mu.Lock()
	s.calls[req.Model]++
	s.mu.Unlock()

	reply := s.Script(Call{
		Model:     req.Model,
		MaxTokens: req.MaxTokens,
		Subject:   subject(string(body)),
		Repair:    strings.Contains(string(body), "Some claims failed a check"),
		Raw:       string(body),
	})
	select {
	case <-time.After(reply.Delay):
	case <-r.Context().Done():
		return
	}
	if reply.Status != 0 && reply.Status != 200 {
		s.fail(w, reply.Status, reply.ErrType, reply.RetryAfter)
		return
	}
	if reply.Stop == "" {
		reply.Stop = "end_turn"
	}
	usage := s.usage(req)
	usage.Output = tokens(reply.Text)
	if req.Stream {
		s.stream(w, req.Model, reply, usage)
		return
	}
	var details any
	if reply.Stop == "refusal" {
		details = map[string]any{"type": "refusal", "category": reply.Category, "explanation": "scripted"}
	}
	content := []any{}
	if reply.Text != "" {
		content = append(content, map[string]any{"type": "text", "text": reply.Text})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Request-Id", s.id("req"))
	json.NewEncoder(w).Encode(map[string]any{
		"id": s.id("msg"), "type": "message", "role": "assistant", "model": req.Model,
		"content": content, "stop_reason": reply.Stop, "stop_sequence": nil,
		"stop_details": details, "usage": usage,
	})
}

// usage applies the documented rules of prompt caching. The order is
// tools, system, messages. An entry is written only where a block has
// cache_control, and it is found again only if every byte before that
// point is the same.
func (s *StandIn) usage(req wireRequest) wireUsage {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now()

	var prefix strings.Builder
	prefix.Write(req.Tools)
	fixed := req.Model + string(req.OutputConfig) // a change here is a different cache
	var u wireUsage
	marked := 0 // tokens up to the last cache_control
	var ttl time.Duration
	visit := func(raw json.RawMessage) {
		var b wireBlock
		json.Unmarshal(raw, &b)
		prefix.Write(withoutMark(raw))
		if b.Cache == nil {
			return
		}
		size := tokens(prefix.String())
		if size < minCacheable {
			return
		}
		ttl = 5 * time.Minute
		if b.Cache.TTL == "1h" {
			ttl = time.Hour
		}
		key := sha256.Sum256([]byte(fixed + prefix.String()))
		if e, ok := s.cache[key]; ok && now.Before(e.expires) {
			u.Read = size
			ttl = e.ttl
		}
		s.cache[key] = cacheEntry{now.Add(ttl), ttl} // written, or kept alive by use
		marked = size
	}
	for _, b := range req.System {
		visit(b)
	}
	for _, m := range req.Messages {
		for _, b := range m.Content {
			visit(b)
		}
	}
	u.Create = marked - u.Read
	u.Split.Write5m = u.Create
	if ttl == time.Hour {
		u.Split.Write5m, u.Split.Write1h = 0, u.Create
	}
	u.Input = tokens(prefix.String()) - marked
	return u
}

// withoutMark drops cache_control from a block, so that the mark itself
// is neither counted nor compared.
func withoutMark(raw json.RawMessage) []byte {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return raw
	}
	delete(fields, "cache_control")
	b, _ := json.Marshal(fields)
	return b
}

// stream sends the same answer as server-sent events, in small pieces.
func (s *StandIn) stream(w http.ResponseWriter, model string, reply Reply, usage wireUsage) {
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(event string, data map[string]any) {
		data["type"] = event
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		w.(http.Flusher).Flush()
	}
	send("message_start", map[string]any{"message": map[string]any{
		"id": s.id("msg"), "type": "message", "role": "assistant", "model": model,
		"content": []any{}, "stop_reason": nil, "stop_sequence": nil, "usage": usage,
	}})
	send("content_block_start", map[string]any{"index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
	const piece = 40
	for i := 0; i < len(reply.Text); i += piece {
		if reply.Break && i > len(reply.Text)/2 {
			send("error", map[string]any{"error": map[string]any{"type": "overloaded_error", "message": "Overloaded"}})
			return
		}
		send("content_block_delta", map[string]any{"index": 0, "delta": map[string]any{
			"type": "text_delta", "text": reply.Text[i:min(i+piece, len(reply.Text))],
		}})
	}
	send("content_block_stop", map[string]any{"index": 0})
	send("message_delta", map[string]any{
		"delta": map[string]any{"stop_reason": reply.Stop, "stop_sequence": nil},
		"usage": usage,
	})
	send("message_stop", map[string]any{})
}

func (s *StandIn) fail(w http.ResponseWriter, status int, kind, retryAfter string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Request-Id", s.id("req"))
	if retryAfter != "" {
		w.Header().Set("Retry-After", retryAfter)
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{
		"type": "error", "error": map[string]any{"type": kind, "message": "scripted"}, "request_id": "req_scripted",
	})
}

func (s *StandIn) id(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	return fmt.Sprintf("%s_%06d", prefix, s.seq)
}

// subject finds the id that the request is about.
func subject(body string) string {
	for _, before := range []string{"Read the evidence for dispute ", "Judge pair "} {
		if _, after, ok := strings.Cut(body, before); ok {
			if id, _, ok := strings.Cut(after, "."); ok {
				return id
			}
		}
	}
	return ""
}
