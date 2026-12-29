// Package slskd runs a private slskd (Soulseek client daemon) for Antra and talks to its HTTP API.
// The daemon listens on 127.0.0.1 only, with a random API key limited to loopback callers.
package slskd

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client calls one slskd's API with its key.
type Client struct {
	Base string // http://127.0.0.1:port
	key  string
	hc   *http.Client

	backoff  time.Duration // between enqueue retries, times the attempt (capped at 8x)
	stallMax time.Duration // how long an enqueue waits out a stalled Soulseek server
}

// NewClient talks to base with key. Loopback only: no proxy.
func NewClient(base, key string) *Client {
	return &Client{Base: strings.TrimRight(base, "/"), key: key, backoff: 2 * time.Second, stallMax: 8 * time.Minute,
		hc: &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 20 * time.Second}}
}

// APIError is a non-2xx answer.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string { return fmt.Sprintf("slskd: HTTP %d: %s", e.Status, e.Body) }

// IsStatus says whether err is an APIError with that status.
func IsStatus(err error, status int) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == status
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+"/api/v0"+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", c.key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return &APIError{Status: resp.StatusCode, Body: strings.TrimSpace(string(b))}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(out)
}

// Server is the Soulseek server connection as slskd reports it.
type Server struct {
	State      string `json:"state"`
	IsLoggedIn bool   `json:"isLoggedIn"`
}

// Server reads the Soulseek connection state.
func (c *Client) Server(ctx context.Context) (Server, error) {
	var app struct {
		Server Server `json:"server"`
	}
	err := c.do(ctx, http.MethodGet, "/application", nil, &app)
	return app.Server, err
}

// File is one shared file in a search response. Length is seconds.
type File struct {
	Filename   string `json:"filename"`
	Size       int64  `json:"size"`
	BitRate    int    `json:"bitRate"`
	BitDepth   int    `json:"bitDepth"`
	SampleRate int    `json:"sampleRate"`
	Length     int    `json:"length"`
}

// Response is one peer's answer to a search. Locked files come in another list and are left out.
type Response struct {
	Username          string `json:"username"`
	Files             []File `json:"files"`
	HasFreeUploadSlot bool   `json:"hasFreeUploadSlot"`
	QueueLength       int    `json:"queueLength"`
	UploadSpeed       int    `json:"uploadSpeed"` // bytes/s
}

// SearchState is a search's progress.
type SearchState struct {
	IsComplete    bool   `json:"isComplete"`
	ResponseCount int    `json:"responseCount"`
	State         string `json:"state"`
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// StartSearch starts a network search and returns its id.
func (c *Client) StartSearch(ctx context.Context, text string, timeout time.Duration) (string, error) {
	id := newID()
	err := c.do(ctx, http.MethodPost, "/searches", map[string]any{
		"id": id, "searchText": text, "searchTimeout": timeout.Milliseconds(),
		"responseLimit": 200, "fileLimit": 10000, "filterResponses": true, "minimumResponseFileCount": 1,
	}, nil)
	return id, err
}

// Search reads a search's state.
func (c *Client) Search(ctx context.Context, id string) (SearchState, error) {
	var s SearchState
	err := c.do(ctx, http.MethodGet, "/searches/"+url.PathEscape(id), nil, &s)
	return s, err
}

// Responses reads what peers answered so far.
func (c *Client) Responses(ctx context.Context, id string) ([]Response, error) {
	var rs []Response
	err := c.do(ctx, http.MethodGet, "/searches/"+url.PathEscape(id)+"/responses", nil, &rs)
	return rs, err
}

// StopSearch ends a running search and waits (up to 5 s) for slskd to finish it: its responses are
// only saved, and readable, once a search is complete.
func (c *Client) StopSearch(ctx context.Context, id string) {
	path := "/searches/" + url.PathEscape(id)
	if st, err := c.Search(ctx, id); err != nil || st.IsComplete {
		return
	}
	c.do(ctx, http.MethodPut, path, nil, nil)
	for i := 0; i < 25; i++ {
		if st, err := c.Search(ctx, id); err != nil || st.IsComplete {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// DeleteSearch forgets a finished search (slskd keeps every search otherwise; deleting a running one
// makes slskd fail its own bookkeeping with "affected 0 row(s)").
func (c *Client) DeleteSearch(ctx context.Context, id string) error {
	c.StopSearch(ctx, id)
	return c.do(ctx, http.MethodDelete, "/searches/"+url.PathEscape(id), nil, nil)
}

// Transfer is one download as slskd tracks it. State is e.g. "Queued, Remotely", "InProgress", "Completed, Succeeded".
type Transfer struct {
	ID               string  `json:"id"`
	Username         string  `json:"username"`
	Filename         string  `json:"filename"`
	Size             int64   `json:"size"`
	State            string  `json:"state"`
	BytesTransferred int64   `json:"bytesTransferred"`
	AverageSpeed     float64 `json:"averageSpeed"`
	PlaceInQueue     *int    `json:"placeInQueue"`
	Exception        string  `json:"exception"`
}

// Done says the transfer ended; OK says it ended with the whole file.
func (t Transfer) Done() bool { return strings.HasPrefix(t.State, "Completed") }
func (t Transfer) OK() bool   { return t.Done() && strings.Contains(t.State, "Succeeded") }

// Enqueue asks user for one file and returns the transfer slskd made for it.
func (c *Client) Enqueue(ctx context.Context, user string, f File) (Transfer, error) {
	var out struct {
		Enqueued []Transfer `json:"enqueued"`
	}
	path := "/transfers/downloads/" + url.PathEscape(user)
	body := []map[string]any{{"filename": f.Filename, "size": f.Size}}
	var err error
	for try, end := 0, time.Now().Add(c.stallMax); ; try++ {
		err = c.do(ctx, http.MethodPost, path, body, &out)
		// 429: slskd takes one enqueue at a time. 500 "wait timed out": the Soulseek server did not answer the
		// peer-address lookup. Seen live: after a login the server can ignore those for minutes, for every
		// peer alike, so this waits it out here instead of spending the fallback peers on it.
		stalled := IsStatus(err, http.StatusInternalServerError) && strings.Contains(err.Error(), "timed out")
		if (!IsStatus(err, http.StatusTooManyRequests) && !stalled) || time.Now().After(end) {
			break
		}
		select {
		case <-ctx.Done():
			return Transfer{}, ctx.Err()
		case <-time.After(min(time.Duration(try+1)*c.backoff, 8*c.backoff)):
		}
	}
	if err != nil {
		return Transfer{}, err
	}
	if len(out.Enqueued) == 0 {
		return Transfer{}, errors.New("slskd: the peer refused the file")
	}
	return out.Enqueued[0], nil
}

// Transfer reads one download.
func (c *Client) Transfer(ctx context.Context, user, id string) (Transfer, error) {
	var t Transfer
	err := c.do(ctx, http.MethodGet, "/transfers/downloads/"+url.PathEscape(user)+"/"+url.PathEscape(id), nil, &t)
	return t, err
}

// Cancel stops a download and drops it from slskd's list.
func (c *Client) Cancel(ctx context.Context, user, id string) error {
	return c.do(ctx, http.MethodDelete, "/transfers/downloads/"+url.PathEscape(user)+"/"+url.PathEscape(id)+"?remove=true", nil, nil)
}
