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
assert 'entry[@"name"]' in mac
assert 'event-mismatch' in mac and 'mismatch[@"actual"]' in mac and 'mismatch[@"expected"]' in mac
assert 'condition[@"actual"]' in mac and 'condition[@"expected"]' in mac
assert 'entry[@"shortCircuited"]' in mac
assert "실행 변수·실행 진단…" in mac_menu
assert "_runtimeFunctionTrace" in mac_header
assert "_runtimeComponentTrace" in mac_header
assert 'packet[@"frame"][@"functionTrace"][@"entries"]' in mac
assert "최근 함수 호출" in mac and "반환값" in mac and 'entry[@"suspended"]' in mac
assert 'packet[@"frame"][@"componentTrace"]' in mac
assert "현재 컴포넌트 상태" in mac and "충돌 그룹" in mac and "collisionMask" in mac and "angularVelocityDegrees" in mac

assert 'frame.value("ruleTrace"' in windows
assert 'frame.value("functionTrace"' in windows
assert 'frame.value("componentTrace"' in windows
assert "최근 함수 호출" in windows and "반환값" in windows and 'entry.value("suspended"' in windows
assert "현재 컴포넌트 상태" in windows and "충돌 그룹" in windows and "collisionMask" in windows and "angularVelocityDegrees" in windows
assert 'event-mismatch' in windows and 'mismatch.value("actual"' in windows and 'mismatch.value("expected"' in windows
assert 'if(entry.contains("name"))s+=wide(entry.value("name",std::string{}))+L" · ";' in windows
assert 'condition.value("actual"' in windows and 'condition.value("expected"' in windows
assert 'entry.value("shortCircuited"' in windows
assert "실행 변수 · 실행 진단…" in windows_menu
assert "Version        = 15" in wire

print("macOS/Windows runtime diagnostic viewer source wiring: PASS")
