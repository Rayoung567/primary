package adapters

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/Rayoung567/primary/core/ir"
)

// PrimaryFormat is the value of the "format" field of the project's own
// subscription document (schema: spec/subscription.v1.schema.json).
const PrimaryFormat = "primary.subscription"

// primaryDoc is the on-the-wire form of the own format: the IR without
// adapter-local fields (source format, warnings).
type primaryDoc struct {
	Format  string     `json:"format"`
	Version int        `json:"version"`
	Meta    ir.Meta    `json:"meta"`
	Nodes   []ir.Node  `json:"nodes"`
	Groups  []ir.Group `json:"groups,omitempty"`
	Rules   []ir.Rule  `json:"rules,omitempty"`
}

// MarshalPrimary serializes sub as a document of the project's own format.
func MarshalPrimary(sub *ir.Subscription) ([]byte, error) {
	doc := primaryDoc{
		Format:  PrimaryFormat,
		Version: ir.Version,
		Meta:    sub.Meta,
		Nodes:   sub.Nodes,
		Groups:  sub.Groups,
		Rules:   sub.Rules,
	}
	if doc.Nodes == nil {
		doc.Nodes = []ir.Node{}
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

type primaryAdapter struct{}

func (primaryAdapter) Name() string { return "primary" }

func (primaryAdapter) Sniff(body []byte) bool {
	return jsonFormatField(body) == PrimaryFormat
}

func (primaryAdapter) Parse(body []byte) (*ir.Subscription, error) {
	var doc primaryDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if doc.Format != PrimaryFormat {
		return nil, fmt.Errorf("not a %s document", PrimaryFormat)
	}
	if doc.Version < 1 || doc.Version > ir.Version {
		return nil, fmt.Errorf("unsupported %s version %d (this client supports up to %d; please update)", PrimaryFormat, doc.Version, ir.Version)
	}
	sub := ir.New("primary")
	sub.Meta, sub.Groups, sub.Rules = doc.Meta, doc.Groups, doc.Rules
	for _, n := range doc.Nodes {
		sub.AddNode(n)
	}
	if len(sub.Nodes) == 0 {
		return nil, fmt.Errorf("no usable nodes found (%d skipped)", len(sub.Warnings))
	}
	return sub, nil
}

// jsonFormatField returns the top-level "format" string of a JSON object, or
// "" when body is not such an object.
func jsonFormatField(body []byte) string {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ""
	}
	var probe struct {
		Format string `json:"format"`
	}
	if json.Unmarshal(trimmed, &probe) != nil {
		return ""
	}
	return probe.Format
}
