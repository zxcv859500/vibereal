"""Compile the shared scene tree model and check native outliner wiring."""
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def verify_native_wiring():
    mac_header = (ROOT / "native/desktop/macos/StudioInternal.h").read_text(encoding="utf-8")
    mac_workspace = (ROOT / "native/desktop/macos/LevelWorkspace.m").read_text(encoding="utf-8")
    mac_studio = (ROOT / "native/desktop/macos/Studio.m").read_text(encoding="utf-8")
    windows = (ROOT / "native/desktop/windows/main.cpp").read_text(encoding="utf-8")
    checks = [
        "NSOutlineView *_tree" in mac_header,
        "_tree = [NSOutlineView new]" in mac_workspace,
        "_tree.outlineTableColumn = col" in mac_workspace,
        "outlineView:(NSOutlineView *)outlineView numberOfChildrenOfItem:" in mac_studio,
        "outlineView:(NSOutlineView *)outlineView child:(NSInteger)index ofItem:" in mac_studio,
        "outlineView:(NSOutlineView *)outlineView isItemExpandable:" in mac_studio,
        "outlineViewSelectionDidChange:(NSNotification *)note" in mac_studio,
        "tableViewSelectionDidChange:" not in mac_studio,
        'item == _worldItem ? @"@world"' in mac_studio,
        "Native hierarchy filtering or ancestor expansion failed." in mac_studio,
        "Native outline row selection did not update the inspector." in mac_studio,
        "if (_outlinerInitialized && !_outlinerQuery.length)" in mac_studio,
        "if (preserveCurrentExpansion) _expandedOutlinerIDs = [expandedIDs mutableCopy];" in mac_studio,
        mac_studio.index("if (preserveCurrentExpansion) _expandedOutlinerIDs") < mac_studio.index(
            "if (_outlinerInitialized && normalizedQuery.length)"
        ),
        '[_expandedOutlinerIDs addObject:@"__world"];' in mac_studio,
        "Native hierarchy search did not restore the user's collapsed row." in mac_studio,
        "TreeView_InsertItem" in windows,
        "TVN_SELCHANGEDW" in windows,
        "TVS_HASBUTTONS" in windows,
        "scenehierarchy::build(scene.at(\"objects\"))" in windows,
        "outliner hierarchy search or ancestor expansion failed" in windows,
        "if (outlinerInitialized && outlinerQuery.empty())" in windows,
        "if (preserveCurrentExpansion) outlinerExpandedIDs = expandedIDs;" in windows,
        windows.index("if (preserveCurrentExpansion) outlinerExpandedIDs") < windows.index(
            "if (outlinerInitialized && !query.empty())"
        ),
        'outlinerExpandedIDs.insert("__world");' in windows,
        "outliner search did not restore the user's collapsed hierarchy" in windows,
        'const auto key = id.empty() ? "@world" : id;' in windows,
        'collision["id"] = "__world";' in windows,
        "outliner expansion-key collision fixture did not initialize" in windows,
    ]
    if not all(checks):
        raise AssertionError(f"native hierarchy outliner source wiring failed: {checks}")
    print(f"PASS {len(checks)} native hierarchy outliner source wiring checks")


def main():
    compiler = shutil.which("c++") or shutil.which("g++") or shutil.which("clang++")
    if compiler is None:
        raise RuntimeError("a C++17 compiler is required for the native hierarchy model check")
    with tempfile.TemporaryDirectory(prefix="vibereal-scene-hierarchy-") as temporary:
        binary = Path(temporary) / "native_scene_hierarchy"
        subprocess.run(
            [compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror", "-pedantic-errors",
             str(ROOT / "tests/native_scene_hierarchy.cpp"), "-o", str(binary)],
            cwd=ROOT,
            check=True,
        )
        subprocess.run([str(binary)], cwd=ROOT, check=True)
    verify_native_wiring()


if __name__ == "__main__":
    main()
