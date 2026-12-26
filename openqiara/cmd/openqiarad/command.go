package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// A vendor's command that never answers must not hold what comes after it:
// the MCU's watchdog, not fed, restarts the camera every 5 minutes.
var (
	commandTimeout = 10 * time.Second
	commandWait    = 2 * time.Second // for a child that keeps the output open once the command is killed
)

// upstart runs the vendor's service manager.
func upstart(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "fbxupstartctl", args...)
	cmd.WaitDelay = commandWait
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("fbxupstartctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
