package main

import (
	"strings"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

// The serve-time kill switches main.go reads inline, one function each so a
// test can ask the site how it reads a stored value. Each keeps the parse it
// had before the settings registry, spelling for spelling: an env value reads
// exactly as it did, and the resolver stores a switch in the spelling its site
// reads (settings.switchText).

// plainFillEnabled: SWARMERY_PLAIN_FILL=off (exactly) disables the plan-doc
// "In plain words" filler.
func plainFillEnabled() bool {
	return settings.Getenv("SWARMERY_PLAIN_FILL") != "off"
}

// handoffEnabled: SWARMERY_HANDOFF=off (any case) disables continuation briefs.
func handoffEnabled() bool {
	return !strings.EqualFold(settings.Getenv("SWARMERY_HANDOFF"), "off")
}

// channelProbeEnabled: SWARMERY_CHANNEL_PROBE=0 disables the per-CLI-version
// config-channel probe.
func channelProbeEnabled() bool {
	return settings.Getenv("SWARMERY_CHANNEL_PROBE") != "0"
}

// stallEnabled: SWARMERY_STALL=0 disables the stalled-phase detector.
func stallEnabled() bool {
	return settings.Getenv("SWARMERY_STALL") != "0"
}
