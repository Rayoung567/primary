# primary

English | [简体中文](README.md)

`primary` is an open-source proxy/VPN subscription manager: it imports subscriptions, compiles them to a [sing-box](https://github.com/SagerNet/sing-box) configuration and manages the sing-box process. "primary" is only a code name; the product name is still to be decided.

> Status: **CLI phase** (subscription formats, core download, system proxy and TUN are in). The desktop app lives in [apps/desktop](apps/desktop); mobile apps come later; see [docs/architecture.md](docs/architecture.md) (Chinese).

## Features

- Import and update subscriptions from an `http(s)` URL or a local file
  - base64 / plain URI lists: `ss://` (SIP002 and legacy), `vmess://`, `vless://` (incl. REALITY), `trojan://`, `hysteria2://` (`hy2://`)
  - Clash / mihomo YAML (`proxies` only; `proxy-groups` and `rules` are reported as warnings, not converted)
  - sing-box JSON (proxy outbounds are extracted) and SIP008 (Shadowsocks)
  - The project's own `primary.subscription` v1 format ([description](docs/subscription-format.md) (Chinese), [JSON Schema](spec/subscription.v1.schema.json)); any subscription can be converted with `primary export --format primary`
  - Reads `Subscription-Userinfo`, `Profile-Update-Interval`, `Content-Disposition` headers; supports `ETag`; a failed update keeps the last good subscription
- Compiles to a sing-box config: local HTTP+SOCKS (`mixed`) inbound, automatic latency test (`urltest`) plus manual `selector`, private networks go direct
- Manages sing-box: foreground run, background start/stop/restart, status, logs, live node switching
- Desktop app (`apps/desktop`): downloads and verifies the core on first run, system proxy / TUN switches, a tray icon with connect / disconnect, scheduled subscription updates. Installers come from the [Releases](../../releases) page or the `Release` workflow artifacts (not code signed yet)
- `primary settings` shows or changes the traffic mode and the subscription update interval (shared by the CLI and the desktop app)
- `primary core install` downloads sing-box from the official release and installs it into the data directory only after its **SHA-256 matches** (it refuses on mismatch or when no checksum is available)
- Three ways to capture traffic: local proxy only (default), `--system-proxy` (sets the OS proxy, restored on stop; GNOME-based Linux / macOS / Windows), or `--tun` (system-wide TUN, needs administrator privileges)
- Everything is converted locally, **no telemetry**; logs and errors never contain the token in a subscription URL

## Install and use

Requires Go 1.22+ and sing-box **1.12 or newer**: run `primary core install` for a verified download, or point to your own with `--core`, `PRIMARY_SINGBOX`, `<data dir>/bin/` or `PATH`.

```bash
go install github.com/Rayoung567/primary/cmd/primary@latest
# or from a checkout: go build -o primary ./cmd/primary

primary core install            # download and verify sing-box
primary import work "https://example.com/sub?token=..."   # format is auto-detected
primary list                    # profiles; `primary list work` shows its nodes
primary select 3                # by number, name, substring, or `auto`
primary start                   # background; local proxy defaults to 127.0.0.1:7890
primary start --system-proxy    # also set the OS proxy (restored by stop)
sudo primary --home ~/.config/primary start --tun   # system-wide TUN mode
primary status
primary update --via-proxy      # refresh through the running proxy
primary restart                 # apply the update
primary stop
```

If the core dies (killed, crashed) while the system proxy is on, the proxy is restored automatically; `status` reports "the core exited unexpectedly", and `status --repair` or `stop` restores it if anything was left behind.

More commands: `run` (foreground), `export` (print the sing-box config, or `--format primary`), `sysproxy on|off`, `core info`, `use`, `remove`, `logs`, `version`. `list` and `status` accept `--json`.

Data directory: `primary/` under the user config dir (Linux: `~/.config/primary`); override with `--home` or `PRIMARY_HOME`. Profile files are written with mode `0600` because they contain access tokens and node credentials.

## Development

```bash
go vet ./... && go test ./...
# validate generated configs with a real sing-box:
PRIMARY_SINGBOX=/path/to/sing-box go test -tags integration ./core/compile
# refresh golden files:
go test ./core/compile -update
```

All test fixtures are synthetic (`example.com`, made-up UUIDs); no real nodes are included.

## License and compliance

Released under [GPL-3.0](LICENSE). `primary` runs sing-box (GPL-3.0 with a name-use clause) as a separate child process and does not embed its code; the product name will not contain "sing-box". Third-party dependencies are listed in [THIRD_PARTY.md](THIRD_PARTY.md).

Distributing or using tools like this may be restricted in some jurisdictions. Make sure you comply with local law.
