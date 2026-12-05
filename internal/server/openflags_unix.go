//go:build !windows
// +build !windows

package server

import "golang.org/x/sys/unix"

const openNoFollow = unix.O_NOFOLLOW
