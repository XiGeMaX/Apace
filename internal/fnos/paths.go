//go:build fnos

package fnos

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// GatewayPrefix is the stable fnOS unified gateway mount point.
const GatewayPrefix = "/app/apace"

type Paths struct {
	AppDest string
	PkgEtc  string
	PkgVar  string
	PkgTmp  string
	PkgHome string
}

func LoadPaths() (Paths, error) {
	paths := Paths{
		AppDest: os.Getenv("TRIM_APPDEST"),
		PkgEtc:  os.Getenv("TRIM_PKGETC"),
		PkgVar:  os.Getenv("TRIM_PKGVAR"),
		PkgTmp:  os.Getenv("TRIM_PKGTMP"),
		PkgHome: os.Getenv("TRIM_PKGHOME"),
	}
	for name, value := range map[string]*string{
		"TRIM_APPDEST": &paths.AppDest,
		"TRIM_PKGETC":  &paths.PkgEtc,
		"TRIM_PKGVAR":  &paths.PkgVar,
		"TRIM_PKGTMP":  &paths.PkgTmp,
		"TRIM_PKGHOME": &paths.PkgHome,
	} {
		cleaned, err := cleanRuntimePath(*value)
		if err != nil {
			return Paths{}, fmt.Errorf("%s %w", name, err)
		}
		*value = cleaned
	}
	return paths, nil
}

func cleanRuntimePath(value string) (string, error) {
	if value == "" || strings.IndexByte(value, 0) >= 0 || !filepath.IsAbs(value) {
		return "", errors.New("must be an absolute runtime path")
	}
	withoutTrailingSeparators := strings.TrimRight(value, string(filepath.Separator))
	if withoutTrailingSeparators == "" {
		return "", errors.New("must not target the filesystem root")
	}
	cleaned := filepath.Clean(value)
	if cleaned != withoutTrailingSeparators {
		return "", errors.New("must not contain relative path components")
	}
	return cleaned, nil
}

func (p Paths) SocketPath() string {
	return filepath.Join(p.AppDest, "app.sock")
}

func (p Paths) DataDirectory() string {
	return filepath.Join(p.PkgHome, "data")
}

func (p Paths) LogPath() string {
	return filepath.Join(p.PkgVar, "apace.log")
}

func (p Paths) PIDPath() string {
	return filepath.Join(p.PkgVar, "apace.pid")
}
