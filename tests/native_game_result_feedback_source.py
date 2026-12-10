"""Source contract for explicit terminal result feedback in native players."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
windows = (ROOT / "native/desktop/windows/player.cpp").read_text()
macos = (ROOT / "native/desktop/macos/GamePlayer.m").read_text()

assert 'const auto mode=state.value("mode",std::string{});' in windows
assert 'mode=="won"?std::wstring(L"목표 달성")' in windows
assert 'mode=="lost"?std::wstring(L"다시 도전")' in windows
assert 'if(mode!="won"&&mode!="lost"&&state.contains("remaining")' in windows
assert 'SetWindowTextW(progress, L"");' in windows
assert 'if(viewport&&viewport->runtimeUIEnabled()){SetWindowTextW(progress,L"");viewport->runtimeUIIntent("restart");return;}' in windows

assert "- (void)updateGameStatus:(NSDictionary *)status;" in macos
assert '_gameResultMode=terminal?mode:@"";' in macos
assert '_score.hidden=ui&&!_gameResultMode.length;' in macos
assert '_score.stringValue=won?@"목표 달성":@"다시 도전";' in macos
assert '_gameResultMode=@"";' in macos
assert '[player updateGameStatus:status];' in macos
assert '[self updateGameStatus:status];' in macos

print("PASS: both native players show stable win/loss feedback and keep built-in progress for active play")
