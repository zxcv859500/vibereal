"""Source checks for native editor viewport alpha paths.

Cloud Linux verifies shared ordering and actual editor baking, but cannot run
AppKit/Metal, Windows D3D11, or the legacy Win32 OpenGL 1.1 presentation path.
"""
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]


class NativeViewportAlphaSource(unittest.TestCase):
    def test_mesh_bake_sends_alpha_contract_and_no_longer_drops_alpha_maps(self):
        mesh = (ROOT / "web/runtime/mesh.js").read_text()
        test = (ROOT / "tests/project_base_color_rendering.test.cjs").read_text()
        self.assertIn("pbr={roughness,metalness}", mesh)
        self.assertIn("if(viewportAlphaSupported)", mesh)
        self.assertIn("pbr.alphaCutoff=sourceAsset?.alphaCutoff??0.5", mesh)
        self.assertIn("!viewportAlphaSupported", mesh)
        self.assertIn("이 네이티브 호스트에서 지원되지 않아 불투명 재질로 표시합니다", mesh)
        self.assertIn("native editor mesh bake preserves MASK cutoff and BLEND mode", test)

    def test_host_protocol_rejects_bad_alpha_and_preserves_player_scope(self):
        go_transport = (ROOT / "internal/studio/desktop_transport.go").read_text()
        enginechild = (ROOT / "internal/enginechild/vm.go").read_text()
        desktop = (ROOT / "internal/studio/desktop.go").read_text()
        mac_features = (ROOT / "native/desktop/macos/HostBridge.m").read_text()
        windows_features = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        mac = (ROOT / "native/desktop/macos/HostBridge.m").read_text()
        windows = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        self.assertIn('const desktopViewportAlphaFeature = "mesh.pbr.alphaMode.v1"', go_transport)
        self.assertIn("viewportAlpha := seen[desktopViewportAlphaFeature]", go_transport)
        self.assertIn("viewportAlphaSupported", desktop)
        self.assertIn("r.viewportAlphaSupported", enginechild)
        self.assertIn('@"mesh.pbr.alphaMode.v1"', mac_features)
        self.assertIn('"mesh.pbr.alphaMode.v1"', windows_features)
        self.assertIn("hasAlphaMode", mac)
        self.assertIn("!editorPBR && ![alphaMode isEqual:@\"OPAQUE\"]", mac)
        self.assertIn("hasAlphaCutoff && (![alphaMode isEqual:@\"MASK\"]", mac)
        self.assertIn("viewportalpha::parse(modeName,mode)", windows)
        self.assertIn("mode!=viewportalpha::Mode::Opaque", windows)
        self.assertIn("mode!=viewportalpha::Mode::Opaque&&!hasBaseColorTexture", windows)
        self.assertIn("![alphaMode isEqual:@\"OPAQUE\"] && !hasBaseColorTexture", mac)

    def test_metal_and_macos_gl_use_cutout_blend_and_depth_rules(self):
        source = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        self.assertIn("discard_fragment()", source)
        self.assertIn("alphaMode>1.5?alphaValue:1.0", source)
        self.assertIn("_blendPipeline", source)
        self.assertIn("_blendDepth", source)
        self.assertIn("destinationRGBBlendFactor = MTLBlendFactorOneMinusSourceAlpha", source)
        self.assertIn("alphaValue<alphaCutoff)discard", source)
        self.assertIn("glDepthMask(GL_FALSE)", source)
        self.assertIn("viewportalpha::sortDraws(order)", source)

    def test_windows_d3d_and_opengl_11_use_cutout_blend_and_depth_rules(self):
        source = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
        self.assertIn("alphaValue<alpha.y)discard", source)
        self.assertIn("alpha.x>1.5?alphaValue:1", source)
        self.assertIn("CreateBlendState(&blend, &alphaBlend)", source)
        self.assertIn("CreateDepthStencilState(&transparent, &transparentDepth)", source)
        self.assertIn("glAlphaFunc(GL_GEQUAL,part.alphaCutoff)", source)
        self.assertIn("glBlendFunc(GL_SRC_ALPHA,GL_ONE_MINUS_SRC_ALPHA)", source)
        self.assertIn("viewportalpha::sortDraws(drawOrder)", source)
        self.assertIn("if(resource<s->bounds.size())", source)
        self.assertIn("if(mode==viewportalpha::Mode::Blend)", source)
        self.assertIn("for(size_t offset=stride;offset+2<vertices.size();offset+=stride)", source)


if __name__ == "__main__":
    unittest.main()
