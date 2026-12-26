package plancritic

import "github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"

// autoStartEnv switches the critic's automatic start at the first close of the
// wizard's plan stage (AD-10). "Run again" works either way.
const autoStartEnv = "SWARMERY_PLANNING_CRITIC"

// AutoStartEnabled reports whether SWARMERY_PLANNING_CRITIC is on, through the
// settings resolver (stored → env → the registry default, on). Read per closed
// plan stage, so a change applies without a restart.
func AutoStartEnabled() bool {
	return settings.Bool(autoStartEnv)
}
