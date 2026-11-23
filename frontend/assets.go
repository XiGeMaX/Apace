package frontend

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var assets embed.FS

func Dist() fs.FS {
	dist, err := fs.Sub(assets, "dist")
	if err != nil {
		panic("frontend: embedded dist is unavailable")
	}
	return dist
}
