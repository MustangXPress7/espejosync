//go:build linux && arm64

package frps

import _ "embed"

//go:embed frps_linux_arm64
var binary []byte