"""Keep asset provenance editing and filtering connected on both desktop hosts."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def read(path):
    return (ROOT / path).read_text(encoding="utf-8")


desktop = read("internal/studio/desktop.go")
worker = read("internal/studio/desktop_edits.go")
project = read("internal/studio/desktop_project.go")
assets = read("internal/studio/assets.go")
mac = read("native/desktop/macos/ProjectAssets.m")
windows = read("native/desktop/windows/main.cpp")
windows_library = read("native/desktop/windows/asset_library.cpp")

for field in ("license", "sourceUrl", "creator", "creationTool"):
    assert f'json:"{field}"' in desktop
    assert f'`json:"{field},omitempty"`' in assets
    assert f'asset.value("{field}"' in windows_library
    assert f'asset[@"{field}"]' in mac

assert 'if op.Type == "assetTagsSet" || op.Type == "assetMetadataSet"' in desktop
assert 'case "assetMetadataSet":' in assets
assert 'normalizeProjectAssetProvenance' in assets
assert 'assetMetadataSet' in worker and 'assetMetadataSet' in project
assert '"type", "assetMetadataSet"' in windows
assert '@"type" : @"assetMetadataSet"' in mac
assert 'baseProjectRevision' in windows and '@"baseProjectRevision"' in mac
assert 'Form::AssetMetadata' in windows
assert 'editMetadataSelected:' in mac
assert 'EM_SETLIMITTEXT, 256' in windows
assert 'EM_SETLIMITTEXT, 240' in windows
assert 'EM_SETLIMITTEXT, 2048' in windows

print("PASS: asset tags and provenance editing/search are wired on macOS and Windows Studio")
