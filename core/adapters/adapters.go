// Package adapters converts subscription documents in various formats into
// the intermediate representation (ir.Subscription).
//
// Adding a format means implementing Adapter and registering it in the
// registry below; nothing else in the pipeline needs to change.
package adapters

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/Rayoung567/primary/core/ir"
)

// Adapter parses one subscription format.
type Adapter interface {
	// Name is a short stable identifier, e.g. "clash".
	Name() string
	// Sniff reports whether body looks like this format. It must be cheap and
	// must not report true for formats it cannot parse.
	Sniff(body []byte) bool
	// Parse converts body to IR. Individual unsupported or malformed nodes are
	// reported through Subscription.Warnings rather than failing the whole
	// document; an error means nothing usable was found.
	Parse(body []byte) (*ir.Subscription, error)
}

// ErrUnknownFormat is returned when no adapter recognises the document.
var ErrUnknownFormat = errors.New("unrecognized subscription format")

// registry is ordered: the project's own format first, then other structured
// formats (JSON before YAML), the permissive base64 URI
// list last because it is the fallback.
var registry = []Adapter{
	primaryAdapter{},
	singboxAdapter{},
	sip008Adapter{},
	clashAdapter{},
	base64URIAdapter{},
}

// Names returns the names of all registered adapters.
func Names() []string {
	names := make([]string, len(registry))
	for i, a := range registry {
		names[i] = a.Name()
	}
	return names
}

// Parse sniffs the format of body and parses it.
func Parse(body []byte) (*ir.Subscription, error) {
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, errors.New("empty subscription body")
	}
	for _, a := range registry {
		if a.Sniff(body) {
			return a.Parse(body)
		}
	}
	return nil, ErrUnknownFormat
}

// ParseAs parses body with the named adapter, skipping sniffing.
func ParseAs(name string, body []byte) (*ir.Subscription, error) {
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	for _, a := range registry {
		if a.Name() == name {
			return a.Parse(body)
		}
	}
	return nil, fmt.Errorf("unknown format %q (available: %v)", name, Names())
}
