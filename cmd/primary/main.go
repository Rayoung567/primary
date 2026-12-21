// Command primary is the command line front end of the primary VPN tool: it
// manages proxy subscriptions and runs sing-box with a generated config.
package main

import (
	"fmt"
	"os"
)

func main() {
	watchCore = true
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
