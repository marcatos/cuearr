//go:build unix

package main

import "golang.org/x/sys/unix"

// pathAccess asks the kernel whether this process may read and write dir,
// without creating anything (access(2) with the real uid/gid).
func pathAccess(dir string) (readable, writable *bool) {
	r := unix.Access(dir, unix.R_OK|unix.X_OK) == nil
	w := unix.Access(dir, unix.W_OK|unix.X_OK) == nil
	return &r, &w
}
