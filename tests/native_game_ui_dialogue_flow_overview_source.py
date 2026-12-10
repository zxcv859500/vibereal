#!/usr/bin/env python3
"""Guard the project-wide dialogue route map and its safe screen navigation."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
mac = (ROOT / "native/desktop/macos/GameUIDesigner.m").read_text(encoding="utf-8")
win = (ROOT / "native/desktop/windows/game_ui_designer.cpp").read_text(encoding="utf-8")
suite = (ROOT / ".github/scripts/native_qa.py").read_text(encoding="utf-8")

def require(condition, message):
    if not condition:
        raise SystemExit(message)

for source, platform in ((mac, "macOS"), (win, "Windows")):
    require("대화 흐름 보기" in source, f"{platform} designer has no project flow-map entry")
    require("화면 편집" in source, f"{platform} flow map cannot navigate to a screen")
    require('"참"' in source or '@"참"' in source, f"{platform} graph omits true branches")
    require('"거짓"' in source or '@"거짓"' in source, f"{platform} graph omits false branches")

require("VRGameUIFlowRoutes" in mac and "library[@\"screens\"]" in mac, "macOS map does not read the complete saved UI library")
require('click[@"screenId"]' in mac and 'click[@"trueScreenId"]' in mac and 'click[@"falseScreenId"]' in mac,
        "macOS map omits direct or conditional destinations")
require("confirmDiscard" in mac and "_draft selectScreen:selected" in mac, "macOS screen navigation bypasses draft protection")
require("DialogueFlowOverview" in win and "makeDialogueFlowGraph" in win, "Windows map has no bounded route projection")
require('click.value("screenId"' in win and 'click.value("trueScreenId"' in win and 'click.value("falseScreenId"' in win,
        "Windows map omits direct or conditional destinations")
require("abandon(L\"저장하지 않은 화면 초안을 버리고 저장된 대화 흐름을 볼까요?\")" in win and "draft.load(state,overview.result)" in win,
        "Windows screen navigation bypasses draft protection")
require("native_game_ui_dialogue_flow_overview_source" in suite, "flow-map guard is not part of quota-free native QA")
print("PASS: project-wide dialogue graph routes and draft-safe screen navigation are wired on macOS and Windows")
