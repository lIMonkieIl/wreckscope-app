package app

import (
	"wreckscope/internal/loadingart"
)

// BetweenRaceLoadingAssets returns savegame + optional game-art images for
// between-race cycle slides. Game art comes from %AppData%\WreckScope\loading-art
// (fresh datamine cache) — never the stale Desktop assets-extracted dump.
func (a *App) BetweenRaceLoadingAssets() (loadingart.Bundle, error) {
	path := a.savedTelemetryPath()
	if path == "" {
		resolved, err := a.resolveTelemetryPath()
		if err == nil {
			path = resolved
		}
	}
	return loadingart.LoadBundle(path)
}
