package adapters

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v5"
)

func compileSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	path := filepath.Join("..", "..", "spec", "subscription.v1.schema.json")
	sch, err := jsonschema.NewCompiler().Compile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sch
}

func validate(t *testing.T, sch *jsonschema.Schema, doc []byte) error {
	t.Helper()
	var v any
	if err := json.Unmarshal(doc, &v); err != nil {
		t.Fatal(err)
	}
	return sch.Validate(v)
}

func TestPrimaryFormatRoundTrip(t *testing.T) {
	sch := compileSchema(t)
	for _, fx := range []string{"uri-list.txt", "clash.yaml", "singbox.json", "sip008.json"} {
		t.Run(fx, func(t *testing.T) {
			orig, err := Parse(fixture(t, fx))
			if err != nil {
				t.Fatal(err)
			}
			doc, err := MarshalPrimary(orig)
			if err != nil {
				t.Fatal(err)
			}
			if err := validate(t, sch, doc); err != nil {
				t.Fatalf("exported document violates the schema: %v", err)
			}
			back, err := Parse(doc)
			if err != nil {
				t.Fatal(err)
			}
			if back.Format != "primary" || len(back.Warnings) != 0 {
				t.Errorf("format=%q warnings=%v", back.Format, back.Warnings)
			}
			if !reflect.DeepEqual(orig.Nodes, back.Nodes) || orig.Meta != back.Meta {
				t.Errorf("round trip changed the subscription")
			}
		})
	}
}

func TestPrimaryFixtureMatchesSchemaAndParses(t *testing.T) {
	doc := fixture(t, "primary.json")
	if err := validate(t, compileSchema(t), doc); err != nil {
		t.Fatal(err)
	}
	sub, err := Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	if sub.Format != "primary" || len(sub.Nodes) != 10 || sub.Meta.Name != "Synthetic Plan" ||
		sub.Meta.Total != 107374182400 || sub.Meta.UpdateIntervalHours != 12 {
		t.Errorf("format=%q nodes=%d meta=%+v", sub.Format, len(sub.Nodes), sub.Meta)
	}
}

func TestSchemaRejectsInvalidDocuments(t *testing.T) {
	sch := compileSchema(t)
	bad := map[string]string{
		"wrong version":   `{"format":"primary.subscription","version":2,"nodes":[]}`,
		"missing options": `{"format":"primary.subscription","version":1,"nodes":[{"name":"a","protocol":"trojan","server":"x","port":443}]}`,
		"bad port":        `{"format":"primary.subscription","version":1,"nodes":[{"name":"a","protocol":"trojan","server":"x","port":70000,"trojan":{"password":"p"}}]}`,
		"unknown proto":   `{"format":"primary.subscription","version":1,"nodes":[{"name":"a","protocol":"wat","server":"x","port":1}]}`,
	}
	for name, doc := range bad {
		if err := validate(t, sch, []byte(doc)); err == nil {
			t.Errorf("%s: schema accepted an invalid document", name)
		}
	}
	// Unknown fields must be accepted (forward compatibility).
	ok := `{"format":"primary.subscription","version":1,"future":true,"nodes":[{"name":"a","protocol":"trojan","server":"x","port":443,"trojan":{"password":"p"},"new_field":1}]}`
	if err := validate(t, sch, []byte(ok)); err != nil {
		t.Errorf("unknown fields rejected: %v", err)
	}
	if sub, err := Parse([]byte(ok)); err != nil || len(sub.Nodes) != 1 {
		t.Errorf("parse with unknown fields: %v", err)
	}
}

func TestPrimaryRejectsNewerVersion(t *testing.T) {
	_, err := Parse([]byte(`{"format":"primary.subscription","version":99,"nodes":[]}`))
	if err == nil || !strings.Contains(err.Error(), "update") {
		t.Errorf("err = %v", err)
	}
}

func TestParseSingBoxJSON(t *testing.T) {
	sub, err := Parse(fixture(t, "singbox.json"))
	if err != nil {
		t.Fatal(err)
	}
	if sub.Format != "singbox" || len(sub.Nodes) != 4 {
		t.Fatalf("format=%q nodes=%v", sub.Format, nodeNames(sub))
	}
	vl := nodeByName(t, sub, "SB VLESS WS")
	if vl.Transport == nil || vl.Transport.Path != "/vl" || vl.Transport.Host != "vless2.example.com" ||
		vl.TLS == nil || vl.TLS.Fingerprint != "chrome" {
		t.Errorf("vless = %+v %+v", vl.Transport, vl.TLS)
	}
	hy := nodeByName(t, sub, "SB Hy2")
	if hy.Hysteria2.UpMbps != 50 || hy.Hysteria2.Obfs != "salamander" || !hy.TLS.Insecure {
		t.Errorf("hy2 = %+v %+v", hy.Hysteria2, hy.TLS)
	}
	var tuic, groups bool
	for _, w := range sub.Warnings {
		tuic = tuic || strings.Contains(w, "tuic")
		groups = groups || strings.Contains(w, "selector")
	}
	if !tuic || !groups {
		t.Errorf("warnings = %v", sub.Warnings)
	}
}

func TestParseSIP008(t *testing.T) {
	sub, err := Parse(fixture(t, "sip008.json"))
	if err != nil {
		t.Fatal(err)
	}
	if sub.Format != "sip008" || len(sub.Nodes) != 2 || len(sub.Warnings) != 1 {
		t.Fatalf("format=%q nodes=%v warnings=%v", sub.Format, nodeNames(sub), sub.Warnings)
	}
	p := nodeByName(t, sub, "SIP008 Plugin")
	if p.Port != 8389 || p.Shadowsocks.Plugin != "obfs-local" || p.Shadowsocks.PluginOpts != "obfs=http;obfs-host=cdn.example.com" {
		t.Errorf("plugin node = %+v %+v", p, p.Shadowsocks)
	}
	if sub.Meta.Download != 1073741824 || sub.Meta.Total != 1073741824+9663676416 {
		t.Errorf("meta = %+v", sub.Meta)
	}
}

func TestJSONFormatsDoNotStealEachOther(t *testing.T) {
	cases := map[string]string{
		"primary.json": "primary", "singbox.json": "singbox", "sip008.json": "sip008", "clash.yaml": "clash",
	}
	for fx, want := range cases {
		sub, err := Parse(fixture(t, fx))
		if err != nil || sub.Format != want {
			t.Errorf("%s: format=%v err=%v, want %s", fx, sub, err, want)
		}
	}
}

func TestMarshalPrimaryEmptyNodes(t *testing.T) {
	sub, _ := Parse(fixture(t, "sip008.json"))
	sub.Nodes = nil
	doc, err := MarshalPrimary(sub)
	if err != nil || !bytes.Contains(doc, []byte(`"nodes": []`)) {
		t.Errorf("doc=%s err=%v", doc, err)
	}
}
