from pathlib import Path

root = Path(__file__).resolve().parents[1]
settings = (root / "internal/studio/settings.go").read_text(encoding="utf-8")
ai = (root / "internal/studio/ai.go").read_text(encoding="utf-8")
mac = (root / "native/desktop/macos/Studio.m").read_text(encoding="utf-8")
windows = (root / "native/desktop/windows/main.cpp").read_text(encoding="utf-8")

checks = {
    "persisted setting": 'ContextScope string `json:"contextScope"`' in settings,
    "default is current scope": "aiContextScopeCurrent" in settings,
    "full context is opt-in": "contextScope == aiContextScopeProject" in ai,
    "macOS offers both choices": 'keys:@[ @"current", @"project" ]' in mac,
    "macOS saves selection": '@"contextScope" : contextScope.selectedItem.representedObject' in mac,
    "macOS disables remote scope for local AI": "contextScope.enabled = !local;" in mac,
    "macOS explains the context limit": "512 KiB까지" in mac,
    "Windows offers both choices": '{"current", "project"}, {L"현재 레벨 + 요약", L"전체 프로젝트"}' in windows,
    "Windows saves selection": '{"contextScope", value("contextScope")}' in windows,
    "Windows disables remote scope for local AI": 'EnableWindow(field("contextScope"), !local);' in windows,
    "Windows explains scope and limit": "512 KiB 한도" in windows and "모델 정점·면과 이미지 원본은 제외" in windows,
}
failed = [name for name, passed in checks.items() if not passed]
if failed:
    raise SystemExit("AI context scope native wiring failed: " + ", ".join(failed))
print(f"PASS {len(checks)} AI context scope persistence and native UI wiring checks")
