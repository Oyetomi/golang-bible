// Package tax asks a service outside Meridian which tax rate belongs to a place. It isn't
// our service: it's slow on some days and gone on others, and nobody asks us before it
// changes.
package tax

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	oneTry     = 3 * time.Second        // for one question and its whole answer
	patience   = 20 * time.Second       // for all tries together, with the pauses
	firstPause = 200 * time.Millisecond // each pause is up to twice as long as the one before
	maxPause   = 5 * time.Second
	maxAnswer  = 64 << 10
)

// A Client asks the tax service.
type Client struct {
	url string // without a slash at the end
	web *http.Client
}

// NewClient returns a client for the service at url.
func NewClient(url string, web *http.Client) *Client { return &Client{url: url, web: web} }

// Rate returns the tax rate of a place on a day, in hundredths of a percent. It tries
// again when that can help, and gives up after 20 seconds with ErrUnavailable.
//
// TODO: this draft tries five times, whatever went wrong and without a pause. Which
// failures can go away by themselves? Wait longer after each try, not all of us equally
// long, and never less than the service asked for. Stop when patience is used up.
func (c *Client) Rate(ctx context.Context, place string, day time.Time) (rate int, err error) {
	for range 5 {
		if rate, _, err = c.ask(ctx, place, day); err == nil {
			return rate, nil
		}
	}
	return 0, err
}

// ask asks once. wait is how long the service wants to be left alone, if it said so.
//
// TODO: every refusal is "unavailable" here, also a place that nobody knows. And when
// the answer has no percent in it, the merchant pays no tax at all.
func (c *Client) ask(ctx context.Context, place string, day time.Time) (rate int, wait time.Duration, err error) {
	ctx, cancel := context.WithTimeout(ctx, oneTry)
	defer cancel()
	query := url.Values{"place": {place}, "day": {day.Format(time.DateOnly)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"/rate?"+query.Encode(), nil)
	if err != nil {
		return 0, 0, err
	}
	res, err := c.web.Do(req)
	if err != nil {
		return 0, 0, ErrUnavailable.Because(err)
	}
	defer res.Body.Close()
	text, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return 0, 0, ErrUnavailable.Because(err)
	}
	if res.StatusCode != http.StatusOK {
		return 0, 0, ErrUnavailable.Because(fmt.Errorf("the rate of %q: %s", place, res.Status))
	}
	var answer struct {
		Percent string `json:"percent"`
	}
	if err := json.Unmarshal(text, &answer); err != nil {
		return 0, 0, ErrUnreadable.Because(err)
	}
	if answer.Percent == "" {
		return 0, 0, nil
	}
	if rate, err = percent(answer.Percent); err != nil {
		return 0, 0, ErrUnreadable.Because(err)
	}
	return rate, 0, nil
}

// percent turns "19" into 1900 and "7.25" into 725, without a float on the way.
func percent(text string) (int, error) {
	before, after, _ := strings.Cut(text, ".")
	if before == "" || len(before) > 3 || len(after) > 2 {
		return 0, fmt.Errorf("%q isn't a percentage with at most two decimals", text)
	}
	n, err := strconv.ParseUint(before+(after + "00")[:2], 10, 32)
	if err != nil || n > 10_000 {
		return 0, fmt.Errorf("%q isn't a percentage from 0 to 100", text)
	}
	return int(n), nil
}
