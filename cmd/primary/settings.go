package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Rayoung567/primary/core/storage"
)

func (a *app) settingsCmd() *cobra.Command {
	var asJSON bool
	var mode string
	var hours int
	var closeToTray bool
	cmd := &cobra.Command{
		Use:   "settings",
		Short: "Show or change preferences (traffic mode, scheduled updates)",
		Long: `Show the preferences shared by the CLI and the desktop app, or change them
with flags. The mode only matters to front ends that connect "with the saved
settings" (the desktop app); "start" still takes explicit --tun / --system-proxy.

  --mode proxy|system|tun   local proxy only, system proxy, or TUN
  --auto-update-hours N     refresh subscriptions every N hours (0 = off)
  --close-to-tray=BOOL      desktop app: keep running in the tray when closed`,
		Example: "  primary settings --json\n  primary settings --mode system --auto-update-hours 6",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cur, err := a.svc.Store.LoadSettings()
			if err != nil {
				return err
			}
			changed := false
			if cmd.Flags().Changed("mode") {
				cur.Mode, changed = mode, true
			}
			if cmd.Flags().Changed("auto-update-hours") {
				cur.AutoUpdateHours, changed = hours, true
			}
			if cmd.Flags().Changed("close-to-tray") {
				cur.CloseToTray, changed = closeToTray, true
			}
			if changed {
				if err := a.svc.Store.SaveSettings(cur); err != nil {
					return err
				}
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return printJSON(out, struct {
					storage.Settings
					Home string `json:"home"`
				}{*cur, a.svc.Store.Dir})
			}
			fmt.Fprintf(out, "mode: %s\nauto-update-hours: %d\nclose-to-tray: %t\ndata directory: %s\n", cur.Mode, cur.AutoUpdateHours, cur.CloseToTray, a.svc.Store.Dir)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output")
	cmd.Flags().StringVar(&mode, "mode", "", "traffic mode: proxy | system | tun")
	cmd.Flags().IntVar(&hours, "auto-update-hours", 0, "subscription refresh interval in hours (0 = off)")
	cmd.Flags().BoolVar(&closeToTray, "close-to-tray", true, "desktop app: keep running in the tray when the window is closed")
	return cmd
}
