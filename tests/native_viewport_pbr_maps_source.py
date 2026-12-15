"""Portable source guards for authoring-viewport PBR texture-map routing.

Cloud Linux cannot compile the AppKit/Metal or Win32/D3D11 hosts. These checks
cover protocol negotiation, editor mesh baking, bounded PNG resolution, and
native source routing; they do not claim GPU rendering or device acceptance.
"""
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[1]


class NativeViewportPBRMapsSource(unittest.TestCase):
    def test_editor_bake_and_host_resolve_pbr_maps(self):
        mesh = (ROOT / "web/runtime/mesh.js").read_text()
        art = (ROOT / "web/render/art.js").read_text()
        desktop = (ROOT / "internal/studio/desktop.go").read_text()
        features = (ROOT / "internal/studio/desktop_transport.go").read_text()
        self.assertIn('"mesh.pbr.textureMaps.v1"', features)
        self.assertIn("normalImageId", mesh)
        self.assertIn("metalRoughnessImageId", mesh)
        self.assertIn("values[next++]=uv.getX(i)", mesh)
        self.assertIn("new Float32Array(count * (textured?11:6))", mesh)
        self.assertIn("imageMaterial.map||imageMaterial.normalMap||imageMaterial.roughnessMap||imageMaterial.metalnessMap", art)
        self.assertIn("func (m *meshResult) resolveTextures", desktop)
        self.assertIn("gameuipng.Inspect(image.PNG)", desktop)
        self.assertIn("len(m.Textures) > 128", desktop)
        self.assertIn('resourceKey := texture.colorSpace + "\\x00" + texture.id', desktop)
        self.assertIn("residentTextureBytes > enginewire.MaxRuntimeTextureRGBABytes", desktop)
        self.assertIn('packet["textures"] = r.mesh.Textures', desktop)
        self.assertIn("d.notice(strings.Join(r.mesh.Warnings", desktop)

    def test_native_edit_mesh_accepts_catalog_and_renders_maps(self):
        mac_transport = (ROOT / "native/desktop/macos/HostBridge.m").read_text()
        mac_viewport = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        win_transport = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        win_viewport = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
        for source in (mac_transport, win_transport):
            self.assertIn("mesh.pbr.textureMaps.v1", source)
            self.assertIn("editorPBR", source)
            self.assertIn("normalTextureId", source)
            self.assertIn("metalRoughnessTextureId", source)
            self.assertIn("uvOrigin", source)
        self.assertIn("editorPBR = [type isEqual:@\"mesh\"]", mac_transport)
        self.assertIn('const bool editorPBR=packet.data.at(\"type\")==\"mesh\"', win_transport)
        self.assertIn("d.normalTextureID=normalTextureID", mac_viewport)
        self.assertIn("d.metalRoughnessTextureID=metalRoughnessTextureID", mac_viewport)
        self.assertIn("part.normalTexture||part.metalRoughnessTexture", win_viewport)
        self.assertIn("s->textureViews[i][0].Get()", win_viewport)
        self.assertIn("part.normalTexture", win_viewport)
        self.assertIn("part.metalRoughnessTexture", win_viewport)
        self.assertIn("OpenGL 1.1 편집 뷰포트는 기본색 맵만 표시합니다.", win_viewport)

    def test_linear_map_roles_share_native_texture_uploads(self):
        mac_viewport = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        win_viewport = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
        self.assertEqual(mac_viewport.count('role==0?@"baseColor":@"linear"'), 2)
        self.assertIn('std::string(role==0?"base:":"linear:")+textureIDs[role]', win_viewport)

    def test_native_test_peers_advertise_all_required_pbr_features(self):
        peers = (
            "native_pipe.py", "native_properties_windows.py", "native_timeline_macos.py",
            "native_timeline_windows.py", "native_transform_windows.py", "native_transport_macos.py",
        )
        required = (
            "mesh.pbr.textureMaps.v1", "runtime.pbr.baseColorTexture.v1",
            "mesh.pbr.alphaMode.v1", "runtime.pbr.normalMap.v1", "runtime.pbr.metalRoughnessMap.v1",
        )
        for peer in peers:
            source = (ROOT / "tests" / peer).read_text()
            for feature in required:
                self.assertIn(feature, source, f"{peer} omits {feature}")


if __name__ == "__main__":
    unittest.main()
