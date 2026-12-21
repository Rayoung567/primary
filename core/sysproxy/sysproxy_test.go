package sysproxy

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

type fakeExec struct {
	calls   [][]string
	outputs map[string]string // key: space-joined args after the command name
	fail    map[string]bool
}

func (f *fakeExec) run(name string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	key := strings.Join(args, " ")
	if f.fail[key] {
		return nil, errors.New("boom")
	}
	return []byte(f.outputs[key]), nil
}

func (f *fakeExec) has(call string) bool {
	for _, c := range f.calls {
		if strings.Join(c, " ") == call {
			return true
		}
	}
	return false
}

func TestGnomeEnableAndRestore(t *testing.T) {
	f := &fakeExec{outputs: map[string]string{"get org.gnome.system.proxy mode": "'auto'\n"}}
	g := gnomeManager{run: f.run}
	snap, err := g.Enable(Settings{Host: "127.0.0.1", Port: 7890})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"gsettings set org.gnome.system.proxy.http host 127.0.0.1",
		"gsettings set org.gnome.system.proxy.https port 7890",
		"gsettings set org.gnome.system.proxy.socks port 7890",
		"gsettings set org.gnome.system.proxy mode manual",
	} {
		if !f.has(want) {
			t.Errorf("missing call %q in %v", want, f.calls)
		}
	}
	if last := strings.Join(f.calls[len(f.calls)-1], " "); last != "gsettings set org.gnome.system.proxy mode manual" {
		t.Errorf("mode must be switched last, last call = %q", last)
	}

	f.calls = nil
	if err := g.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.calls, [][]string{{"gsettings", "set", "org.gnome.system.proxy", "mode", "'auto'"}}) {
		t.Errorf("restore calls = %v", f.calls)
	}
}

func TestGnomeUnsupportedWithoutSchema(t *testing.T) {
	f := &fakeExec{fail: map[string]bool{"list-keys org.gnome.system.proxy": true}}
	if _, err := (gnomeManager{run: f.run}).Enable(Settings{Host: "h", Port: 1}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
	if err := (gnomeManager{run: f.run}).Restore([]byte("garbage")); err == nil {
		t.Error("corrupt snapshot accepted")
	}
}

const macListing = "An asterisk (*) denotes that a network service is disabled.\nWi-Fi\n*Thunderbolt Bridge\nUSB 10/100 LAN\n"

func macFake() *fakeExec {
	return &fakeExec{outputs: map[string]string{
		"-listallnetworkservices":               macListing,
		"-getwebproxy Wi-Fi":                    "Enabled: Yes\nServer: corp.example.com\nPort: 3128\nAuthenticated Proxy Enabled: 0\n",
		"-getsecurewebproxy Wi-Fi":              "Enabled: No\nServer: \nPort: 0\n",
		"-getsocksfirewallproxy Wi-Fi":          "Enabled: No\nServer: \nPort: 0\n",
		"-getwebproxy USB 10/100 LAN":           "Enabled: No\nServer: \nPort: 0\n",
		"-getsecurewebproxy USB 10/100 LAN":     "Enabled: No\nServer: \nPort: 0\n",
		"-getsocksfirewallproxy USB 10/100 LAN": "Enabled: No\nServer: \nPort: 0\n",
	}}
}

func TestMacEnableAndRestore(t *testing.T) {
	f := macFake()
	m := macManager{run: f.run}
	snap, err := m.Enable(Settings{Host: "127.0.0.1", Port: 7890})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"networksetup -setwebproxy Wi-Fi 127.0.0.1 7890 off",
		"networksetup -setsecurewebproxystate Wi-Fi on",
		"networksetup -setsocksfirewallproxy USB 10/100 LAN 127.0.0.1 7890 off",
	} {
		if !f.has(want) {
			t.Errorf("missing call %q", want)
		}
	}
	if f.has("networksetup -setwebproxy Thunderbolt Bridge 127.0.0.1 7890 off") {
		t.Error("disabled service was modified")
	}

	f.calls = nil
	if err := m.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if !f.has("networksetup -setwebproxy Wi-Fi corp.example.com 3128 off") {
		t.Errorf("previous proxy not restored: %v", f.calls)
	}
	if !f.has("networksetup -setsecurewebproxystate Wi-Fi off") || !f.has("networksetup -setsocksfirewallproxystate USB 10/100 LAN off") {
		t.Errorf("previously-off proxies not switched off: %v", f.calls)
	}
}

func TestParseMacProxy(t *testing.T) {
	p := parseMacProxy("Enabled: Yes\nServer: a.example.com\nPort: 8080\n")
	if !p.Enabled || p.Server != "a.example.com" || p.Port != 8080 {
		t.Errorf("%+v", p)
	}
}

func TestMacNoServices(t *testing.T) {
	f := &fakeExec{outputs: map[string]string{"-listallnetworkservices": "notice only\n"}}
	if _, err := (macManager{run: f.run}).Enable(Settings{Host: "h", Port: 1}); !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
}
