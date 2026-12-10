"""Source contract for native player checkpoint save and latest-save resume."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
windows = (ROOT / "native/desktop/windows/player.cpp").read_text()
macos = (ROOT / "native/desktop/macos/GamePlayer.m").read_text()
player = (ROOT / "internal/studio/player.go").read_text()
runtime = (ROOT / "internal/studio/desktop_savegame_runtime.go").read_text()
desktop = (ROOT / "internal/studio/desktop.go").read_text()

assert 'L"이어 하기"' in windows
assert 'EnableMenuItem(gameMenu,ContinueGame,MF_BYCOMMAND|((!playing&&playerState.value("savegameContinueAvailable",false)&&!connectionFailed)?MF_ENABLED:MF_GRAYED));' in windows
assert 'case ContinueGame: if(!playing&&playerState.value("savegameContinueAvailable",false))transport.send({{"type","continueGame"}}); break;' in windows
assert 'AppendMenuW(gameMenu,MF_STRING,SaveCheckpoint,L"현재 지점 저장");' in windows
assert 'case SaveCheckpoint:' in windows and '{{"type","checkpointSave"},{"saveRequestId",checkpointSaveRequestId}}' in windows
assert 'EnableMenuItem(gameMenu,SaveCheckpoint,MF_BYCOMMAND|((playing&&saveEnabled&&checkpointSaveRequestId.empty()&&!connectionFailed)?MF_ENABLED:MF_GRAYED));' in windows
assert 'inspectProjectSaveSlotsInScope(d.ctx, d.project, op.SaveRequestID, savegame.ScopePlayer)' in runtime
assert 'playerAutoSaveSlotRevision(&snapshot)' in runtime and 'SaveSlot: "auto"' in runtime

assert '@[@"이어 하기", @"continueGame:", @""]' in macos
assert '@[@"현재 지점 저장", @"saveCurrentCheckpoint:", @""]' in macos
assert 'if (item.action == @selector(saveCurrentCheckpoint:))' in macos and '!_checkpointSaveRequestID.length' in macos
assert '_savegameSlotsState[@"savegameContinueAvailable"] boolValue' in macos
assert '@{@"type":@"continueGame"}' in macos
assert '@{@"type":@"checkpointSave", @"saveRequestId":_checkpointSaveRequestID}' in macos

assert 'case "continueGame":' in player
assert 'latestPlayerSaveSlot(&snapshot, d.project.Identity.DataVersion)' in runtime
assert 'd.beginSavegameSlotLoad(desktopInput{Type: "savegameSlotLoad"' in runtime
assert 'state["savegameContinueAvailable"] = d.savegameContinueAvailable' in desktop

print("PASS: macOS and Windows player menus route checkpoint save and Continue through the revision-checked player save path")
