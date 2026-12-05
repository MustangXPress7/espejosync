//go:build linux && amd64

package frps

import _ "embed"

//go:embed frps_linux_amd64
var binary []byte