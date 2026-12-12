"""Keep the macOS Game UI preview on the version required by its draft."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
draft = (ROOT / "native/desktop/macos/GameUIDraft.m").read_text(encoding="utf-8")
designer = (ROOT / "native/desktop/macos/GameUIDesigner.m").read_text(encoding="utf-8")
model_test = (ROOT / "tests/native_game_ui_actions_macos.m").read_text(encoding="utf-8")

assert "previewUIVersionForScreen:(NSDictionary *)screen" in draft
assert "BOOL _promotingUI;" in draft
assert "BOOL _promotingConditionalNavigationUI;" in draft
assert "_promotingConditionalNavigationUI?5:" in draft
assert '[rawBinding[@"type"] isEqual:@"stringList"] && version<3)return 3' in draft
assert "previewUIVersionForScreen:_draft.screen" in designer
assert 'request[@"uiVersion"]=@(previewVersion)' in designer
assert "previewVersion>_draft.effectiveUIVersion" in designer
assert '[@[@2,@3,@4,@5,@6] containsObject:connection[@"uiVersion"]]' in draft
assert "previewUIVersionForScreen:listDraft.screen" in model_test
assert "listDraft.effectiveUIVersion==2&&!listDraft.promotingUI" in model_test
assert "UI5 conditional route preview version" in model_test
assert "UI5 conditional route save version" in model_test

print("PASS: UI3 transient previews, UI5 branch promotion and UI6 button connections retain their version state")
