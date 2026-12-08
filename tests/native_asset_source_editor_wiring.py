"""Keep the end-to-end native OBJ source editor wired on both desktop hosts."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

def read(path):
    return (ROOT / path).read_text(encoding="utf-8")


desktop = read("internal/studio/desktop.go")
worker = read("internal/studio/desktop_edits.go")
project = read("internal/studio/desktop_project.go")
mac_studio = read("native/desktop/macos/Studio.m")
mac_assets = read("native/desktop/macos/ProjectAssets.m")
windows = read("native/desktop/windows/main.cpp")
windows_library = read("native/desktop/windows/asset_library.hpp")

assert 'state["assetSourceIds"] = sourceIDs' in desktop
assert '"type": "assetSourceEditor"' in desktop
assert '"type": "assetSourceSaved"' in desktop
assert 'case "assetSourceEdit":' in worker
assert '"kind": "obj", "text": op.SourceText' in worker
assert '"assetSourceEdit"' in project

assert 'sourceIDs:_assetSourceIDs' in mac_studio
assert 'if ([command[@"type"] isEqual:@"assetSourceGet"])' in mac_studio
assert '"assetSourceEdit"' not in mac_studio.split('if ([command[@"type"] isEqual:@"assetSourceGet"])', 1)[1].split('} else {', 1)[0]
assert 'receiveSourceEditorPacket:' in mac_studio
assert 'receiveSourceSavedPacket:' in mac_studio
assert 'receiveSourceNotice:' in mac_studio
assert 'OBJ 원본 편집…' in mac_assets and '검증 후 적용' in mac_assets
assert '_sourceTextView.editable = NO' in mac_assets
assert '@"baseProjectRevision" : _sourceRevision' in mac_assets

assert 'source{},' in windows_library
assert 'OBJ 원본 편집…' in windows
assert 'Form::AssetSource' in windows
assert '"assetSourceGet"' in windows and '"assetSourceEdit"' in windows
assert 'type == "assetSourceSaved"' in windows
assert 'assetSourceSavePending' in windows

print("PASS: OBJ source read/edit/apply/error flow is wired in macOS and Windows Studio")
