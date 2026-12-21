package main

import (
	"fmt"
	"time"

	"github.com/Rayoung567/primary/core/ir"
)

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// formatUsage renders traffic and expiry metadata, or "" when there is none.
func formatUsage(m ir.Meta) string {
	var s string
	if used := m.Upload + m.Download; m.Total > 0 {
		s = fmt.Sprintf("%s / %s used", formatBytes(used), formatBytes(m.Total))
	} else if used > 0 {
		s = fmt.Sprintf("%s used", formatBytes(used))
	}
	if t, ok := m.ExpireTime(); ok {
		if s != "" {
			s += ", "
		}
		s += "expires " + t.Format("2006-01-02")
	}
	return s
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04")
}
