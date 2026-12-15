from pathlib import Path
import re
import runpy
import tempfile

ROOT = Path(__file__).resolve().parents[1]
engine = (ROOT / "web/engine.js").read_text(encoding="utf-8")
editor = (ROOT / "web/editor.js").read_text(encoding="utf-8")
graphics = (ROOT / "internal/studio/graphics.go").read_text(encoding="utf-8")
viewer = (ROOT / "native/viewer.c").read_text(encoding="utf-8")
smoke = (ROOT / "tools/verify_native.py").read_text(encoding="utf-8")
smoke_helpers = runpy.run_path(str(ROOT / "tools/verify_native.py"))
native_builder = (ROOT / "tools/native.py").read_text(encoding="utf-8")

assert re.search(r"#define FRAME_VERSION 2\.0f", viewer)
assert re.search(r"#define FRAME_HEADER_FLOATS 33\b", viewer)
assert re.search(r"#define FRAME_VERTEX_FLOATS 13\b", viewer)
assert re.search(r"nativeFrameHeaderBytes\s*=\s*33\s*\*\s*4", graphics)
assert re.search(r"nativeFrameVertexBytes\s*=\s*13\s*\*\s*4", graphics)
assert re.search(r"nativeFrameVersion\s*=\s*float32\(2\)", graphics)
assert "PreviewProtocolVersion" in graphics and "validFrame(b, nativebin.PreviewProtocolVersion())" in graphics
assert re.search(r"header=new Float32Array\(33\)", engine) and "header[32]=2" in engine
assert re.search(r"header\.length\s*!==\s*33\s*\|\|\s*header\[32\]\s*!==\s*2", editor)
assert "vertices[cursor++]=pbrMaterial?roughness:1" in engine
assert "vertices[cursor++]=pbrMaterial?metalness:0" in engine
assert "vertices[cursor++]=normal.x;vertices[cursor++]=normal.y;vertices[cursor++]=normal.z" in engine

shader_source = viewer.split("static sg_shader_desc shader_desc", 1)[1]
for backend in ("SOKOL_METAL", "SOKOL_D3D11"):
    marker = f"#if defined({backend})" if backend == "SOKOL_METAL" else f"#elif defined({backend})"
    section = shader_source.split(marker, 1)[1]
    section = section.split("#elif defined(" if backend == "SOKOL_METAL" else "#else", 1)[0]
    assert "[[attribute(6)]]" in section or "hlsl_sem_index = 3" in section
    assert "pbr<0.5" in section or "v.pbr<0.5" in section
    assert "rough" in section and "metal" in section

glsl = shader_source.split("#else\n    shader.attrs[0].glsl_name", 1)[1]
assert "layout(location=6) in float fog" in glsl
assert "materialRoughness" in glsl and "materialMetalness" in glsl and "materialPbr" in glsl
assert "sg_apply_uniforms(0" in viewer and ".size=sizeof(uniforms)" in viewer
assert "struct Params" in viewer and "float4 fog_color" in viewer
assert "view_matrix(float out[16], float camera_position[4])" in viewer
assert "rotation[column*4+row]*(state.uniforms.camera_pos[row]-state.pivot[row])" in viewer
assert "memcpy(uniforms.camera_pos,camera_position,sizeof(camera_position))" in viewer
assert 'write_text("2\\n",encoding="ascii")' in native_builder
for platform in ("macos", "windows-amd64", "windows-arm64"):
    assert (ROOT / f"native/bin/{platform}/preview-protocol").read_text(encoding="ascii").strip() == "1"
legacy_frame = smoke_helpers["smoke_frame"](1)
v2_frame = smoke_helpers["smoke_frame"](2)
assert len(legacy_frame) == 37 * 4 and len(v2_frame) == 72 * 4
assert smoke_helpers["preview_protocol"](ROOT / "native/bin/macos") == 1
assert smoke_helpers["preview_protocol"](ROOT / "native/bin/windows-amd64") == 1
with tempfile.TemporaryDirectory() as directory:
    marker_folder = Path(directory)
    (marker_folder / "preview-protocol").write_text("2\n", encoding="ascii")
    assert smoke_helpers["preview_protocol"](marker_folder) == 2
assert "smoke_frame(preview_protocol(folder))" in smoke
assert "struct.pack(\"<37f\"" in smoke and "struct.pack(\"<72f\"" in smoke
assert "raise ValueError(f\"unsupported native preview protocol {protocol}\")" in smoke

print("native viewer PBR v2 packet/shader source contract: PASS")
