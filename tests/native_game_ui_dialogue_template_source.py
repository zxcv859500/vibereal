"""Keep both native Game UI designers on the canonical dialogue-template IPC flow."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
mac_designer = (ROOT / "native/desktop/macos/GameUIDesigner.m").read_text(encoding="utf-8")
mac_draft = (ROOT / "native/desktop/macos/GameUIDraft.m").read_text(encoding="utf-8")
windows_designer = (ROOT / "native/desktop/windows/game_ui_designer.cpp").read_text(encoding="utf-8")
windows_draft = (ROOT / "native/desktop/windows/game_ui_authoring_model.hpp").read_text(encoding="utf-8")
host = (ROOT / "internal/studio/game_ui_authoring.go").read_text(encoding="utf-8")

assert "대화 화면 템플릿 만들기" in mac_designer
assert 'submit:@{@"type":@"gameUIDialogueCreate"}' in mac_designer
assert 'if([operation isEqual:@"gameUIDialogueCreate"])screenID=receipt[@"screenId"]' in mac_draft
assert '[operation isEqual:@"gameUIDialogueCreate"]) [self selectScreen:screenID]' in mac_draft
assert "대화 화면 템플릿 만들기" in windows_designer
assert 'submit({{"type", "gameUIDialogueCreate"}})' in windows_designer
assert 'type == "gameUIDialogueCreate"' in windows_draft
assert 'kind == "gameUIDialogueCreate"' in windows_draft
assert 'case "gameUIDialogueCreate":' in host
assert 'newDialogueStarterScreen(next.UI)' in host

print("PASS: macOS and Windows designers create and select the host-validated dialogue template")
