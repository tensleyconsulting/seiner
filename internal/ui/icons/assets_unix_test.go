//go:build unix

package icons

import (
	"bytes"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/tensleyconsulting/seiner/internal/model"
)

func TestCustomIconsRejectsFIFO(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fifo := filepath.Join(dir, string(model.ServiceGKE)+".svg")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}

	got, builtin := loadPNGs(dir), loadPNGs("")
	if !bytes.Equal(got[model.ServiceGKE], builtin[model.ServiceGKE]) {
		t.Error("gke FIFO should be rejected and fall back to built-in icon")
	}
}
