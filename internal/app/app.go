package app

import (
	"mio9/vrc-photo-sync/internal/config"
)

// Run dispatches to watch or one-shot sync.
func Run(cfg config.Config) error {
	if cfg.Sync {
		return Sync(cfg)
	}
	return Watch(cfg)
}
