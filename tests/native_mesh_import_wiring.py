"""Keep static mesh import reachable from both native project asset drawers."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

def read(path):
    return (ROOT / path).read_text(encoding="utf-8")


mac_studio = read("native/desktop/macos/Studio.m")
mac_assets = read("native/desktop/macos/ProjectAssets.m")
mac_workspace = read("native/desktop/macos/LevelWorkspace.m")
windows = read("native/desktop/windows/main.cpp")
windows_library = read("native/desktop/windows/asset_library.cpp")
desktop = read("internal/studio/assets.go")
edits = read("internal/studio/desktop_edits.go")
gltf = read("internal/studio/gltf.go")
browser = read("web/editor.js")

assert '[type isEqual:@"assetImport"]' in mac_studio
assert '@[ @"png", @"wav", @"obj", @"gltf", @"glb" ]' in mac_studio
assert '@[ @"obj", @"gltf", @"glb" ]' in mac_assets
assert '"에셋 가져오기…"' in mac_workspace
assert 'L"*.obj;*.gltf;*.glb"' in windows
assert 'L"에셋 가져오기"' in windows
assert 'PNG 이미지나 OBJ, glTF, GLB 모델을 가져와 프로젝트에 추가하세요.' in windows_library

assert 'func (d *desktop) importModelWithSource' in desktop
assert 'case ".gltf", ".glb":' in desktop
assert 'importGLTFAsset(ctx, op.Path, string(name))' in desktop
assert 'case "obj", "assetImport", "assetReimport":' in edits
assert 'func readGLTFRelativeBuffer' in gltf
assert 'filepath.Rel(root, resolved)' in gltf
assert 'delete model.normals' in browser and 'delete model.texcoords' in browser

print("PASS: OBJ, glTF and GLB are wired into both native project asset drawers")
