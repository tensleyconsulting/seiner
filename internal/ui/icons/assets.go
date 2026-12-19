package icons

import (
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/tensleyconsulting/seiner/internal/model"
)

//go:embed assets/*.svg
var iconFS embed.FS

const (
	// maxIconFile caps a custom PNG icon file. Icons are a few kilobytes; this
	// keeps a stray large file from stalling startup.
	maxIconFile = 4 << 20
	// maxSVGFile applies a tighter cap to custom SVG files to bound XML/path
	// parsing and rasterization work.
	maxSVGFile = 512 << 10
)

var (
	builtinPNGs = sync.OnceValue(func() map[model.ServiceType][]byte {
		names := Names()
		out := make(map[model.ServiceType][]byte, len(names))
		for _, name := range names {
			if png := rasterEmbedded(name, rasterSize); png != nil {
				out[name] = png
			}
		}
		return out
	})
	builtinSplashLogo = sync.OnceValue(func() []byte {
		return rasterEmbedded(Logo, logoRasterSize)
	})
)

// Names lists every icon by the name its file uses: each service type with
// built-in artwork, plus Logo. A custom icon directory overrides a name with
// <name>.svg or <name>.png.
func Names() []model.ServiceType {
	entries, err := fs.ReadDir(iconFS, "assets")
	if err != nil {
		return nil
	}
	var out []model.ServiceType
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".svg"); ok && !e.IsDir() {
			out = append(out, model.ServiceType(name))
		}
	}
	slices.Sort(out)
	return out
}

// loadPNGs rasterizes every icon at rasterSize. Files in dir replace the
// built-in artwork; dir may be "".
func loadPNGs(dir string) map[model.ServiceType][]byte {
	if dir == "" {
		return maps.Clone(builtinPNGs())
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		slog.Warn("custom icons directory unavailable; using built-in icons", "dir", dir, "err", err)
		return maps.Clone(builtinPNGs())
	}
	defer root.Close()

	out := make(map[model.ServiceType][]byte)
	custom := 0
	for _, name := range Names() {
		png, fromDir := loadIconRoot(root, dir, name, rasterSize)
		if png == nil {
			continue
		}
		out[name] = png
		if fromDir {
			custom++
		}
	}
	slog.Info("custom icons loaded", "dir", dir, "count", custom, "of", len(out))
	return out
}

// loadIcon returns name as a PNG with its long side size: from dir/<name>.svg or
// dir/<name>.png when present and usable, else from the built-in artwork.
// fromDir reports which. A custom file that cannot be used is logged and
// skipped. It returns nil when neither source has the icon. Service icons are
// square; Logo keeps its own shape, which is wider than tall.
func loadIcon(dir string, name model.ServiceType, size int) (png []byte, fromDir bool) {
	if dir != "" {
		root, err := os.OpenRoot(dir)
		if err != nil {
			slog.Warn("custom icons directory unavailable; using built-in icon", "dir", dir, "err", err)
		} else {
			defer root.Close()
			return loadIconRoot(root, dir, name, size)
		}
	}
	return loadPNG(name, size), false
}

func loadIconRoot(root *os.Root, dir string, name model.ServiceType, size int) (png []byte, fromDir bool) {
	if png := loadCustomFromRoot(root, dir, name, size); png != nil {
		return png, true
	}
	return loadPNG(name, size), false
}

func loadCustomFromRoot(root *os.Root, dir string, name model.ServiceType, size int) []byte {
	if root == nil {
		return nil
	}
	for _, ext := range []string{".svg", ".png"} {
		filename := string(name) + ext
		limit := int64(maxIconFile)
		if ext == ".svg" {
			limit = maxSVGFile
		}
		data, err := readIconFile(root, filename, limit)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil {
			if ext == ".svg" {
				data, err = rasterSVG(data, size)
			} else {
				data, err = scalePNG(data, size, name != Logo)
			}
		}
		if err != nil {
			slog.Warn("custom icon unusable; using the built-in icon", "file", filepath.Join(dir, filename), "err", err)
			return nil
		}
		return data
	}
	return nil
}

func readIconFile(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|nonBlockFlag, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	if info.Size() > limit {
		return nil, fmt.Errorf("%d bytes is over the %d byte limit", info.Size(), limit)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds the %d byte limit", limit)
	}
	return data, nil
}

// loadPNG rasterizes one embedded asset at size, or returns nil.
func loadPNG(service model.ServiceType, size int) []byte {
	if size == rasterSize {
		if png, ok := builtinPNGs()[service]; ok {
			return png
		}
	}
	if service == Logo && size == logoRasterSize {
		return builtinSplashLogo()
	}
	return rasterEmbedded(service, size)
}

func rasterEmbedded(service model.ServiceType, size int) []byte {
	name := string(service) + ".svg"
	svg, err := iconFS.ReadFile("assets/" + name)
	if err != nil {
		slog.Warn("icon svg read failed", "file", name, "err", err)
		return nil
	}
	png, err := rasterSVG(svg, size)
	if err != nil {
		slog.Warn("icon svg raster failed", "file", name, "err", err)
		return nil
	}
	return png
}
