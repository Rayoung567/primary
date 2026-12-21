package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// Controller talks to the sing-box Clash-compatible API that the compiler
// enables, to switch nodes and read status of a running core.
type Controller struct {
	Addr   string // host:port
	Secret string
	Client *http.Client
}

func (c *Controller) do(ctx context.Context, method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, "http://"+c.Addr+path, rdr)
	if err != nil {
		return err
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("controller: %s: %s", resp.Status, bytes.TrimSpace(msg))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// Select sets the active outbound of a selector group.
func (c *Controller) Select(ctx context.Context, group, outbound string) error {
	return c.do(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), map[string]string{"name": outbound}, nil)
}

// Selected returns the active outbound of a selector group.
func (c *Controller) Selected(ctx context.Context, group string) (string, error) {
	var r struct {
		Now string `json:"now"`
	}
	if err := c.do(ctx, http.MethodGet, "/proxies/"+url.PathEscape(group), nil, &r); err != nil {
		return "", err
	}
	return r.Now, nil
}

// Delay measures the latency in milliseconds of an outbound.
func (c *Controller) Delay(ctx context.Context, outbound, testURL string, timeout time.Duration) (int, error) {
	q := url.Values{"url": {testURL}, "timeout": {fmt.Sprint(timeout.Milliseconds())}}
	var r struct {
		Delay int `json:"delay"`
	}
	err := c.do(ctx, http.MethodGet, "/proxies/"+url.PathEscape(outbound)+"/delay?"+q.Encode(), nil, &r)
	return r.Delay, err
}
