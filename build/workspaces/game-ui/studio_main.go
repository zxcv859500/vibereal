//go:build !gameplayer

package main

import (
	"io/fs"

	studioapp "vibereal.studio/editor/internal/studio"
)

func applicationMain(files fs.FS) { studioapp.Main(files) }
