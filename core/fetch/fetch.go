// Package fetch downloads subscriptions and extracts the metadata that
// providers send in HTTP response headers.
package fetch

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Rayoung567/primary/core/ir"
)

const (
	// DefaultUserAgent is sent unless overridden. Providers often pick the
	// response format from the User-Agent, so it is configurable per profile.
	DefaultUserAgent = "primary/0.1 (sing-box)"
	// DefaultMaxBytes caps the response body size.
	DefaultMaxBytes = 16 << 20
	// DefaultTimeout bounds one fetch.
	DefaultTimeout = 30 * time.Second
)

// Options configures Fetch.
type Options struct {
	UserAgent string
	Timeout   time.Duration
	MaxBytes  int64
	// ETag, if set, is sent as If-None-Match.
	ETag string
	// Client overrides the HTTP client (tests, custom proxy).
	Client *http.Client
}

// Result is the outcome of a successful Fetch.
type Result struct {
	// NotModified is true when the server answered 304; Body is empty then.
	NotModified bool
	Body        []byte
	ETag        string
	// Meta is taken from response headers only.
	Meta ir.Meta
}

// Fetch downloads rawURL. Only http and https are accepted. Errors never
// contain the full URL because it usually embeds a secret token.
func Fetch(ctx context.Context, rawURL string, opts Options) (*Result, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, errors.New("invalid subscription URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("unsupported URL scheme %q (want http or https)", u.Scheme)
	}
	if u.Host == "" {
		return nil, errors.New("subscription URL has no host")
	}
	if opts.UserAgent == "" {
		opts.UserAgent = DefaultUserAgent
	}
	if opts.Timeout == 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxBytes == 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{}
	}

	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, errors.New("invalid subscription URL")
	}
	req.Header.Set("User-Agent", opts.UserAgent)
	req.Header.Set("Accept", "*/*")
	if opts.ETag != "" {
		req.Header.Set("If-None-Match", opts.ETag)
	}

	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("fetching %s: %w", RedactURL(rawURL), err)
	}
	defer resp.Body.Close()

	res := &Result{ETag: resp.Header.Get("ETag"), Meta: ParseHeaders(resp.Header)}
	switch {
	case resp.StatusCode == http.StatusNotModified:
		res.NotModified = true
		if res.ETag == "" {
			res.ETag = opts.ETag
		}
		return res, nil
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return nil, fmt.Errorf("fetching %s: unexpected HTTP status %s", RedactURL(rawURL), resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, opts.MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading response from %s: %w", RedactURL(rawURL), err)
	}
	if int64(len(body)) > opts.MaxBytes {
		return nil, fmt.Errorf("response from %s exceeds %d bytes", RedactURL(rawURL), opts.MaxBytes)
	}
	res.Body = body
	return res, nil
}

// RedactURL reduces a URL to scheme://host so it can be logged without its
// token-bearing path and query.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "<invalid url>"
	}
	return u.Scheme + "://" + u.Host + "/..."
}

// ParseHeaders extracts subscription metadata from response headers.
func ParseHeaders(h http.Header) ir.Meta {
	m := ParseUserinfo(h.Get("Subscription-Userinfo"))
	if v := strings.TrimSpace(h.Get("Profile-Update-Interval")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			m.UpdateIntervalHours = n
		}
	}
	m.WebPage = strings.TrimSpace(h.Get("Profile-Web-Page-Url"))
	m.Name = headerName(h)
	return m
}

func headerName(h http.Header) string {
	if t := strings.TrimSpace(h.Get("Profile-Title")); t != "" {
		if rest, ok := strings.CutPrefix(t, "base64:"); ok {
			if b, err := base64.StdEncoding.DecodeString(rest); err == nil {
				return strings.TrimSpace(string(b))
			}
		}
		return t
	}
	if cd := h.Get("Content-Disposition"); cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil {
			if name := params["filename"]; name != "" {
				return name
			}
		}
	}
	return ""
}

// ParseUserinfo parses a Subscription-Userinfo header value such as
// "upload=1; download=2; total=3; expire=4". Unknown or malformed fields are
// ignored.
func ParseUserinfo(v string) ir.Meta {
	var m ir.Meta
	for _, part := range strings.Split(v, ";") {
		key, val, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil || n < 0 {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "upload":
			m.Upload = int64(n)
		case "download":
			m.Download = int64(n)
		case "total":
			m.Total = int64(n)
		case "expire":
			m.Expire = int64(n)
		}
	}
	return m
}
