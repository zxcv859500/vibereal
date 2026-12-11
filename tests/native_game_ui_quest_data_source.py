#!/usr/bin/env python3
"""Guard the native shared quest/reward data editing path."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
host = (ROOT / "internal/studio/game_ui_quest_data.go").read_text(encoding="utf-8")
commands = (ROOT / "internal/studio/game_ui_authoring.go").read_text(encoding="utf-8")
state = (ROOT / "internal/studio/desktop.go").read_text(encoding="utf-8")
mac = (ROOT / "native/desktop/macos/GameUIDesigner.m").read_text(encoding="utf-8")
draft = (ROOT / "native/desktop/macos/GameUIDraft.m").read_text(encoding="utf-8")
win = (ROOT / "native/desktop/windows/game_ui_designer.cpp").read_text(encoding="utf-8")
model = (ROOT / "native/desktop/windows/game_ui_authoring_model.hpp").read_text(encoding="utf-8")
suite = (ROOT / ".github/scripts/native_qa.py").read_text(encoding="utf-8")

def require(ok, message):
    if not ok:
        raise SystemExit(message)

for source, platform in ((mac, "macOS"), (win, "Windows")):
    require("퀘스트·보상 데이터" in source, f"{platform} Game UI designer has no quest data entry")
    require("gameUIQuestDataSet" in source and "questData" in source, f"{platform} editor does not submit project-wide quest data")
    require("초안" in source and "취소" in source, f"{platform} editor does not keep quest data local until apply")
    require("계속 편집" in source and "최신" in source, f"{platform} editor does not protect a retained draft after a project revision changes")

require("_questDataDraft" in mac and "_questDataDraftRevision" in mac,
        "macOS editor loses its local data draft after a rejected save")
require('if ([entry[0] isEqual:initial[@"type"] ?: @"string"])\n            [type selectItem:type.lastItem];' in mac,
        "macOS quest data editor does not select the supported initial variable type")
require("type.selectItem = type.lastItem" not in mac,
        "macOS quest data editor assigns NSPopUpButton.selectItem as a nonexistent/read-only property")
require("questDataDraft" in win and "questDataDraftRevision" in win and "ownQuestDataSave" in win,
        "Windows editor loses its local data draft after a rejected save")
mac_close = mac[mac.index("- (BOOL)windowShouldClose:"):mac.index("- (BOOL)closeIfPermitted")]
win_close = win[win.index("bool canClose()"):win.index("void close()")]
require("_questDataDraft" in mac_close and "닫으면" in mac_close,
        "macOS designer can close while silently discarding the rejected quest-data draft")
require("questDataDraft.is_array()" in win_close and "버리고 닫을까요" in win_close,
        "Windows designer can close while silently discarding the rejected quest-data draft")
require('option("apply","프로젝트에 적용")' in win,
        "Windows editor does not allow multiple local edits before applying the shared data draft")

require('"gameUIQuestDataSet"' in commands and "handleGameUIQuestData" in commands,
        "host does not register the revision-guarded data transaction")
require("normalizeGameUIQuestData" in host and "checkInitialValue" in host and
        "gameStateCatalog" in host and "level.Scene.Logic" in host,
        "host does not validate and synchronize typed variables through every level")
require('"stringList"' in host and "TypeSchema" in host and "Scene.Version = max" in host,
        "journal data is not promoted to the typed string-list contract")
require("editableQuestVariable" in host and "collision" in host,
        "unsupported shared variables are not preserved safely")
require('packet[@"gameUIQuestData"]' in draft and "gameUIQuestDataSet" in draft,
        "macOS draft accepts an unrelated or mismatched quest-data receipt")
require("validQuestData" in model and "sortedQuestData" in model and "gameUIQuestDataSet" in model,
        "Windows model lacks bounded data validation or exact receipt matching")
require("native_game_ui_quest_data_source" in suite,
        "quest-data source guard is not included in quota-free native QA")
print("PASS: shared quest/reward data authoring is wired through host, macOS, and Windows")
