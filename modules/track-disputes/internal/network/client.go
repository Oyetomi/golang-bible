package network

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	// timeout is for one request: connecting, asking, and reading the whole answer.
	timeout = 10 * time.Second
	// maxAnswer is far more than the network ever sends, and far less than would hurt.
	maxAnswer = 1 << 20
)

// A Client talks to the card network over HTTP. It carries words, and it doesn't
// know what they mean.
type Client struct {
	url string // where the network listens, without a slash at the end
	key string // tells the network who we are
	web *http.Client
}

// NewClient returns a client for the network at url.
func NewClient(url, key string, web *http.Client) *Client {
	return &Client{url: url, key: key, web: web}
}

// A Notice is a message of the card network as it came, in the network's words.
// Read translates it.
type Notice struct {
	ID  string
	Raw []byte
}

// Notices returns what lies in our mailbox at the network, oldest first. A notice
// stays there until we Ack it, so the same one can come many times.
func (c *Client) Notices(ctx context.Context) ([]Notice, error) {
	var mailbox struct {
		Notices []jsontext.Value `json:"notices"`
	}
	if err := c.call(ctx, http.MethodGet, "/notices", "", nil, &mailbox); err != nil {
		return nil, err
	}
	notices := make([]Notice, len(mailbox.Notices))
	for i, raw := range mailbox.Notices {
		var n struct {
			ID string `json:"notice_id"`
		}
		_ = json.Unmarshal(raw, &n) // Read refuses one that has no id
		notices[i] = Notice{ID: n.ID, Raw: raw}
	}
	return notices, nil
}

// Ack takes a notice out of the mailbox. Doing that twice is fine.
func (c *Client) Ack(ctx context.Context, noticeID string) error {
	return c.call(ctx, http.MethodPost, "/notices/"+url.PathEscape(noticeID)+"/ack", "", nil, nil)
}

// call sends one request and reads the answer into out. The key says which request
// this is, so that the network does it once however often it comes. No key is
// needed for a request that may be done twice.
func (c *Client) call(ctx context.Context, method, path, key string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var body bytes.Buffer
	if in != nil {
		if err := json.MarshalWrite(&body, in); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, &body)
	if err != nil {
		return fmt.Errorf("ask for %s: %w", path, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}

	res, err := c.web.Do(req)
	if err != nil {
		return ErrUnavailable.Because(err)
	}
	defer res.Body.Close()
	// One byte more than we allow, to tell "just full" from "too much".
	text, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return ErrUnavailable.Because(fmt.Errorf("the answer to %s broke off: %w", path, err))
	}
	if len(text) > maxAnswer {
		return ErrUnreadable.Because(fmt.Errorf("the answer to %s is larger than %d bytes", path, maxAnswer))
	}
	if res.StatusCode != http.StatusOK {
		return problem(res.StatusCode, text)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(text, out); err != nil {
		return ErrUnreadable.Because(fmt.Errorf("the answer to %s: %w", path, err))
	}
	return nil
}

// problem says what a refusal means for us.
func problem(status int, text []byte) error {
	var refusal struct {
		Err string `json:"err"` // the network's code, such as RSP_LATE
		Msg string `json:"msg"`
	}
	_ = json.Unmarshal(text, &refusal) // a gateway on the way may answer with a web page
	cause := fmt.Errorf("the network answered %d %s %s", status, refusal.Err, refusal.Msg)
	switch {
	case status >= 500 || status == http.StatusTooManyRequests:
		return ErrUnavailable.Because(cause)
	case refusal.Err == "RSP_LATE":
		return ErrTooLate.Because(cause)
	}
	return ErrRefused.Because(cause)
}
