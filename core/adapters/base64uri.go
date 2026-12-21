package adapters

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/Rayoung567/primary/core/ir"
)

// base64URIAdapter handles the most common subscription format: a (usually
// base64 encoded) list of one share link per line.
type base64URIAdapter struct{}

func (base64URIAdapter) Name() string { return "base64uri" }

func (base64URIAdapter) Sniff(body []byte) bool {
	lines, err := uriLines(body)
	return err == nil && len(lines) > 0
}

func (base64URIAdapter) Parse(body []byte) (*ir.Subscription, error) {
	lines, err := uriLines(body)
	if err != nil {
		return nil, err
	}
	sub := ir.New("base64uri")
	for _, line := range lines {
		node, err := parseShareLink(line)
		if err != nil {
			sub.Warnf("skipped %s: %v", linkLabel(line), err)
			continue
		}
		sub.AddNode(*node)
	}
	if len(sub.Nodes) == 0 {
		return nil, fmt.Errorf("no usable nodes found (%d link(s) skipped)", len(sub.Warnings))
	}
	return sub, nil
}

// linkLabel returns a log-safe description of a share link: the scheme only,
// never credentials.
func linkLabel(line string) string {
	if i := strings.Index(line, "://"); i > 0 {
		return line[:i] + "://"
	}
	return "link"
}

// uriLines returns the non-empty, non-comment lines of the (possibly base64
// encoded) body, each of which must look like a URI.
func uriLines(body []byte) ([]string, error) {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return nil, errors.New("empty body")
	}
	if !looksLikeURIList(text) {
		decoded, err := decodeBase64(text)
		if err != nil {
			return nil, fmt.Errorf("not a URI list and not valid base64: %w", err)
		}
		text = string(bytes.TrimPrefix(decoded, []byte("\xef\xbb\xbf")))
		if !looksLikeURIList(text) {
			return nil, errors.New("decoded body is not a URI list")
		}
	}
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		lines = append(lines, l)
	}
	return lines, nil
}

// looksLikeURIList reports whether the first non-blank line has a scheme.
func looksLikeURIList(text string) bool {
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		i := strings.Index(l, "://")
		if i <= 0 {
			return false
		}
		for _, r := range l[:i] {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.') {
				return false
			}
		}
		return true
	}
	return false
}
