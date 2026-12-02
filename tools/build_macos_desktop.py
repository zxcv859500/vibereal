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
    for name in ["main.m", "Studio.m", "GamePlayer.m", "NativeExport.m", "LevelWorkspace.m", "LevelEditing.m", "ProjectLevels.m", "WorkspaceChrome.m", "ProjectAssets.m", "PrefabEditor.m", "ProjectPrefabs.m", "PrefabEditing.m", "BehaviorForms.m", "ComponentEditor.m", "LogicEditor.m", "ExpressionEditor.m", "ActorRequirements.m", "BehaviorValidation.m", "ActionTree.m", "FunctionEditor.m", "BehaviorEditing.m", "ModelThumbnail.mm", "HostBridge.m", "HostBridgeJSON.m", "ConnectionFailure.m", "Viewport.mm"]:
        out = stage / f"{name}-{arch}.o"
        cmd = ["xcrun", "clang", "-isysroot", str(sdk), "-arch", arch, "-mmacosx-version-min=12.0",
               "-fobjc-arc", "-O2", "-Wno-deprecated-declarations"]
        if name.endswith(".mm"):
            cmd.extend(["-std=c++17", "-isystem", str(sdk / "usr/include/c++/v1")])
        subprocess.run(cmd + ["-c", str(source / name), "-o", str(out)], check=True)
        objects.append(out)
    binary = stage / f"studio-{arch}"
    subprocess.run(["xcrun", "clang++", "-isysroot", str(sdk), "-arch", arch, "-mmacosx-version-min=12.0",
                    *objects, "-Xlinker", "-sectcreate", "-Xlinker", "__TEXT", "-Xlinker", "__vractors",
                    "-Xlinker", str(root / "native/desktop/assets/actor-previews.bmp"), "-framework", "AppKit", "-framework", "QuartzCore", "-framework", "MetalKit",
                    "-framework", "Metal", "-framework", "OpenGL", "-o", binary], check=True)
    slices.append(binary)
output = root / "native/bin/macos/studio"
subprocess.run(["lipo", "-create", *slices, "-output", output], check=True)
subprocess.run(["codesign", "-f", "-s", "-", output], check=True)
