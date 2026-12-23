// Package notchctl switches the notch companion (tools/notch) on and off: the
// macOS LaunchAgent `make install` in tools/notch registers.
//
// Off is launchd's own per-user "disabled" override plus a bootout, so the
// choice is kept by launchd, survives a login, and needs no setting of ours.
// The app and its plist stay installed. A notch opened by hand from a release
// zip has no LaunchAgent and is not controlled here.
package notchctl

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/installer"
)

// Label is the LaunchAgent label tools/notch/Makefile registers.
const Label = "com.swarmery.notch"

// ErrNotInstalled means this machine has no notch LaunchAgent to switch.
var ErrNotInstalled = errors.New("the notch companion is not installed on this machine")

// launchd's bootout is asynchronous: until the old job has left the domain a
// bootstrap fails with exit 5. The notch exits at once on SIGTERM, launchd
// kills it after 5 s at the latest.
const (
	attempts = 35
	delay    = 200 * time.Millisecond
)

// disabledRe matches the label's line in `launchctl print-disabled`: "disabled"
// today, "true" on older macOS.
var disabledRe = regexp.MustCompile(`"` + regexp.QuoteMeta(Label) + `"\s*=>\s*(disabled|true)\b`)

// Status is what launchd says about the notch.
type Status struct {
	Installed bool
	Enabled   bool // it starts at login; false after Set(false)
	Running   bool // false while enabled when the operator chose Quit in its menu
}

// Controller drives launchctl for one user.
type Controller struct {
	Home  string
	UID   string
	Run   installer.Runner
	Sleep func(time.Duration) // nil → time.Sleep

	mu sync.Mutex // one switch at a time
}

func (c *Controller) plist() string {
	return filepath.Join(c.Home, "Library", "LaunchAgents", Label+".plist")
}
func (c *Controller) domain() string { return "gui/" + c.UID }
func (c *Controller) target() string { return c.domain() + "/" + Label }

func (c *Controller) installed() bool {
	_, err := os.Stat(c.plist())
	return err == nil
}

func (c *Controller) registered() bool {
	_, err := c.Run.Run("launchctl", "print", c.target())
	return err == nil
}

func (c *Controller) sleep() {
	if c.Sleep != nil {
		c.Sleep(delay)
		return
	}
	time.Sleep(delay)
}

func (c *Controller) launchctl(args ...string) error {
	out, err := c.Run.Run("launchctl", args...)
	if err != nil {
		return fmt.Errorf("launchctl %s: %w: %s", args[0], err, strings.TrimSpace(out))
	}
	return nil
}

// Status reads the current state.
func (c *Controller) Status() (Status, error) {
	if !c.installed() {
		return Status{}, nil
	}
	out, err := c.Run.Run("launchctl", "print-disabled", c.domain())
	if err != nil {
		return Status{}, fmt.Errorf("launchctl print-disabled: %w: %s", err, strings.TrimSpace(out))
	}
	st := Status{Installed: true, Enabled: !disabledRe.MatchString(out)}
	if out, err := c.Run.Run("launchctl", "print", c.target()); err == nil {
		st.Running = strings.Contains(out, "state = running")
	}
	return st, nil
}

// Set starts the notch now and at every login, or stops it until it is switched
// on again. Repeating the same call is harmless.
func (c *Controller) Set(on bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.installed() {
		return ErrNotInstalled
	}
	if on {
		return c.start()
	}
	return c.stop()
}

func (c *Controller) start() error {
	// enable first: launchd refuses to bootstrap a disabled service.
	if err := c.launchctl("enable", c.target()); err != nil {
		return err
	}
	if c.registered() {
		return c.launchctl("kickstart", c.target())
	}
	var err error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			c.sleep()
		}
		if err = c.launchctl("bootstrap", c.domain(), c.plist()); err == nil {
			return nil
		}
	}
	return err
}

func (c *Controller) stop() error {
	if err := c.launchctl("disable", c.target()); err != nil {
		return err
	}
	if !c.registered() {
		return nil
	}
	// bootout may report "in progress" and still succeed: what counts is
	// whether the job leaves the domain.
	err := c.launchctl("bootout", c.target())
	for i := 0; i < attempts; i++ {
		if !c.registered() {
			return nil
		}
		c.sleep()
	}
	if err == nil {
		err = errors.New("launchctl bootout: the notch is still registered")
	}
	return err
}
