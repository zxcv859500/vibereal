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

    def test_host_protocol_negotiates_optional_alpha_for_editor_and_player(self):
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
        self.assertNotIn("!editorPBR && ![alphaMode isEqual:@\"OPAQUE\"]", mac)
        self.assertIn("hasAlphaCutoff && (![alphaMode isEqual:@\"MASK\"]", mac)
        self.assertIn("viewportalpha::parse(modeName,mode)", windows)
        self.assertIn("mode!=viewportalpha::Mode::Opaque", windows)
        self.assertIn("mode!=viewportalpha::Mode::Opaque&&!hasBaseColorTexture", windows)
        self.assertNotIn("((runtime&&!editorPBR)&&mode!=viewportalpha::Mode::Opaque)", windows)
        self.assertIn("![alphaMode isEqual:@\"OPAQUE\"] && !hasBaseColorTexture", mac)
        self.assertIn("visit.alphaSupported = d.viewportAlphaSupported", (ROOT / "internal/studio/desktop_runtime.go").read_text())
        self.assertIn('"alphaSupported": visit.alphaSupported', (ROOT / "internal/studio/desktop_runtime.go").read_text())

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
        self.assertIn("if(part.alphaMode==viewportalpha::Mode::Blend){glDisable(GL_ALPHA_TEST);glDisable(GL_BLEND);glDepthMask(GL_TRUE);}", source)
        self.assertIn("viewportalpha::sortDraws(drawOrder)", source)
        self.assertIn("if(resource<s->bounds.size())", source)
        self.assertIn("if(mode==viewportalpha::Mode::Blend&&!s->gl)", source)
        self.assertIn("blendFallbackMessage", source)
        self.assertIn("requested==\"opengl\"&&containsBlend", source)
        self.assertIn("if(containsBlend){error=blendFallbackMessage;return false;}", source)
        self.assertIn("if(s->gl&&hasBlendAlpha(next))", source)
        self.assertIn("for(size_t offset=stride;offset+2<vertices.size();offset+=stride)", source)

    def test_supported_blend_paths_composite_in_linear_light(self):
        shared = (ROOT / "native/desktop/shared/viewport_alpha.hpp").read_text()
        mac = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        mac_ui = (ROOT / "native/desktop/macos/GameUIRenderPass.mm").read_text()
        windows = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
        windows_ui = (ROOT / "native/desktop/windows/game_ui_render_pass.cpp").read_text()
        self.assertIn("compositeSrgb", shared)
        self.assertIn("MTLPixelFormatBGRA8Unorm_sRGB", mac)
        self.assertIn("glEnable(GL_FRAMEBUFFER_SRGB)", mac)
        self.assertIn("return float4(color,u.alpha.x>1.5?alphaValue:1.0)", mac)
        self.assertNotIn("toSRGB", mac)
        self.assertIn("linearPremul", mac_ui)
        self.assertIn("glEnable(GL_FRAMEBUFFER_SRGB)", mac_ui)
        self.assertIn("DXGI_FORMAT_R8G8B8A8_UNORM_SRGB", windows)
        self.assertIn("return float4(c,alpha.x>1.5?alphaValue:1)", windows)
        self.assertNotIn("toSRGB", windows)
        self.assertIn("linearPremul", windows_ui)
        # Decode each texel before interpolation. Hardware linear filtering of
        # UNORM sRGB bytes would average encoded values and darken scaled UI.
        self.assertIn("t.read(uint2(a))", mac_ui)
        self.assertIn("linearPremul(texelFetch(image,a,0))", mac_ui)
        self.assertNotIn("linearPremul(texture(image,t))", mac_ui)
        self.assertIn("tex.Load(int3(a,0))", windows_ui)
        self.assertIn("linearPremul(tex.Load(int3(a,0)))", windows_ui)
        self.assertNotIn("tex.Sample(sampleState,v.uv)", windows_ui)
        # BLEND is explicitly rejected on Win32 OpenGL 1.1 because it cannot
        # request an sRGB drawable; the opaque draw fallback remains defensive.
        self.assertIn("drawOrder.push_back({index,s->gl&&mode==viewportalpha::Mode::Blend?viewportalpha::Mode::Opaque:mode,depth})", windows)


if __name__ == "__main__":
    unittest.main()
