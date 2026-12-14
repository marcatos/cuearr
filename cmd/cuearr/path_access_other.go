//go:build !unix

package main

import (
	"errors"
	"io"
	"os"
)

// pathAccess reports readability by listing dir. Writability cannot be known
// on this platform without writing, so it is left unknown (null).
func pathAccess(dir string) (readable, writable *bool) {
	r := false
	if f, err := os.Open(dir); err == nil {
		_, err = f.Readdirnames(1)
		r = err == nil || errors.Is(err, io.EOF)
		f.Close()
	}
	return &r, nil
}
