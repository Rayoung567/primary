package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/Rayoung567/primary/core/adapters"
	"github.com/Rayoung567/primary/core/fetch"
	"github.com/Rayoung567/primary/core/service"
)

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func printWarnings(w io.Writer, warnings []string) {
	for _, msg := range warnings {
		fmt.Fprintln(w, "warning:", msg)
	}
}

func (a *app) importCmd() *cobra.Command {
	var opts service.ImportOptions
	cmd := &cobra.Command{
		Use:   "import <name> <url|file>",
		Short: "Import a subscription from a URL or a local file",
		Long: `Fetch and parse a subscription and store it as profile <name>. The format
(base64 URI list, Clash/mihomo YAML, sing-box JSON, SIP008 or primary's own format) is detected automatically; use --format
to force one. The first imported profile becomes the active profile.`,
		Example: "  primary import work https://example.com/sub?token=...\n  primary import local ./nodes.txt",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := a.svc.Import(cmd.Context(), args[0], args[1], opts)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			printWarnings(cmd.ErrOrStderr(), p.Subscription.Warnings)
			fmt.Fprintf(out, "imported %q: %d nodes (%s)\n", p.Name, len(p.Subscription.Nodes), p.Subscription.Format)
			if u := formatUsage(p.Subscription.Meta); u != "" {
				fmt.Fprintln(out, u)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.UserAgent, "user-agent", "", "User-Agent for fetching (providers may serve different formats per UA)")
	cmd.Flags().StringVar(&opts.Format, "format", "", "force a format: "+strings.Join(adapters.Names(), " | ")+" (default: auto-detect)")
	return cmd
}

func (a *app) updateCmd() *cobra.Command {
	var opts service.UpdateOptions
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "update [name...]",
		Short: "Re-fetch subscriptions (all profiles by default)",
		Long: `Re-fetch subscriptions. A failed update keeps the last good version.
A running core must be restarted to pick up changes.

With --if-older only profiles that were not checked within that time are
fetched, which is what scheduled updates use. With --json the outcome of every
profile is printed and the exit status is 0 even when some updates failed.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			results, err := a.svc.Update(cmd.Context(), args, opts)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				type row struct {
					Name    string `json:"name"`
					Changed bool   `json:"changed"`
					Skipped bool   `json:"skipped"`
					Nodes   int    `json:"nodes"`
					Error   string `json:"error,omitempty"`
				}
				rows := []row{}
				for _, r := range results {
					x := row{Name: r.Name, Changed: r.Changed, Skipped: r.Skipped, Nodes: r.Nodes}
					if r.Err != nil {
						x.Error = r.Err.Error()
					}
					rows = append(rows, x)
				}
				return printJSON(out, rows)
			}
			failed := 0
			for _, r := range results {
				switch {
				case r.Fresh:
					fmt.Fprintf(out, "%s: checked recently, skipped\n", r.Name)
				case r.Skipped:
					fmt.Fprintf(out, "%s: skipped (imported from a file, no URL)\n", r.Name)
				case r.Err != nil:
					failed++
					fmt.Fprintf(cmd.ErrOrStderr(), "%s: update failed, keeping previous version (%d nodes): %v\n", r.Name, r.Nodes, r.Err)
				case r.Changed:
					fmt.Fprintf(out, "%s: updated, %d nodes\n", r.Name, r.Nodes)
				default:
					fmt.Fprintf(out, "%s: not modified, %d nodes\n", r.Name, r.Nodes)
				}
			}
			if failed > 0 {
				return fmt.Errorf("%d of %d updates failed", failed, len(results))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&opts.ViaProxy, "via-proxy", false, "fetch through the running core's local proxy")
	cmd.Flags().DurationVar(&opts.MinAge, "if-older", 0, "only fetch profiles not checked within this time, e.g. 12h")
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func (a *app) listCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list [profile]",
		Short: "List profiles, or the nodes of a profile",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			if len(args) == 1 {
				return a.listNodes(cmd, args[0], asJSON)
			}
			profiles, err := a.svc.Store.ListProfiles()
			if err != nil {
				return err
			}
			st, err := a.svc.Store.LoadState()
			if err != nil {
				return err
			}
			if asJSON {
				type row struct {
					Name      string `json:"name"`
					Active    bool   `json:"active"`
					Nodes     int    `json:"nodes"`
					Format    string `json:"format"`
					Source    string `json:"source,omitempty"`
					UpdatedAt string `json:"updated_at"`
					LastError string `json:"last_error,omitempty"`
				}
				rows := []row{}
				for _, p := range profiles {
					src := ""
					if p.URL != "" {
						src = fetch.RedactURL(p.URL)
					}
					rows = append(rows, row{p.Name, p.Name == st.Active, len(p.Subscription.Nodes), p.Subscription.Format, src, p.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"), p.LastError})
				}
				return printJSON(out, rows)
			}
			if len(profiles) == 0 {
				fmt.Fprintln(out, "no profiles; import one with `primary import <name> <url>`")
				return nil
			}
			tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "\tNAME\tNODES\tFORMAT\tUPDATED\tUSAGE")
			for _, p := range profiles {
				mark := ""
				if p.Name == st.Active {
					mark = "*"
				}
				note := formatUsage(p.Subscription.Meta)
				if p.LastError != "" {
					note += " [last update failed]"
				}
				fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\t%s\n", mark, p.Name, len(p.Subscription.Nodes), p.Subscription.Format, formatTime(p.UpdatedAt), note)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	return cmd
}

func (a *app) listNodes(cmd *cobra.Command, profile string, asJSON bool) error {
	p, err := a.svc.Profile(profile)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if asJSON {
		type row struct {
			Index    int    `json:"index"`
			Name     string `json:"name"`
			Protocol string `json:"protocol"`
			Server   string `json:"server"`
			Port     int    `json:"port"`
			Selected bool   `json:"selected"`
		}
		rows := []row{}
		for i, n := range p.Subscription.Nodes {
			rows = append(rows, row{i + 1, n.Name, string(n.Protocol), n.Server, n.Port, n.Name == p.Selected})
		}
		return printJSON(out, rows)
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "\t#\tNAME\tPROTOCOL\tSERVER")
	auto := ""
	if p.Selected == "" || p.Selected == "auto" {
		auto = "*"
	}
	fmt.Fprintf(tw, "%s\t-\tauto (lowest latency)\t\t\n", auto)
	for i, n := range p.Subscription.Nodes {
		mark := ""
		if n.Name == p.Selected {
			mark = "*"
		}
		fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s:%d\n", mark, i+1, n.Name, n.Protocol, n.Server, n.Port)
	}
	return tw.Flush()
}

func (a *app) useCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "use <profile>",
		Short: "Make a profile the active one",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.svc.Use(args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "active profile: %s\n", args[0])
			return nil
		},
	}
}

func (a *app) removeCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "remove <profile>",
		Aliases: []string{"rm"},
		Short:   "Delete a profile",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.svc.Remove(args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed %s\n", args[0])
			return nil
		},
	}
}

func (a *app) selectCmd() *cobra.Command {
	var profile string
	cmd := &cobra.Command{
		Use:   "select [node]",
		Short: "Choose the node to use (name, number from `list`, substring, or \"auto\")",
		Long: `Choose the node used by the selector. Without an argument the nodes of the
profile are listed. If the core is running with this profile the switch takes
effect immediately, otherwise on the next start.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return a.listNodes(cmd, profile, false)
			}
			node, applied, err := a.svc.Select(cmd.Context(), profile, args[0])
			if err != nil {
				return err
			}
			if applied {
				fmt.Fprintf(cmd.OutOrStdout(), "selected %q (applied to the running core)\n", node)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "selected %q (takes effect on next start)\n", node)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&profile, "profile", "p", "", "profile (default: active)")
	return cmd
}

func addRunFlags(cmd *cobra.Command, o *service.RunOptions) {
	cmd.Flags().StringVarP(&o.Profile, "profile", "p", "", "profile (default: active)")
	cmd.Flags().StringVar(&o.Core, "core", "", "path to the sing-box binary (default: $PRIMARY_SINGBOX, <home>/bin, PATH)")
	cmd.Flags().StringVar(&o.ListenAddr, "listen", "", "local proxy listen address (default 127.0.0.1)")
	cmd.Flags().IntVar(&o.ListenPort, "port", 0, "local HTTP+SOCKS proxy port (default 7890)")
	cmd.Flags().IntVar(&o.ControllerPort, "controller-port", 0, "local controller API port (default 9090)")
	cmd.Flags().BoolVar(&o.Tun, "tun", false, "capture all system traffic with a TUN device (needs administrator privileges)")
	cmd.Flags().BoolVar(&o.SystemProxy, "system-proxy", false, "point the OS proxy settings at the local proxy while running (restored on stop)")
}

func (a *app) exportCmd() *cobra.Command {
	var o service.RunOptions
	var output, format string
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Print the profile as a sing-box configuration or in primary's own format",
		Long: `Print the profile as a sing-box configuration (default) or convert it to
primary's own subscription format (--format primary). Write to a file with -o.
The output contains node credentials.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			var data []byte
			switch format {
			case "singbox":
				out, _, err := a.svc.Compile(o)
				if err != nil {
					return err
				}
				data = out.Config
			case "primary":
				var err error
				if data, err = a.svc.ExportPrimary(o.Profile); err != nil {
					return err
				}
			default:
				return fmt.Errorf("unknown export format %q (want singbox or primary)", format)
			}
			if output == "" || output == "-" {
				_, err := cmd.OutOrStdout().Write(data)
				return err
			}
			return os.WriteFile(output, data, 0o600)
		},
	}
	addRunFlags(cmd, &o)
	cmd.Flags().StringVar(&format, "format", "singbox", "output format: singbox | primary")
	cmd.Flags().StringVarP(&output, "output", "o", "", "write to a file instead of stdout")
	return cmd
}

func describeStart(cmd *cobra.Command, prep *service.Prepared) {
	out := cmd.OutOrStdout()
	printWarnings(cmd.ErrOrStderr(), prep.Profile.Subscription.Warnings)
	printWarnings(cmd.ErrOrStderr(), prep.Warnings)
	fmt.Fprintf(out, "profile %q, sing-box %s\n", prep.Profile.Name, prep.CoreVersion)
	fmt.Fprintf(out, "HTTP/SOCKS proxy on %s:%d\n", prep.ListenAddr, prep.ListenPort)
	if prep.Tun {
		fmt.Fprintln(out, "TUN mode: all system traffic goes through the proxy")
	}
}

func (a *app) startCmd() *cobra.Command {
	var o service.RunOptions
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start sing-box in the background",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			prep, pid, err := a.svc.Start(cmd.Context(), o)
			if err != nil {
				return err
			}
			describeStart(cmd, prep)
			fmt.Fprintf(cmd.OutOrStdout(), "started (pid %d); logs: %s\n", pid, a.svc.Store.LogPath())
			return nil
		},
	}
	addRunFlags(cmd, &o)
	return cmd
}

func (a *app) runCmd() *cobra.Command {
	var o service.RunOptions
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run sing-box in the foreground (Ctrl-C to stop)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return a.svc.Run(ctx, o, func(p *service.Prepared) { describeStart(cmd, p) }, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	addRunFlags(cmd, &o)
	return cmd
}

func (a *app) stopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the background sing-box",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			stopped, err := a.svc.Stop()
			if err != nil {
				return err
			}
			if stopped {
				fmt.Fprintln(cmd.OutOrStdout(), "stopped")
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "not running")
			}
			return nil
		},
	}
}

func (a *app) restartCmd() *cobra.Command {
	var o service.RunOptions
	cmd := &cobra.Command{
		Use:   "restart",
		Short: "Restart the background sing-box (e.g. after `update`)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := a.svc.Stop(); err != nil {
				return err
			}
			prep, pid, err := a.svc.Start(cmd.Context(), o)
			if err != nil {
				return err
			}
			describeStart(cmd, prep)
			fmt.Fprintf(cmd.OutOrStdout(), "started (pid %d)\n", pid)
			return nil
		},
	}
	addRunFlags(cmd, &o)
	return cmd
}

func (a *app) statusCmd() *cobra.Command {
	var asJSON, repair bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show whether sing-box is running and which node is in use",
		Long: `Shows whether the background core is running.

If the core died while the system proxy was on, the proxy still points at the
dead core and the internet is broken; status says so. Add --repair (or run
"primary stop" / "primary sysproxy off") to put the original settings back.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel()
			var repairErr error
			if repair {
				_, repairErr = a.svc.Repair()
			}
			st, err := a.svc.Status(ctx)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				if err := printJSON(out, st); err != nil {
					return err
				}
				return repairErr
			}
			if st.Running {
				fmt.Fprintf(out, "running (pid %d), proxy %s:%d\n", st.PID, st.ListenAddr, st.ListenPort)
				switch {
				case st.Tun:
					fmt.Fprintln(out, "capture: TUN (all traffic)")
				case st.SystemProxy:
					fmt.Fprintln(out, "capture: system proxy")
				default:
					fmt.Fprintln(out, "capture: local proxy only (apps must be pointed at it)")
				}
			} else {
				fmt.Fprintln(out, "not running")
				describeExit(cmd, st)
			}
			if repairErr != nil {
				return repairErr
			}
			if st.Profile == "" {
				fmt.Fprintln(out, "no active profile")
				return nil
			}
			fmt.Fprintf(out, "profile: %s (%d nodes)\n", st.Profile, st.Nodes)
			sel := st.Selected
			if sel == "" {
				sel = "auto"
			}
			fmt.Fprintf(out, "selection: %s\n", sel)
			if st.Current != "" {
				fmt.Fprintf(out, "in use: %s\n", st.Current)
			}
			if st.Meta != nil {
				if u := formatUsage(*st.Meta); u != "" {
					fmt.Fprintf(out, "subscription: %s\n", u)
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().BoolVar(&repair, "repair", false, "restore the system proxy if a dead core left it switched on")
	return cmd
}

func describeExit(cmd *cobra.Command, st *service.Status) {
	out := cmd.OutOrStdout()
	if st.CoreExited != nil {
		fmt.Fprintf(out, "the core exited unexpectedly (noticed %s)\n", st.CoreExited.At.Local().Format("2006-01-02 15:04:05"))
	}
	switch {
	case st.StaleProxy:
		fmt.Fprintln(out, "WARNING: the system proxy still points at the dead core, so the internet is broken.")
		fmt.Fprintln(out, "Fix it with: primary status --repair   (or: primary sysproxy off / primary stop)")
	case st.CoreExited != nil && st.CoreExited.ProxyRestored:
		fmt.Fprintln(out, "the system proxy was restored to its original settings")
	}
}

func (a *app) superviseCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "supervise",
		Short:  "Watch the background core and restore the system proxy if it dies",
		Long:   "Started automatically by `start --system-proxy`; not meant to be run by hand.",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return a.svc.Supervise(ctx, service.SuperviseInterval)
		},
	}
}

func (a *app) logsCmd() *cobra.Command {
	var lines int
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Show the tail of the background sing-box log",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			text, err := a.svc.Logs(lines)
			if err != nil {
				return err
			}
			if text == "" {
				return errors.New("no log yet")
			}
			fmt.Fprintln(cmd.OutOrStdout(), text)
			return nil
		},
	}
	cmd.Flags().IntVarP(&lines, "lines", "n", 50, "number of lines")
	return cmd
}

func (a *app) coreCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "core",
		Short: "Manage the sing-box binary",
	}
	var version, sha string
	install := &cobra.Command{
		Use:   "install",
		Short: "Download sing-box into the data directory (SHA-256 verified)",
		Long: `Download the official sing-box release for this platform from GitHub and
install it into <home>/bin. The archive's SHA-256 is checked against the
digest published with the release; installation is refused on any mismatch or
when no checksum is available (pin one with --sha256).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := a.svc.InstallCore(cmd.Context(), version, sha)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "installed sing-box %s to %s\n(sha256 %s verified)\n", res.Version, res.Path, res.SHA256)
			return nil
		},
	}
	install.Flags().StringVar(&version, "version", "", "release to install, e.g. 1.12.12 (default: latest stable)")
	install.Flags().StringVar(&sha, "sha256", "", "expected SHA-256 of the release archive (overrides the published digest)")

	var explicit string
	var infoJSON bool
	info := &cobra.Command{
		Use:   "info",
		Short: "Show which sing-box is used and its version",
		Long: `Show which sing-box is used and its version. With --json a missing or
unusable core is reported as {"installed": false, "error": ...} instead of
failing, so front ends can offer to install it.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.svc.Core(cmd.Context(), explicit)
			if infoJSON {
				if err != nil {
					return printJSON(cmd.OutOrStdout(), map[string]any{"installed": false, "error": err.Error()})
				}
				return printJSON(cmd.OutOrStdout(), map[string]any{"installed": true, "path": c.Path, "version": c.Version})
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "sing-box %s\n%s\n", c.Version, c.Path)
			return nil
		},
	}
	info.Flags().StringVar(&explicit, "core", "", "path to the sing-box binary")
	info.Flags().BoolVar(&infoJSON, "json", false, "machine-readable output")
	cmd.AddCommand(install, info)
	return cmd
}

func (a *app) sysproxyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sysproxy",
		Short: "Point the OS proxy settings at the local proxy, or restore them",
		Long: `Manual control of the system proxy (normally use --system-proxy with start/run).
Supported: GNOME-based Linux desktops (gsettings), macOS (networksetup), Windows (registry).`,
	}
	on := &cobra.Command{
		Use:   "on",
		Short: "Enable the system proxy for the running core's local port",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := a.svc.Status(cmd.Context())
			if err != nil {
				return err
			}
			if !st.Running {
				return errors.New("the core is not running; start it first (or use `start --system-proxy`)")
			}
			if err := a.svc.EnableSystemProxy(st.ListenAddr, st.ListenPort); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "system proxy set to %s:%d\n", st.ListenAddr, st.ListenPort)
			return nil
		},
	}
	off := &cobra.Command{
		Use:   "off",
		Short: "Restore the previous system proxy settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			restored, err := a.svc.RestoreSystemProxy()
			if err != nil {
				return err
			}
			if restored {
				fmt.Fprintln(cmd.OutOrStdout(), "system proxy restored")
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "system proxy was not changed by primary")
			}
			return nil
		},
	}
	cmd.AddCommand(on, off)
	return cmd
}
