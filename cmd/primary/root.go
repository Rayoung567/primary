package main

import (
	"github.com/spf13/cobra"

	"github.com/Rayoung567/primary/core/service"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// watchCore makes `start --system-proxy` launch the background watcher that
// restores the system proxy if the core dies. main turns it on; tests leave
// it off because their executable is not primary.
var watchCore bool

type app struct {
	home string
	svc  *service.Service
}

func newRootCmd() *cobra.Command {
	a := &app{}
	root := &cobra.Command{
		Use:   "primary",
		Short: "Manage proxy subscriptions and run sing-box",
		Long: `primary imports proxy subscriptions (base64 URI lists, Clash/mihomo YAML,
sing-box JSON, SIP008, primary's own format),
converts them to a sing-box configuration and runs sing-box with it.

Data lives in the user config directory (override with --home or PRIMARY_HOME).
sing-box (>= 1.12) is needed: "primary core install" downloads a verified copy,
or point to your own with --core or PRIMARY_SINGBOX.`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Name() == "version" || cmd.Name() == "help" || cmd.Name() == "completion" {
				return nil
			}
			svc, err := service.New(a.home)
			if err != nil {
				return err
			}
			if watchCore {
				svc.SpawnSupervisor = svc.SpawnSupervisorProcess
			}
			a.svc = svc
			return nil
		},
	}
	root.PersistentFlags().StringVar(&a.home, "home", "", "data directory (default: $PRIMARY_HOME or the user config dir)")
	root.AddCommand(
		a.importCmd(), a.updateCmd(), a.listCmd(), a.useCmd(), a.removeCmd(), a.selectCmd(),
		a.exportCmd(), a.coreCmd(), a.settingsCmd(), a.sysproxyCmd(), a.startCmd(), a.runCmd(), a.stopCmd(), a.restartCmd(), a.statusCmd(), a.superviseCmd(), a.logsCmd(),
		versionCmd(),
	)
	return root
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the primary version",
		Run: func(cmd *cobra.Command, args []string) {
			cmd.Println("primary", version)
		},
	}
}
