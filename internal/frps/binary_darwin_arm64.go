//go:build darwin && arm64

package frps

import _ "embed"

//go:embed frps_darwin_arm64
var binary []byte