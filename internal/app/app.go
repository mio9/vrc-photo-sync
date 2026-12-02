package app

import (
	"mio9/vrc-screenshot-sync/internal/config"
)

// Run dispatches to the watch or the one-shot sync mode.
func Run(cfg config.Config) error {
	if cfg.Sync {
		return Sync(cfg)
	}
	return Watch(cfg)
}
