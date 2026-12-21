package studioapp

import (
	"os"
	"strings"
	"testing"
)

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
}
