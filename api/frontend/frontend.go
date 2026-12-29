package frontend

import (
	"embed"
	"io/fs"
)

// webdist contains the compiled React app produced by `npm run build` in ../web.
// It is populated by the build (goreleaser before.hook / CI) via
// `cp -r ../web/build webdist` before `go build`, because embed patterns
// cannot reference files outside the package directory or traverse symlinks.
//
//go:embed all:webdist
var webdist embed.FS

// Dist returns the embedded frontend root.
func Dist() fs.FS {
	sub, err := fs.Sub(webdist, "webdist")
	if err != nil {
		panic(err)
	}
	return sub
}
