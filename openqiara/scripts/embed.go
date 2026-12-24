// Package scripts embeds camera_boot.sh in the daemon (OpenQIARA Claude): a
// signed update replaces the binary only, see internal/bootsh.
package scripts

import _ "embed"

// CameraBoot is the boot.sh of this version.
//
//go:embed camera_boot.sh
var CameraBoot []byte
