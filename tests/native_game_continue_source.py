"""Source contract for resuming the latest player save from both native players."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
windows = (ROOT / "native/desktop/windows/player.cpp").read_text()
macos = (ROOT / "native/desktop/macos/GamePlayer.m").read_text()
player = (ROOT / "internal/studio/player.go").read_text()
runtime = (ROOT / "internal/studio/desktop_savegame_runtime.go").read_text()
desktop = (ROOT / "internal/studio/desktop.go").read_text()

assert 'L"이어 하기"' in windows
assert 'ContinueGame,MF_BYCOMMAND|((!playing&&data.value("savegameContinueAvailable",false))?MF_ENABLED:MF_GRAYED)' in windows
assert 'case ContinueGame: if(!playing&&playerState.value("savegameContinueAvailable",false))transport.send({{"type","continueGame"}}); break;' in windows

assert '@[@"이어 하기", @"continueGame:", @""]' in macos
assert '_savegameSlotsState[@"savegameContinueAvailable"] boolValue' in macos
assert '@{@"type":@"continueGame"}' in macos

assert 'case "continueGame":' in player
assert 'latestPlayerSaveSlot(&snapshot, d.project.Identity.DataVersion)' in runtime
assert 'd.beginSavegameSlotLoad(desktopInput{Type: "savegameSlotLoad"' in runtime
assert 'state["savegameContinueAvailable"] = d.savegameContinueAvailable' in desktop

print("PASS: macOS and Windows player menus route Continue to the checked latest-save loader")
