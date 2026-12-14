package fs

// FreeSpace returns the bytes available to an unprivileged user on the
// filesystem holding path. It is unsupported (error) on some platforms.
func FreeSpace(path string) (uint64, error) {
	return freeSpace(path)
}
