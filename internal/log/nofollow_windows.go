//go:build windows

package log

import "os"

const openNoFollow = 0

func tightenPerms(*os.File, os.FileInfo) error { return nil }
