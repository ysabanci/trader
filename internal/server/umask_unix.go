//go:build unix

package server

import "syscall"

// umask0077 tightens the process umask while the admin socket is created, so
// there is no moment between Listen and Chmod when it is reachable by others.
func umask0077() int { return syscall.Umask(0o077) }

func restoreUmask(old int) { syscall.Umask(old) }
