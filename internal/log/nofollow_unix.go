//go:build unix

package log

import (
	"os"
	"syscall"
)

const openNoFollow = syscall.O_NOFOLLOW

func tightenPerms(f *os.File, fi os.FileInfo) error {
	if fi.Mode().Perm()&0o077 != 0 {
		return f.Chmod(0o600)
	}
	return nil
}
