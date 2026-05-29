package web

import (
	"io/fs"

	streamflix "github.com/streamflix/backend"
)

// FrontendFS is the embedded frontend root (contains templates/ and static/).
var FrontendFS = streamflix.FrontendFS

// StaticSub returns a sub-FS rooted at frontend/static so an http.FileServer
// can be mounted directly without prefix gymnastics.
func StaticSub() fs.FS {
	sub, err := fs.Sub(FrontendFS, "frontend/static")
	if err != nil {
		// embed FS is known at compile time; this cannot happen at runtime.
		panic(err)
	}
	return sub
}
