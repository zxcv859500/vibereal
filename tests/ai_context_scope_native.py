from pathlib import Path
import re

root = Path(__file__).resolve().parents[1]
settings = (root / "internal/studio/settings.go").read_text(encoding="utf-8")
ai = (root / "internal/studio/ai.go").read_text(encoding="utf-8")
agent = (root / "internal/studio/ai_agent.go").read_text(encoding="utf-8")
mac = (root / "native/desktop/macos/Studio.m").read_text(encoding="utf-8")
windows = (root / "native/desktop/windows/main.cpp").read_text(encoding="utf-8")
web = (root / "web/editor.js").read_text(encoding="utf-8")
web_html = (root / "web/index.html").read_text(encoding="utf-8")

checks = {
    "persisted setting": re.search(r'ContextScope\s+string `json:"contextScope"`', settings) is not None,
    "default is current scope": "aiContextScopeCurrent" in settings,
    "full context is opt-in": "contextScope == aiContextScopeProject" in ai,
    "macOS offers both choices": 'keys:@[ @"current", @"project" ]' in mac,
    "macOS saves selection": '@"contextScope" : contextScope.selectedItem.representedObject' in mac,
    "macOS disables remote scope for local AI": "contextScope.enabled = !local;" in mac,
    "macOS explains the context limit": "512 KiB까지" in mac,
    "Windows offers both choices": '{"current", "project"}, {L"현재 레벨 + 요약", L"전체 프로젝트"}' in windows,
    "Windows saves selection": '{"contextScope", value("contextScope")}' in windows,
    "Windows disables remote scope for local AI": 'EnableWindow(field("contextScope"), !local);' in windows,
    "Windows explains scope and limit": "512 KiB 한도" in windows and "모델 정점·면과 PNG 원본은 제외" in windows,
    "agent mode is persisted": 'json:"agentMode"' in settings,
    "agent outline has four-step bound": '"maxItems": aiAgentMaxSteps' in agent and re.search(r"aiAgentMaxSteps\s+= 4", agent) is not None,
    "agent stages and validates before returning": "staged.projectForPlan(plan)" in agent and "original.validatePlan(final)" in agent,
    "agent exposes failure and discard status": "원본 프로젝트를 유지했습니다" in agent,
    "macOS offers agent mode and saves it": 'keys:@[ @"single", @"agent" ]' in mac and '@"agentMode" : @([agentMode.selectedItem.representedObject isEqual:@"agent"])' in mac,
    "macOS disables agent mode for local commands": "agentMode.enabled = !local;" in mac,
    "Windows offers agent mode and saves it": '"agentMode", value("agentMode") == "agent"' in windows and '{"single", "agent"}' in windows,
    "Windows disables agent mode for local commands": 'EnableWindow(field("agentMode"), !local);' in windows,
    "web offers and saves agent mode": 'id="agent-mode"' in web_html and 'agentMode: provider !== "local"' in web,
}
failed = [name for name, passed in checks.items() if not passed]
if failed:
    raise SystemExit("AI context scope native wiring failed: " + ", ".join(failed))
print(f"PASS {len(checks)} AI context/agent persistence and UI wiring checks")
