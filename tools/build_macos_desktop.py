"""Build and ad-hoc sign the universal AppKit studio embedded by the Go host."""
from pathlib import Path
import subprocess

root = Path(__file__).resolve().parents[1]
source = root / "native/desktop/macos"
stage = root / "build/native/desktop-macos"
stage.mkdir(parents=True, exist_ok=True)
sdk = Path(subprocess.check_output(["xcrun", "--sdk", "macosx", "--show-sdk-path"], text=True).strip())
slices = []
for arch in ["arm64", "x86_64"]:
    objects = []
    for name in ["main.m", "Studio.m", "GamePlayer.m", "RuntimeAudio.mm", "NativeExport.m", "ProjectReleaseDraft.mm", "ProjectReleaseEditor.m", "ReleaseEditing.m", "ProjectSaveDraft.mm", "ProjectSaveEditor.m", "SaveEditing.m", "SavegameSlotsEditor.mm", "SavegameSlots.m", "ProjectGenerationsEditor.mm", "ProjectGenerations.m", "LevelWorkspace.m", "LevelEditing.m", "ProjectLevels.m", "WorkspaceChrome.m", "ProjectAssets.m", "PrefabEditor.m", "ProjectPrefabs.m", "PrefabEditing.m", "GameUIDraft.m", "GameUIValues.m", "GameUIForms.m", "GameUIActions.m", "GameUIActionEditor.m", "GameUICanvas.mm", "GameUIRaster.mm", "GameUIGPU.mm", "GameUIRenderPass.mm", "GameUIPreparation.mm", "GameUIRuntime.mm", "GameUIImageLibrary.m", "GameUIDesigner.m", "GameUIEditing.m", "BehaviorForms.m", "ComponentEditor.m", "ComponentTypesEditor.m", "LogicEditor.m", "ExpressionEditor.m", "ActorRequirements.m", "BehaviorValidation.m", "ActionTree.m", "SpawnForm.m", "FunctionEditor.m", "BehaviorEditing.m", "ModelThumbnail.mm", "HostBridge.m", "HostBridgeJSON.m", "ConnectionFailure.m", "RuntimeRender.mm", "GraphicsRecovery.m", "Viewport.mm", "../shared/mesh_thumbnail.cpp", "../shared/game_ui_paint.cpp", "../shared/game_ui_png.cpp", "../shared/game_ui_interaction.cpp", "../shared/game_ui_budget.cpp", "../shared/game_ui_scheduler.cpp", "../shared/game_ui_runtime.cpp"]:
        cmd = ["xcrun", "clang", "-isysroot", str(sdk), "-arch", arch, "-mmacosx-version-min=12.0",
               "-fobjc-arc", "-O2", "-Wno-deprecated-declarations"]
        if name.endswith((".mm", ".cpp")):
            cmd.extend(["-std=c++17", "-isystem", str(sdk / "usr/include/c++/v1")])
        out = stage / f"{Path(name).name}-{arch}.o"
        subprocess.run(cmd + ["-c", str(source / name), "-o", str(out)], check=True)
        objects.append(out)
    binary = stage / f"studio-{arch}"
    subprocess.run(["xcrun", "clang++", "-isysroot", str(sdk), "-arch", arch, "-mmacosx-version-min=12.0",
                    *objects, "-Xlinker", "-sectcreate", "-Xlinker", "__TEXT", "-Xlinker", "__vractors",
                    "-Xlinker", str(root / "native/desktop/assets/actor-previews.bmp"), "-framework", "AppKit", "-framework", "QuartzCore", "-framework", "MetalKit",
                    "-Xlinker", "-sectcreate", "-Xlinker", "__TEXT", "-Xlinker", "__vrfont", "-Xlinker", str(root / "native/desktop/windows/vendor/nanumgothic/NanumGothic-Regular.ttf"),
                    "-framework", "Metal", "-framework", "OpenGL", "-framework", "CoreText", "-framework", "CoreGraphics", "-framework", "ImageIO", "-framework", "AudioToolbox", "-framework", "CoreAudio", "-o", binary], check=True)
    slices.append(binary)
output = root / "native/bin/macos/studio"
subprocess.run(["lipo", "-create", *slices, "-output", output], check=True)
subprocess.run(["codesign", "-f", "-s", "-", output], check=True)
