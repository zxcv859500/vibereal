#!/usr/bin/env python3
"""Guard the native UI5 branch graph preview and its existing draft flow."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
mac = (ROOT / "native/desktop/macos/GameUIActionEditor.m").read_text()
mac_designer = (ROOT / "native/desktop/macos/GameUIDesigner.m").read_text()
win = (ROOT / "native/desktop/windows/game_ui_actions.cpp").read_text()
win_designer = (ROOT / "native/desktop/windows/game_ui_designer.cpp").read_text()
suite = (ROOT / ".github/scripts/native_qa.py").read_text()

def require(condition, message):
    if not condition:
        raise SystemExit(message)

for text, platform in ((mac, "macOS"), (win, "Windows")):
    for token, label in (
        ("trueScreenId", "true destination"),
        ("falseScreenId", "false destination"),
        ("boolean 조건", "typed boolean predicate"),
        ("참", "true edge label"),
        ("거짓", "false edge label"),
    ):
        require(token in text, f"{platform} branch graph is missing {label}")

require("VRGameUIBranchMap" in mac and "drawArrowFrom" in mac, "macOS branch graph is not drawn as connected nodes")
require("heightAnchor constraintEqualToConstant:134" in mac, "macOS branch graph has no Auto Layout height")
require("drawInRect:" in mac and "NSLineBreakByTruncatingTail" in mac and "NSRectClip(rect)" in mac, "macOS branch graph can overflow card bounds")
require("sourceScreen" in mac_designer and "sourceButton" in mac_designer, "macOS branch graph omits the edited source")
require("choice.target=self" in mac and "setNeedsDisplay:YES" in mac, "macOS graph does not follow draft selector changes")
require("trueScreenId" in mac and "falseScreenId" in mac, "macOS graph editor no longer writes both route destinations")
require("Vibereal.GameUIBranchDiagram" in win and "RoundRect" in win and "LineTo" in win, "Windows branch graph is not drawn as connected nodes")
require("InvalidateRect(branchMap" in win and "id>=10&&id<=16" in win, "Windows graph does not refresh when route selectors change")
require("editButtonActions(env,window,before,nodeID" in win_designer, "Windows editor lost the source button identity")
require("native_game_ui_dialogue_branch_graph_source" in suite, "the branch graph guard is not part of quota-free Linux QA")
require("VRGameUIConnectionDraft" in (ROOT / "native/desktop/macos/GameUIActionEditor.m").read_text(), "macOS graph bypasses the existing connection validator")
require("actions::validate(value,contexts)" in win, "Windows graph bypasses the existing connection validator")
print("PASS: macOS and Windows UI5 conditional dialogue graph preview wiring")
