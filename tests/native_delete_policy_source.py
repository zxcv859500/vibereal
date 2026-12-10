"""Source contract for native actor removal controls unavailable on Linux."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
windows = (ROOT / "native/desktop/windows/main.cpp").read_text()
macos = (ROOT / "native/desktop/macos/Studio.m").read_text()

assert "const auto exitCount = std::count_if(objects.begin(), objects.end(), hasExitRole);" in windows
assert "custom || !controller" in windows and "custom || !selectedExit || exitCount > 1" in windows
assert "exitCount++" in macos
assert "custom || !controller" in macos and "custom || !exit || exitCount > 1" in macos

print("PASS: native remove controls preserve a built-in scene's final controller and exit while custom mode can remove them")
