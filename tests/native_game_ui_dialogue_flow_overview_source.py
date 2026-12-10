#!/usr/bin/env python3
"""Guard project-wide dialogue route selection, editing, and safe navigation."""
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
require("componentsJoinedByString:@\", \"" in mac, "macOS map hides variable names when routes converge")
require('"%lu 변수"' not in mac and mac.count("VRGameUIFlowRouteLabel(edge)") >= 2,
        "macOS route labels still replace variable names with a count")
require("VRGameUIFlowSelfLoopLabel(self.routes,screen[@\"id\"])" in mac and
        "edge[@\"source\"] isEqual:screenID" in mac and "NSMaxY(rect)+24" in mac,
        "macOS self-loop routes do not show their branch variable names")
require("for(NSDictionary *edge in routes)" in mac and "VRGameUIFlowRouteLabel(edge)" in mac,
        "macOS full route list omits branch variables or self-loops")
require("detailsText.string=VRGameUIFlowRouteDetails" in mac and "NSScrollView *detailsScroll" in mac,
        "macOS map has no scrollable full route/variable reference list")
require('click[@"screenId"]' in mac and 'click[@"trueScreenId"]' in mac and 'click[@"falseScreenId"]' in mac,
        "macOS map omits direct or conditional destinations")
require("VRGameUIFlowEditableRoutes" in mac and 'route[@"buttonID"]' in mac and
        'route[@"source"]' in mac and '@selector(editSelectedRoute:)' in mac,
        "macOS map route selector does not retain the originating button")
require('VRGameUIFlowAddEditableRoute(routes,source,click[@"screenId"]' in mac and
        'click[@"trueScreenId"]' in mac and 'click[@"falseScreenId"]' in mac and
        'buttonID,buttonName' in mac,
        "macOS editable route inventory omits a UI4/true/false button path")
require('[_draft selectScreen:source]' in mac and '_nodeID=button' in mac and
        '[self editButtonActions:nil]' in mac and "화면 적용" in mac,
        "macOS route edit does not open the existing guarded button editor as a screen draft")
require("confirmDiscard" in mac and "_draft selectScreen:selected" in mac, "macOS screen navigation bypasses draft protection")
require("[_draft reloadSaved]" in mac and "_formTouched=_referenceTouched=NO" in mac,
        "macOS flow-map discard confirmation leaves the selected screen draft active")
require(mac.index("[_draft reloadSaved]", mac.index("- (void)showDialogueFlow:")) < mac.index("initWithLibrary:_draft.library", mac.index("- (void)showDialogueFlow:")),
        "macOS flow map opens before reloading the selected saved screen")
require(mac.index("[_draft reloadSaved]", mac.index("- (void)showDialogueFlow:")) < mac.index('NSString *current=_draft.screen[@"id"]', mac.index("- (void)showDialogueFlow:")),
        "macOS flow map keeps an unsaved create-screen ID instead of the saved fallback")
require("DialogueFlowOverview" in win and "makeDialogueFlowGraph" in win, "Windows map has no bounded route projection")
require('click.value("screenId"' in win and 'click.value("trueScreenId"' in win and 'click.value("falseScreenId"' in win,
        "Windows map omits direct or conditional destinations")
require("abandon(L\"저장하지 않은 화면 초안을 버리고 저장된 대화 흐름을 볼까요?\")" in win and "draft.load(state,overview.result)" in win,
        "Windows screen navigation bypasses draft protection")
require('for(const auto &name:edge.variables)' in win and 'variables+=name;' in win,
        "Windows map hides variable names when routes converge")
require("editableRoutes.push_back" in win and "route.buttonID" in win and
        "선택 경로 편집" in win and "resultRouteScreenID" in win,
        "Windows map route selector does not retain the originating button")
require('editable(yes,"참",variable)' in win and 'editable(no,"거짓",variable)' in win and
        'editable(target,"이동","")' in win,
        "Windows editable route inventory omits a UI4/true/false button path")
require("draft.selectedNode=overview.resultButtonID" in win and
        "editSelectedButtonActions();" in win and "화면 저장" in win,
        "Windows route edit does not open the existing guarded button editor as a screen draft")
require("overviewRevision=draft.baseRevision" in win and
        "!draft.editable()||draft.baseRevision!=overviewRevision" in win,
        "Windows flow-map route selection can overwrite a project change received while the map is open")
require('"개 변수"' not in win, "Windows route labels still replace variable names with a count")
require("for(const auto &edge:graph.edges)" in win and "dialogueFlowRouteLabel(edge)" in win,
        "Windows full route list omits branch variables or self-loops")
require("dialogueFlowRouteDetails" in win and "SetWindowTextW(details,detailText.c_str())" in win and "ES_MULTILINE|ES_AUTOVSCROLL|ES_READONLY" in win,
        "Windows map has no scrollable full route/variable reference list")
require("cardHeight=dialogueFlowPx(graph,60)" in win and "rowStride=dialogueFlowPx(graph,100)" in win and "env.px(420)" in win,
        "Windows flow-map grid clips the last screen row or its loop labels")
require("graph.scale=double(env.dpi)/96.0" in win and "dialogueFlowPx(graph,18)" in win and
        "rowStride=dialogueFlowPx(graph,100)" in win and "SelectObject(dc,graph->font)" in win,
        "Windows flow-map drawing geometry and text are not scaled to system DPI")
require("dialogueFlowSelfLoopLabel(*graph,id)" in win and
        "edge.source==screenID&&edge.target==screenID" in win and
        "r.bottom+dialogueFlowPx(graph,24)" in win and "r.bottom+dialogueFlowPx(graph,39)" in win,
        "Windows self-loop routes do not get the full route label")
require("draft.load(state,current);canvasHistory.clear();observedDraft=draft.value" in win,
        "Windows flow-map discard confirmation leaves the selected screen draft active")
require("const auto requested=draft.value.is_object()" in win and "savedScreens.front().value(\"id\",\"\")" in win,
        "Windows flow map has no saved-screen fallback after discarding a new screen draft")
require(win.index("draft.load(state,current)", win.index("if(id==DialogueFlow)")) < win.index("DialogueFlowOverview overview", win.index("if(id==DialogueFlow)")),
        "Windows flow map opens before reloading the selected saved screen")
require("native_game_ui_dialogue_flow_overview_source" in suite, "flow-map guard is not part of quota-free native QA")
print("PASS: project-wide dialogue graph routes and draft-safe route editing are wired on macOS and Windows")
