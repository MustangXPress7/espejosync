//go:build windows

package frps

import _ "embed"

//go:embed frps.exe
var binary []byte