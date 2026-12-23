package main

import (
	"os"
	"runtime"
	"strconv"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/api"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/installer"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/notchctl"
)

// attachNotch lets Settings switch the notch companion, which is macOS-only.
func attachNotch() {
	home, err := os.UserHomeDir()
	if err != nil || runtime.GOOS != "darwin" {
		return
	}
	api.AttachNotch(&notchctl.Controller{Home: home, UID: strconv.Itoa(os.Getuid()), Run: installer.ExecRunner{}})
}
