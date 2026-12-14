package studioapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

type instance struct {
	URL       string `json:"url,omitempty"`
	OpenURL   string `json:"openUrl,omitempty"`
	OpenToken string `json:"openToken,omitempty"`
}

func run(files fs.FS, serve bool, dataDir string, port int, desktopPipe, smoke bool, openProject string) error {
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
		if openProject != "" {
			if err := forwardProjectOpen(dataDir, openProject); err == nil {
				return nil
			} else {
				return fmt.Errorf("이미 실행 중인 Vibereal Studio로 프로젝트를 전달하지 못했습니다: %w", err)
			}
		}
		return errors.New("같은 프로젝트 폴더를 사용하는 Vibereal Studio가 이미 실행 중입니다.")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if !serve {
		openServer, err := startInstanceOpenServer(dataDir)
		if err != nil {
			return err
		}
		defer openServer.Close()
		a, err := newStudio("", dataDir, files)
		if err != nil {
			return err
		}
		a.openRequests = openServer.requests
		defer a.hostEngine.Close()
		defer a.closeJobs()
		if desktopPipe {
			return a.desktop(ctx, os.Stdin, os.Stdout)
		}
		return a.launchNative(ctx, smoke, openProject)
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
	if err = writeJSONFile(infoPath, instance{URL: a.entry()}); err != nil {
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
	if code := runEditorCommand(context.Background(), files, os.Args[1:], os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

// Parse and dispatch before run can create settings, locks, engines or windows.
// Returning an exit code also lets CPU tests exercise the real entry boundary.
func runEditorCommand(ctx context.Context, files fs.FS, args []string, stdout, stderr io.Writer) int {
	return runEditorCommandWithStartup(ctx, files, args, stdout, stderr, run)
}

func runEditorCommandWithStartup(ctx context.Context, files fs.FS, args []string, stdout, stderr io.Writer,
	startup func(fs.FS, bool, string, int, bool, bool, string) error) int {
	return runEditorCommandWithStartupForPlatform(ctx, files, args, stdout, stderr, runtime.GOOS, startup)
}

func runEditorCommandWithStartupForPlatform(ctx context.Context, files fs.FS, args []string, stdout, stderr io.Writer,
	platform string, startup func(fs.FS, bool, string, int, bool, bool, string) error) int {
	options, err := parseEditorOptionsForPlatform(args, platform)
	if errors.Is(err, errEditorHelp) {
		if _, err := io.WriteString(stdout, editorCommandHelp); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if err != nil {
		if hasExportOptions(args) {
			report := newNativeExportReport(options)
			return finishNativeExport(stdout, stderr, &report, false, err, 2)
		}
		fmt.Fprintln(stderr, err)
		fmt.Fprint(stderr, editorCommandHelp)
		return 2
	}
	if options.exportNative {
		ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer cancel()
		return runNativeExportCLIWithPlan(ctx, options, stdout, stderr, prepareNativeExportPlan,
			func(ctx context.Context, _ GameProject, plan nativeExportPlan, target, path string) error {
				return exportNativePreparedGame(ctx, plan, target, path)
			})
	}
	if options.smoke {
		temp, err := os.MkdirTemp("", "vibereal-native-check-*")
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		defer os.RemoveAll(temp)
		options.dataDir = temp
	}
	if err := startup(files, options.serve, options.dataDir, options.port, options.pipe, options.smoke, options.openProject); err != nil {
		fmt.Fprintln(stderr, err)
		if !options.serve && !options.pipe && !options.smoke {
			showError(err.Error())
		}
		return 1
	}
	return 0
}
