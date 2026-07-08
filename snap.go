// Package rpisnap provides a client interface to the rpisnapper
// service. The latter polls a camera and provides web access to an
// RPi camera module. This client obtains images from the service
// for local processing.
package rpisnap

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Request is the service request for RPCs.
type Request struct {
	Cmd   string
	Value float64
}

// Response is the service response for RPCs.
type Response struct {
	// Error from this request.
	Error string
	// Frames per second so far.
	FPS float64
	// Focus is the number of cm away to focus at.
	Focus float64
	// Exposure is the number of ms to expose the picture.
	Exposure int
	// Gain is the gain value (1-8).
	Gain float64
}

// Client holds connection information.
type Client struct {
	base string
	h    *http.Client
}

// New returns a new client connection to the photo service.
func New(target string) *Client {
	return &Client{
		base: target,
		h: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// fetch fetches a page from the configured target.
func (c *Client) fetch(ctx context.Context, page string, post interface{}) ([]byte, error) {
	var req *http.Request
	var err error
	u := fmt.Sprint(c.base, page)
	if post != nil {
		var j []byte
		if j, err = json.Marshal(post); err != nil {
			return nil, err
		}
		form := url.Values{}
		form.Set("rpc", string(j))
		payload := strings.NewReader(form.Encode())
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, u, payload)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	}
	var resp *http.Response
	if resp, err = c.h.Do(req); err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// Fetch fetches the most recent content of a specific page.
func (c *Client) Fetch(ctx context.Context, page string) (data []byte, err error) {
	return c.fetch(ctx, page, nil)
}

// req requests something of the service
func (c *Client) req(ctx context.Context, r Request) Response {
	d, err := c.fetch(ctx, "/rpc", r)
	if err != nil {
		return Response{Error: fmt.Sprintf("bad request: %v", err)}
	}
	var resp Response
	if err = json.Unmarshal(d, &resp); err != nil {
		return Response{Error: fmt.Sprintf("bad response: %v", err)}
	}
	return resp
}

// NewFetch fetches content known to be newer than when this function
// is called.
func (c *Client) NewFetch(ctx context.Context, page string) (data []byte, err error) {
	resp := c.req(ctx, Request{Cmd: "wait"})
	if resp.Error != "" {
		return nil, fmt.Errorf("wait request error: %q", resp.Error)
	}
	return c.fetch(ctx, page, nil)
}
