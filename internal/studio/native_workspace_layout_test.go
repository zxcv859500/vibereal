package studioapp

import (
	"os"
	"strings"
	"testing"
)

func requireSourceSection(t *testing.T, source, start, end string, markers ...string) string {
	t.Helper()
	startAt := strings.Index(source, start)
	if startAt < 0 {
		t.Fatalf("native source section start %q was not found", start)
	}
	endAt := strings.Index(source[startAt+len(start):], end)
	if endAt < 0 {
		t.Fatalf("native source section end %q was not found after %q", end, start)
	}
	section := source[startAt : startAt+len(start)+endAt]
	for _, marker := range markers {
		if !strings.Contains(section, marker) {
			t.Errorf("native source section %q is missing %q", start, marker)
		}
	}
	return section
}

func requireSourceOrder(t *testing.T, source string, markers ...string) {
	t.Helper()
	previous := -1
	for _, marker := range markers {
		at := strings.Index(source, marker)
		if at < 0 {
			t.Fatalf("native source is missing ordered marker %q", marker)
		}
		if at <= previous {
			t.Fatalf("native source marker %q is out of order", marker)
		}
		previous = at
	}
}

func TestNativeWorkspacePanelLayoutCanResizePersistAndReset(t *testing.T) {
	cases := map[string][]string{
		"../../docs/EDIT04-PANEL-LAYOUT.ko.md": {
			"창 → 패널 배치 초기화", "workspace.ini", "Per-Monitor V2", "제목 표시줄",
		},
		"../../native/desktop/macos/LevelWorkspace.m": {
			"VRWorkspaceResizeHandle", "vibereal.workspace.rightWidth", "vibereal.workspace.outlinerHeight",
			"vibereal.workspace.levelsHeight", "_workspaceLevelsDockHeight",
			"resizeWorkspaceHandle:", "NSAccessibilitySplitterRole", "acceptsFirstResponder", "case 123:",
			"titleBarVisible", "windowDidChangeScreen:", "_workspaceDockDivider", "resetWorkspaceLayout:",
		},
		"../../native/desktop/macos/Studio.m": {
			"패널 배치 초기화", "windowDidResize:", "_workspaceConsoleDockHeight",
			"_workspaceDrawerDockHeight", "_workspaceDockDivider.hidden",
		},
		"../../native/desktop/windows/main.cpp": {
			"WorkspaceSplitter", "workspaceSettingsPath()", "GetPrivateProfileIntW", "WritePrivateProfileStringW",
			"dockPreference = &contentDockHeightDip", "if (privateFont)", "NanumGothic",
			"saveWorkspaceLayout()", "ResetWorkspaceLayout", "WM_DPICHANGED", "SetProcessDpiAwarenessContext",
			"PER_MONITOR_AWARE_V2", "LOWORD(wp)", "WM_DISPLAYCHANGE", "keepWindowOnVisibleDisplay(hwnd)",
			"GetMonitorInfoW", "nudgeWorkspaceSplitter", "WS_TABSTOP", "VK_LEFT", "패널 배치 초기화",
		},
		"../../native/desktop/windows/chrome.cpp": {"void setup(int dpi)", "shutdown();"},
	}
	for path, markers := range cases {
		t.Run(path, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, marker := range markers {
				if !strings.Contains(string(data), marker) {
					t.Errorf("native workspace layout wiring is missing %q", marker)
				}
			}
		})
	}

	windows, err := os.ReadFile("../../native/desktop/windows/main.cpp")
	if err != nil {
		t.Fatal(err)
	}
	windowsSource := string(windows)
	requireSourceSection(t, windowsSource, "void layout() {", "    if (dock == Dock::Content && projectSource)",
		"} else if (dock == Dock::Content) {", "dockPreference = &contentDockHeightDip;",
		"if (projectSource || prefabSource) defaultDockHeight = std::clamp(h / 4, 189, 225);")
	requireSourceSection(t, windowsSource, "int WINAPI wWinMain(", "    HRESULT com = CoInitializeEx",
		"if (game) {", "return runGameWindow(app, show, requested, gameSmoke, iconSource);",
		"SetProcessDpiAwarenessContext")
	gameBranch := requireSourceSection(t, windowsSource, "if (game) {", "using SetDpiAwarenessContext",
		"SetProcessDPIAware();", "return runGameWindow(app, show, requested, gameSmoke, iconSource);")
	requireSourceOrder(t, gameBranch, "SetProcessDPIAware();",
		"return runGameWindow(app, show, requested, gameSmoke, iconSource);")
	requireSourceOrder(t, windowsSource, "if (game) {", "return runGameWindow(app, show, requested, gameSmoke, iconSource);",
		"using SetDpiAwarenessContext", "SetProcessDpiAwarenessContext")

	macWorkspace, err := os.ReadFile("../../native/desktop/macos/LevelWorkspace.m")
	if err != nil {
		t.Fatal(err)
	}
	macStudio, err := os.ReadFile("../../native/desktop/macos/Studio.m")
	if err != nil {
		t.Fatal(err)
	}
	macWorkspaceSource := string(macWorkspace)
	macStudioSource := string(macStudio)
	requireSourceSection(t, macStudioSource, "- (void)showDock:(NSInteger)mode {", "- (void)toggleDrawer:",
		"BOOL levels = mode == 2 && _assetSource.selectedSegment == 2;",
		"CGFloat drawerHeight = levels ? (_workspaceLevelsDockHeight ?: 184) : (_workspaceDrawerDockHeight ?: 136);")
	requireSourceSection(t, macWorkspaceSource, "- (void)resizeWorkspaceHandle:", "- (void)resetWorkspaceLayout:",
		"else if (levels) _workspaceLevelsDockHeight = _dockHeight.constant;",
		"else _workspaceDrawerDockHeight = _dockHeight.constant;",
		"vibereal.workspace.levelsHeight", "vibereal.workspace.drawerHeight")
	requireSourceSection(t, macWorkspaceSource, "- (void)resetWorkspaceLayout:", "- (void)windowDidChangeScreen:",
		"_workspaceLevelsDockHeight = 184;", "_workspaceDrawerDockHeight = 136;",
		"CGFloat preferred = levels ? _workspaceLevelsDockHeight : _workspaceDrawerDockHeight;")
	requireSourceSection(t, macStudioSource, "- (void)windowDidResize:", "- (void)smoke",
		"CGFloat *preferred = levels ? &_workspaceLevelsDockHeight : &_workspaceDrawerDockHeight;",
		"_dockHeight.constant = MAX(*preferred, drawerMinimum);")
}
