package studioapp

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"
)

type instance struct {
	URL string `json:"url"`
}

func run(files fs.FS, serve bool, dataDir string, port int, desktopPipe, smoke bool) error {
	if dataDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		dataDir = filepath.Join(base, "Vibereal Studio")
	}
	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dataDir, "instance.lock"), os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if !tryLock(lock) {
		return errors.New("같은 프로젝트 폴더를 사용하는 Vibereal Studio가 이미 실행 중입니다.")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if !serve {
		a, err := newStudio("", dataDir, files)
		if err != nil {
			return err
		}
		defer a.hostEngine.Close()
		defer a.closeJobs()
		if desktopPipe {
			return a.desktop(ctx, os.Stdin, os.Stdout)
		}
		return a.launchNative(ctx, smoke)
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	defer ln.Close()
	a, err := newStudio(ln.Addr().String(), dataDir, files)
	if err != nil {
		return err
	}
	defer a.hostEngine.Close()
	defer a.closeJobs()
	infoPath := filepath.Join(dataDir, "instance.json")
	if err = writeJSONFile(infoPath, instance{a.entry()}); err != nil {
		return err
	}
	defer os.Remove(infoPath)
	server := &http.Server{Handler: a.routes(), ReadHeaderTimeout: 6 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 32 << 10, BaseContext: func(net.Listener) context.Context { return ctx }}
	defer server.Close()
	go func() { <-ctx.Done(); server.Close() }()
	fmt.Println(a.entry())
	if err := server.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func Main(files fs.FS) {
	serve := flag.Bool("serve", false, "serve the optional local web editor for diagnostics")
	pipe := flag.Bool("desktop-pipe", false, "drive the native desktop protocol over standard streams")
	dir := flag.String("data-dir", "", "folder for local projects and settings")
	port := flag.Int("port", 0, "diagnostic loopback port (0 selects a free port)")
	smoke := flag.Bool("native-smoke", false, "verify the native window, GPU and live play session in an isolated project")
	flag.Parse()
	if *smoke {
		temp, err := os.MkdirTemp("", "vibereal-native-check-*")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer os.RemoveAll(temp)
		*dir = temp
	}
	if err := run(files, *serve, *dir, *port, *pipe, *smoke); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if !*serve && !*pipe && !*smoke {
			showError(err.Error())
		}
		os.Exit(1)
	}
}
