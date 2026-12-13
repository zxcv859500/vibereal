package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"

	"vibereal.studio/editor/internal/enginechild"
)

//go:embed web
var resources embed.FS

func main() {
	files, err := fs.Sub(resources, "web")
	if err == nil && len(os.Args) == 2 {
		switch os.Args[1] {
		case "--engine-child":
			err = enginechild.Run(files, os.Stdin, os.Stdout)
		case "--engine-job":
			err = enginechild.JobWithProgress(files, os.Stdin, os.Stdout, os.Stderr)
		default:
			applicationMain(files)
			return
		}
	} else if err == nil {
		applicationMain(files)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
