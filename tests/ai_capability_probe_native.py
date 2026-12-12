from pathlib import Path

root = Path(__file__).resolve().parents[1]
ai = (root / "internal/studio/ai.go").read_text(encoding="utf-8")
server = (root / "internal/studio/server.go").read_text(encoding="utf-8")
desktop = (root / "internal/studio/desktop.go").read_text(encoding="utf-8")
mac = (root / "native/desktop/macos/Studio.m").read_text(encoding="utf-8")
windows = (root / "native/desktop/windows/main.cpp").read_text(encoding="utf-8")
web = (root / "web/editor.js").read_text(encoding="utf-8")
probe_ui = web.split("async function testStructuredOutput()", 1)[1].split("  function newObject", 1)[0]
web_html = (root / "web/index.html").read_text(encoding="utf-8")
web_css = (root / "web/editor.css").read_text(encoding="utf-8")

checks = {
    "OpenAI uses a strict bounded schema probe": '"max_output_tokens": 32' in ai and '"strict": true' in ai and '"name": "capability_probe"' in ai,
    "Ollama uses a strict bounded schema probe": '"num_predict": 16' in ai and '"format": format' in ai,
    "both probes use fixed synthetic prompt": ai.count('Return {\\"ok\\":true}.') >= 2,
    "probe result rejects extra or duplicate keys and trailing payload": 'name != "ok" || seenOK' in ai and "decoder.Decode(&trailing)" in ai,
    "probe message discloses project-data and billing boundary": "프로젝트 내용은 보내지 않았습니다" in ai and "요금이 발생할 수 있습니다" in ai,
    "HTTP capability endpoint is independent from metadata check": 'POST /api/test-capabilities' in server and 'a.ai.probeStructuredOutput' in server,
    "native desktop receives the opt-in command": 'case "probeSettings"' in desktop and "d.app.ai.probeStructuredOutput" in desktop,
    "macOS exposes a non-local-only cost-labeled probe": "구조화 출력 시험 · 토큰 사용" in mac and "@selector(probeSettings:)" in mac and '[self send:@"probeSettings"]' in mac and 'probe.enabled = !local' in mac,
    "Windows separates the probe and save action rows": "구조화 출력 시험 · 토큰 사용" in windows and "EnableWindow(GetDlgItem(form, FormProbe), !local)" in windows and 'EnableWindow(probe, value("provider") != "local")' in windows and "actionY += 36" in windows and "place(button(form, L\"적용\", FormSave), 336, actionY, 90, 31)" in windows and "설정을 저장한 뒤 다시 열어 실행하세요" in windows,
    "web exposes a saved-settings non-local-only probe and shows failed-call usage": 'id="test-capabilities"' in web_html and 'backend("/api/test-capabilities", "POST", {})' in web and '$("test-capabilities").hidden = provider === "local"' in web and 'id="capability-probe-help"' in web_html and 'aiUsageText(error.usage)' in probe_ui and '#settings-error { white-space: pre-line; }' in web_css,
    "native context guidance distinguishes separate game UI target": "Game UI는 프로젝트의 별도 대상으로 저장합니다" in mac and "Game UI 변경은 프로젝트 공용 대상으로 저장합니다." in windows,
}
failed = [name for name, passed in checks.items() if not passed]
if failed:
    raise SystemExit("AI capability probe source wiring failed: " + ", ".join(failed))
print(f"PASS {len(checks)} AI capability probe/source wiring checks")
