//go:build !windows

package ui

import (
	"fmt"

	"mio9/vrc-screenshot-sync/internal/config"
)

// Run is a no-op stub outside Windows (the app is Windows-only).
func Run(cfg config.Config, startupErr error) error {
	return fmt.Errorf("UI mode is only available on Windows (use flags or a config file, e.g. --sync)")
}
