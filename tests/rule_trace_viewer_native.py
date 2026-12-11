from pathlib import Path

root = Path(__file__).resolve().parents[1]
mac = (root / "native/desktop/macos/BehaviorEditing.m").read_text()
mac_menu = (root / "native/desktop/macos/Studio.m").read_text()
mac_header = (root / "native/desktop/macos/StudioInternal.h").read_text()
windows = (root / "native/desktop/windows/behavior_editor.cpp").read_text()
windows_menu = (root / "native/desktop/windows/main.cpp").read_text()
wire = (root / "internal/enginewire/protocol.go").read_text()

assert "_runtimeRuleTrace" in mac_header
assert 'packet[@"frame"][@"ruleTrace"][@"entries"]' in mac
assert "condition-pass" in mac and "조건 불일치" in mac
assert 'event-mismatch' in mac and 'mismatch[@"actual"]' in mac and 'mismatch[@"expected"]' in mac
assert 'condition[@"actual"]' in mac and 'condition[@"expected"]' in mac
assert 'entry[@"shortCircuited"]' in mac
assert "실행 변수·규칙 진단…" in mac_menu

assert 'frame.value("ruleTrace"' in windows
assert 'event-mismatch' in windows and 'mismatch.value("actual"' in windows and 'mismatch.value("expected"' in windows
assert 'condition.value("actual"' in windows and 'condition.value("expected"' in windows
assert 'entry.value("shortCircuited"' in windows
assert "실행 변수 · 규칙 진단…" in windows_menu
assert "Version                  = 11" in wire

print("macOS/Windows rule trace viewer source wiring: PASS")
