"""Keep PCM WAV project assets connected to their authoring and preview paths."""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def read(path):
    return (ROOT / path).read_text(encoding="utf-8")


assets = read("internal/studio/assets.go")
wav = read("internal/studio/audio_wav.go")
version = read("internal/studio/game_ui.go")
project = read("internal/studio/levels.go")
runtime = read("internal/studio/game_runtime_project.go")
content = read("internal/studio/savegame_content.go")
mac_studio = read("native/desktop/macos/Studio.m")
mac_assets = read("native/desktop/macos/ProjectAssets.m")
mac_assets_header = read("native/desktop/macos/ProjectAssets.h")
mac_workspace = read("native/desktop/macos/LevelWorkspace.m")
windows = read("native/desktop/windows/main.cpp")
windows_assets = read("native/desktop/windows/asset_library.cpp")
windows_header = read("native/desktop/windows/asset_library.hpp")
windows_build = read("tools/build_windows_desktop.py")

assert 'case ".wav":' in assets and 'inspectProjectWAV(wav)' in assets
assert 'scene.addAudioAsset(string(name), audioWAV)' in assets and 'replacing.AudioWAV = audioWAV' in assets
assert 'func inspectProjectWAV' in wav and 'binary.LittleEndian' in wav
assert 'gameProjectAudioAssetsVersion        = 23' in version
assert 'projectHasAudioAssets' in project and '프로젝트 형식 23' in project
assert 'asset.assetKind() != "audio"' in runtime
assert 'asset["kind"] == "audio"' in content

assert '@[ @"png", @"wav", @"obj", @"gltf", @"glb" ]' in mac_studio
assert 'VRProjectWAVInfo' in mac_assets and 'NSSound alloc' in mac_assets
assert '[[NSSound alloc] initWithData:data]' in mac_assets
assert 'initWithData:data byReference:' not in mac_assets
assert '@property(nonatomic, copy) void (^message)(NSString *message);' in mac_assets_header
assert '_projectAssets.message = ^(NSString *message) { [weakSelf status:message]; };' in mac_workspace
assert 'self.message(@"PCM WAV 미리듣기를 열지 못했습니다.")' in mac_assets
assert 'self.message(@"PCM WAV 미리듣기를 시작하지 못했습니다.")' in mac_assets
assert 'library-audio-play' in mac_assets and 'library-audio-stop' in mac_assets
assert 'audio ? @[ @"wav" ]' in mac_assets
assert 'PCM WAV · %lu Hz ·' in mac_assets
assert '[_projectAssets stopAudioPreview]' in mac_studio

assert 'L"*.png;*.wav;*.obj;*.gltf;*.glb"' in windows
assert 'LibraryAudioPlay = 247' in windows
assert 'SND_MEMORY | SND_ASYNC | SND_NODEFAULT' in windows_assets
assert 'void AssetLibrary::stopAudioPreview()' in windows_assets
assert 'std::vector<uint8_t> audioBytes' in windows_header
assert 'wavSummary(*asset)' in windows_assets and 'audioDurationMS = durationMS' in windows_assets
assert 'SetTimer(mainWindow, AudioPreviewTimer, library.audioDurationMS + 100' in windows
assert 'if (wp == AudioPreviewTimer)' in windows
assert '"-lwinmm"' in windows_build

print("PASS: bounded WAV project assets are stored and previewed by both native hosts")
