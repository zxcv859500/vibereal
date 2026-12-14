"""Compile Windows-native C++ fragments that have portable headers or types."""
from pathlib import Path
import shutil
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]


def source_line(source: str, prefix: str) -> str:
    for line in source.splitlines():
        if line.strip().startswith(prefix):
            return line.strip()
    raise AssertionError(f"source line not found: {prefix}")


def main() -> None:
    compiler = shutil.which("g++") or shutil.which("c++")
    if not compiler:
        raise SystemExit("a C++17 compiler is required")

    player = (ROOT / "native/desktop/windows/player.cpp").read_text()
    width = source_line(player, "LONG width=bounds.right-bounds.left")
    clamp = source_line(player, "if(hasMonitor){width=std::min(width")
    position = source_line(player, "LONG x=old.left+")
    position_clamp = next(
        line.strip() for line in player.splitlines()
        if "x=std::max(monitor.rcWork.left" in line
    )
    set_position = source_line(player, "SetWindowPos(window,nullptr,static_cast<int>(x)")

    editor = (ROOT / "native/desktop/windows/behavior_editor.cpp").read_text()
    field = source_line(editor, "Json field={{\"name\",\"value\"}")
    add_type = source_line(editor, "definitions.push_back(Json{{\"id\",id}")
    with tempfile.TemporaryDirectory(prefix="vibereal-win32-fragments-") as tmp:
        fragment = Path(tmp) / "fragments.cpp"
        fragment.write_text(
            """#include <algorithm>
#include <string>
#include \"native/desktop/windows/vendor/json.hpp\"
using Json = nlohmann::json;
using LONG = long;
struct RECT { LONG left, top, right, bottom; };
struct MONITORINFO { RECT rcWork; };
constexpr unsigned SWP_NOZORDER = 1, SWP_NOACTIVATE = 2;
void SetWindowPos(void *, void *, int, int, int, int, unsigned) {}
int main() {
    void *window = nullptr;
    RECT bounds{0, 0, 1280, 720}, old{0, 0, 800, 600};
    MONITORINFO monitor{{0, 0, 1600, 900}};
    bool hasMonitor = true;
"""
            + f"    {width}\n    {clamp}\n    {position}\n    {position_clamp}\n    {set_position}\n"
            + """    std::string id = \"component-1\";
"""
            + f"    {field}\n    Json definitions = Json::array();\n    {add_type}\n"
            + "    return 0;\n}\n",
            encoding="utf-8",
        )
        subprocess.run(
            [compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror", "-pedantic-errors",
             "-fsyntax-only", "-I", str(ROOT), str(fragment)],
            check=True,
            cwd=ROOT,
        )
    print("PASS: Windows window geometry and component-type C++ fragments compile")


if __name__ == "__main__":
    main()
