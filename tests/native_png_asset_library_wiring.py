"""Keep the portable PNG project asset feature wired across both native hosts."""
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def read(path):
    return (ROOT / path).read_text(encoding="utf-8")


studio = read("internal/studio/assets.go")
project = read("internal/studio/levels.go")
browser = read("internal/studio/browser_project.go")
mac_studio = read("native/desktop/macos/Studio.m")
mac_assets = read("native/desktop/macos/ProjectAssets.m")
windows = read("native/desktop/windows/main.cpp")
windows_assets = read("native/desktop/windows/asset_library.cpp")
windows_header = read("native/desktop/windows/asset_library.hpp")
windows_build = read("tools/build_windows_desktop.py")
mac_thumbnail = read("native/desktop/macos/ModelThumbnail.mm")
mac_build = read("tools/build_macos_desktop.py")
thumbnail = read("native/desktop/shared/mesh_thumbnail.cpp")
usage = read("internal/studio/asset_usage.go")
desktop = read("internal/studio/desktop.go")
dedup = read("internal/studio/asset_deduplicate.go")

assert 'case ".png":' in studio and 'case "assetReimport":' in studio
assert 'replacing.PNG = imagePNG' in studio and 'scene.assetPosition(op.AssetID)' in studio
for limit in (
    r'maxProjectAssetPNGBytes\s*=\s*16\s*<<\s*20',
    r'maxProjectAssetImageCount\s*=\s*64',
    r'maxProjectAssetImageRGBABytes\s*=\s*32\s*<<\s*20',
):
    assert re.search(limit, studio), f"missing PNG project budget: {limit}"
assert 'validateStructure()' in read("internal/studio/project_repair.go")
game_ui = read("internal/studio/game_ui.go")
assert re.search(r'gameProjectTypedAssetsVersion\s*=\s*20', game_ui)
assert re.search(r'gameProjectBaseColorAssetsVersion\s*=\s*21', game_ui)
assert re.search(r'gameProjectAssetBundleFoldersVersion\s*=\s*22', game_ui)
assert '에셋 종류와 PNG 이미지에는 프로젝트 형식 20이 필요합니다.' in project
assert '메시 기본색 이미지 참조에는 프로젝트 형식 21이 필요합니다.' in project
assert 'projectHasUVOrigins' in studio
assert 'validateProjectAssetBundleFolder' in studio
assert '"assetStorageFolderSet"' in read("internal/studio/desktop_edits.go")
assert 'return d.editObject(op)' in desktop.split('if op.Type == "assetStorageFolderSet"', 1)[1].split('if op.Type == "assetDeduplicate"', 1)[0]
assert '"assets/" + asset.BundleFolder + "/" + asset.ID + ".json"' in read("internal/studio/project_bundle.go")
assert '"sources/" + folder + "/" + id + ".obj"' in read("internal/studio/project_bundle.go")
assert 'bundleFolder' in read("web/scene/format.js")
assert 'inspectGameUIPNG(a.PNG)' in studio
assert 'scene.Assets = append([]Asset(nil), project.Assets...)' in browser
assert 'projectHasImageAssets' not in browser

assert '@[ @"png", @"wav", @"obj", @"gltf", @"glb" ]' in mac_studio
assert '@[ @"png" ]' in mac_assets
assert 'initWithBase64EncodedString:png' in mac_assets
assert 'enabled && !image' in mac_assets

assert 'L"*.png;*.wav;*.obj;*.gltf;*.glb"' in windows
assert 'CreateDecoderFromStream' in windows_assets
assert 'CLSID_WICImagingFactory' in windows_assets
assert 'bool placeable{}' in windows_header
assert 'library.placeable' in windows
assert '-lwindowscodecs' in windows_build

assert 'func (p GameProject) assetUsageDocument(assetID string)' in usage
assert 'maxAssetUsageDetails = 128' in usage
assert 'PrefabInstances' in usage and 'BaseColorImageID == assetID' in usage
assert 'case "assetUsageGet":' in desktop and '"type": "document"' in desktop
assert '@"type" : @"assetUsageGet"' in mac_assets and '@"library-usage"' in mac_assets
assert 'LibraryUsage = 243' in windows and '"type", "assetUsageGet"' in windows
assert 'usageDetails{}' in windows_header and 'library.usageDetails' in windows
assert 'place(library.usageDetails, dataX + dataW - 110, y + 1, 110, 24)' in windows
assert 'dockHeight = std::clamp(h / 4, 189, 225);' in windows
assert 'int l = left + 13, y = dockY + 41, bodyH = dockHeight - 52;' in windows
assert 'place(library.source, dataX, y + 85, 103, 24)' in windows
assert 'place(library.remove, dataX + 107, y + 85, 46, 24)' in windows
assert 'dockHeight = std::clamp(h / 4, 189, 225);' in windows
minimum_asset_body = 217 - 52
assert 141 + 24 <= minimum_asset_body, "storage-folder action must fit the minimum content dock"

assert 'func (p GameProject) projectAssetDedupSummaries()' in dedup
assert 'bytes.Equal(group.content, canonical)' in dedup, "hash matches must be confirmed against exact content"
assert 'DuplicateCount int' in dedup and 'DuplicateIDs []string' not in dedup
assert 'func rewriteAssetReferenceFields' in dedup and 'assetSources' in dedup
assert 'op.Type == "assetDeduplicate"' in desktop and 'BaseProjectRevision != d.projectRevision' in desktop
assert '"assetDedup": d.assetDedupState()' in desktop
assert 'assetDeduplicate' in read("internal/studio/desktop_project.go")
assert 'dedupInfo:(NSDictionary *)dedupInfo' in read("native/desktop/macos/ProjectAssets.h")
assert '@"type" : @"assetDeduplicate"' in mac_assets
assert 'assetStorageFolderSet' in mac_assets and 'moveSelectedToBundleFolder:' in mac_assets
assert '프로젝트 폴더 이동…' in mac_assets and '원본 파일 경로는 저장하지 않습니다.' in mac_assets
assert 'NSString *revision = [_projectRevision copy];' in mac_assets
assert '@"baseProjectRevision" : revision' in mac_assets
assert 'duplicateCount' in mac_assets and 'duplicateIds' not in mac_assets
assert 'baseColorPNG' in mac_assets and 'normalPNG' in mac_assets and 'metalRoughnessPNG' in mac_assets
assert 'roughness' in mac_assets and 'metalness' in mac_assets and 'alphaMode' in mac_assets
assert 'VRModelThumbnail(' in mac_thumbnail and 'meshthumbnail::render' in mac_thumbnail
assert 'cancelled && cancelled()' in mac_thumbnail
assert 'model["name"]' in mac_thumbnail
assert 'model["normals"]' in mac_thumbnail
assert 'mesh_thumbnail.cpp' in mac_build and 'mesh_thumbnail.cpp' in windows_build
assert 'meshthumbnail::render' in windows_assets
assert all(field in windows_assets for field in (
    '_assetLibraryTexturePNG', '_assetLibraryNormalPNG', '_assetLibraryMetalRoughnessPNG',
    '_assetLibraryUVOrigin', 'material.roughness', 'material.metalness', 'material.alphaMode',
))
assert 'gameuipaint::decodeImage(job, retainedPixelBytes, false)' in thumbnail
assert 'uvOrigin == "top-left"' in thumbnail and 'texV = 1 - texV' in thumbnail
assert 'legacyTopLeftOrigin(model)' in thumbnail
assert '_assetLibraryUVOrigin"] = asset->value("uvOrigin", std::string{});' in windows_assets
assert 'LibraryDeduplicate = 244' in windows and '"type", "assetDeduplicate"' in windows
assert 'LibraryFolder = 246' in windows and '"type", "assetStorageFolderSet"' in windows
assert 'Form::AssetFolder' in windows and '프로젝트 폴더 이동…' in windows
assert 'picker->SetOkButtonLabel(L"프로젝트에 복사")' in windows
assert 'dockHeight = std::max(dockHeight, 217);' in windows
assert 'library.dedup = state.value("assetDedup"' in windows
assert 'duplicateCount' in windows_assets and 'duplicateIds' not in windows_assets
assert 'const int deduplicateWidth = 100;' in windows
assert 'L"OBJ 원본도 함께 갱신' in windows_assets or 'OBJ 원본' in windows
windows_deduplicate = windows.split("case LibraryDeduplicate:", 1)[1].split("case LibraryBaseColor:", 1)[0]
assert windows_deduplicate.index('const auto revision = state.value("projectRevision"') < windows_deduplicate.index("MessageBoxW")
assert '{"assetId", selectedAssetID}' in windows_deduplicate
assert '{"baseProjectRevision", revision}' in windows_deduplicate

replace = read("internal/studio/asset_replace.go")
replace_tests = read("internal/studio/asset_replace_test.go")
assert 'op.Type == "assetReplaceAndDelete"' in desktop
assert 'op.ReplacementAssetID' in desktop and 'BaseProjectRevision != d.projectRevision' in desktop
assert 'same-kind' in replace and 'rewriteAssetReferenceFields' in replace
assert 'assetSources' in replace and 'candidate.validate()' in replace
assert 'TestAssetReplaceAndDeleteRewritesMeshReferencesAcrossProjectAndSupportsUndo' in replace_tests
assert 'TestAssetReplaceAndDeleteRewritesBaseColorDependencies' in replace_tests
assert 'replacementAssetId' in read("internal/studio/desktop.go")
assert '@"type" : @"assetReplaceAndDelete"' in mac_assets
assert '@"replacementAssetId" : replacementID' in mac_assets
assert '@"baseProjectRevision" : revision' in mac_assets
assert 'static NSString *VRProjectAssetKind(NSDictionary *asset)' in mac_assets
assert 'return kind.length ? kind : @"mesh";' in mac_assets
assert '[VRProjectAssetKind(candidate) isEqual:assetKind]' in mac_assets
assert '[VRProjectAssetKind(candidate) isEqual:kind]' in mac_assets
assert 'LibraryReplaceReferences = 245' in windows and 'replaceReferences' in windows_assets
assert 'assetReplaceAndDelete' in windows and 'replacementAssetId' in windows
assert '{"baseProjectRevision", revision}' in windows
assert 'replacementCount' in windows_assets and 'library.replacementCount > 0' in windows
assert 'std::string AssetLibrary::normalizedKind(const Json &asset)' in windows_assets
assert 'return kind.empty() ? "mesh" : kind;' in windows_assets
assert 'normalizedKind(candidate) == selectedKind' in windows_assets
assert 'AssetLibrary::normalizedKind(*selectedAsset)' in windows
assert 'AssetLibrary::normalizedKind(candidate) != selectedKind' in windows
replace_handler = windows.split("case LibraryReplaceReferences:", 1)[1].split("case LibraryBaseColor:", 1)[0]
assert replace_handler.index('const auto revision = state.value("projectRevision"') < replace_handler.index('TrackPopupMenu')
assert '{"assetId", selectedAssetID}' in replace_handler
assert '{"replacementAssetId", replacement.first}' in replace_handler
assert 'dockHeight = std::clamp(h / 4, 189, 225);' in windows

print("PASS: PNG asset-library source wiring assertions")
