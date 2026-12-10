"""Keep UI4 screen routing wired through both native editors and validators."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
mac_editor = (ROOT / "native/desktop/macos/GameUIActionEditor.m").read_text(encoding="utf-8")
mac_actions = (ROOT / "native/desktop/macos/GameUIActions.m").read_text(encoding="utf-8")
mac_draft = (ROOT / "native/desktop/macos/GameUIDraft.m").read_text(encoding="utf-8")
windows_editor = (ROOT / "native/desktop/windows/game_ui_actions.cpp").read_text(encoding="utf-8")
windows_model = (ROOT / "native/desktop/windows/game_ui_action_model.cpp").read_text(encoding="utf-8")
go_actions = (ROOT / "internal/studio/game_ui_actions.go").read_text(encoding="utf-8")
runtime = (ROOT / "web/game-ui/runtime.js").read_text(encoding="utf-8")
mac_tests = (ROOT / "tests/native_game_ui_actions_macos.m").read_text(encoding="utf-8")
windows_tests = (ROOT / "tests/native_game_ui_actions_windows.cpp").read_text(encoding="utf-8")

assert '@"value":@"screen",@"label":@"대화 페이지 이동"' in mac_editor
assert 'context[@"screenTargets"]' in mac_editor
assert 'required==4' in mac_editor and '@"screenId":_screen.selectedItem.representedObject' in mac_editor
assert '대화 페이지 선택…' in mac_editor and 'NSInteger required=[_mode.selectedItem.representedObject isEqual:@"screen"]?4:2' in mac_editor
assert 'BOOL _promotingScreenNavigationUI;' in mac_draft
assert '_promotingScreenNavigationUI?4:' in mac_draft
assert 'candidate[@"role"] isEqual:@"pause"' in mac_actions
assert 'candidate[@"modal"] boolValue' in mac_actions
assert 'kind==3?4:2' in windows_editor and '대화 페이지 이동' in windows_editor
assert 'contexts.screenTargets' in windows_editor
assert 'target.value("role","")!="pause"' in windows_model
assert 'target.value("modal",false)' in windows_model
assert 'click.Kind == "screen"' in go_actions and 'gameUIScreenNavigationVersion' in go_actions
assert "function showScreen(id)" in runtime and "activePauseScreenId=id" in runtime
assert "activePauseScreenId" in runtime and "checkpoint dialogue page is unavailable" in runtime
assert 'explicitly promotes to UI4' in mac_tests
assert 'UI4 route preview version' in mac_tests and 'UI4 route preview lost the format' in windows_tests
assert 'compatible modal pause targets offered' in windows_tests

print("PASS: macOS and Windows editors expose scoped modal pause page routing and UI4 promotion")
