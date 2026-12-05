//go:build darwin && amd64

package frps

import _ "embed"

//go:embed frps_darwin_amd64
var binary []byte