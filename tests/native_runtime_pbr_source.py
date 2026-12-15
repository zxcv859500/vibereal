"""Portable source guards for packaged native PBR texture-map wiring.

Cloud Linux cannot compile the AppKit/Metal or Win32/D3D11 player targets. These
checks cover source routing and vertex/material contracts only; they do not
claim shader compilation, GPU output, or device acceptance.
"""
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[1]


class NativeRuntimePBRSource(unittest.TestCase):
    def test_runtime_protocol_negotiates_all_pbr_maps(self):
        go = (ROOT / "internal/studio/desktop_transport.go").read_text()
        runtime = (ROOT / "internal/studio/desktop_runtime.go").read_text()
        catalog = (ROOT / "internal/enginewire/runtime_catalog.go").read_text()
        mac = (ROOT / "native/desktop/macos/HostBridge.m").read_text()
        windows = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        self.assertIn('"runtime.pbr.v1"', go)
        self.assertIn('"runtime.pbr.baseColorTexture.v1"', go)
        self.assertIn('"runtime.pbr.normalMap.v1"', go)
        self.assertIn('"runtime.pbr.metalRoughnessMap.v1"', go)
        self.assertIn('"mesh.pbr.alphaMode.v1"', go)
        self.assertIn('"alphaSupported": visit.alphaSupported', runtime)
        self.assertIn('@"runtime.pbr.v1"', mac)
        self.assertIn('@"runtime.pbr.baseColorTexture.v1"', mac)
        self.assertIn('@"runtime.pbr.normalMap.v1"', mac)
        self.assertIn('@"runtime.pbr.metalRoughnessMap.v1"', mac)
        self.assertIn("((uint32_t)p[0]<<24)", mac)
        self.assertNotIn("uint32_t(p[0])", mac)
        self.assertIn('"runtime.pbr.v1"', windows)
        self.assertIn('"runtime.pbr.baseColorTexture.v1"', windows)
        self.assertIn('"runtime.pbr.normalMap.v1"', windows)
        self.assertIn('"runtime.pbr.metalRoughnessMap.v1"', windows)
        self.assertIn("stride = 36", catalog)
        self.assertIn("stride = 44", catalog)
        self.assertIn("RuntimeTexture", catalog)
        self.assertIn("MaxRuntimeTextureRGBABytes", catalog)
        self.assertIn('"roughness"', mac)
        self.assertIn('"metalness"', windows)
        self.assertIn('normalTextureId', mac)
        self.assertIn('metalRoughnessTextureId', windows)
        self.assertIn('part.PBR.NormalTextureID', catalog)
        self.assertIn('part.PBR.MetalRoughnessTextureID', catalog)
        self.assertIn('part.PBR.AlphaMode', catalog)
        self.assertIn('part.PBR.AlphaCutoff', catalog)

    def test_packaged_player_alpha_is_negotiated_and_reaches_sorted_draws(self):
        go_mesh = (ROOT / "web/runtime/mesh.js").read_text()
        go_wire = (ROOT / "internal/enginewire/runtime_catalog.go").read_text()
        go_host = (ROOT / "internal/studio/desktop_runtime.go").read_text()
        go_child = (ROOT / "internal/enginechild/vm.go").read_text()
        mac_bridge = (ROOT / "native/desktop/macos/HostBridge.m").read_text()
        mac_transport = (ROOT / "native/desktop/macos/RuntimeRender.mm").read_text()
        mac_viewport = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        windows_transport = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        windows_viewport = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
        shared = (ROOT / "native/desktop/shared/runtime_catalog.hpp").read_text()
        self.assertIn("alphaSupported:input.alphaSupported===true", go_mesh)
        self.assertIn("pbr.alphaMode=alphaMode", go_mesh)
        self.assertIn("pbr.alphaCutoff=sourceAsset.alphaCutoff??0.5", go_mesh)
        self.assertIn('json:"alphaMode,omitempty"', go_wire)
        self.assertIn('json:"alphaCutoff,omitempty"', go_wire)
        self.assertIn("visit.alphaSupported = d.viewportAlphaSupported", go_host)
        self.assertIn("alphaSupported:r.alphaSupported", go_child)
        self.assertNotIn('(!editorPBR && ![alphaMode isEqual:@"OPAQUE"])', mac_bridge)
        self.assertIn("alphaMode,alphaCutoff", mac_transport)
        self.assertIn("viewportalpha::sortDraws(order)", mac_viewport)
        self.assertIn("!viewportalpha::parse(modeName,mode)", windows_transport)
        self.assertIn("viewportalpha::sortDraws(drawOrder)", windows_viewport)
        self.assertIn("if(s->gl&&hasBlendAlpha(next))", windows_viewport)
        self.assertIn("viewportalpha::Mode alphaMode", shared)
        self.assertIn("a.alphaMode==b.alphaMode&&a.alphaCutoff==b.alphaCutoff", shared)

    def test_packaged_player_alpha_help_matches_runtime_support(self):
        help_text = (ROOT / "web/native-help.ko.txt").read_text()
        contract = (ROOT / "docs/PROJECT-ASSET-CONTRACT.ko.md").read_text()
        self.assertIn("네이티브 플레이어는 OPAQUE·MASK·BLEND", help_text)
        self.assertIn("Windows OpenGL 1.1 폴백은 BLEND", help_text)
        self.assertIn("macOS 패키지 플레이어와 Windows D3D11은 OPAQUE·MASK·BLEND", contract)
        self.assertNotIn("MASK/BLEND alpha 모드는 네이티브 플레이어에서 지원하지 않습니다", help_text)

    def test_macos_player_uploads_and_shades_pbr_vertices(self):
        renderer = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        transport = (ROOT / "native/desktop/macos/RuntimeRender.mm").read_text()
        self.assertIn("u.hasTexture+u.hasNormalMap+u.hasMetalRoughnessMap", renderer)
        self.assertIn("worldNormal=pbr>0.5", renderer)
        self.assertIn("metalness", renderer)
        self.assertIn("D=a2/", renderer)
        self.assertIn("decodeMaterialPNG", renderer)
        self.assertIn("MTLPixelFormatRGBA8Unorm_sRGB", renderer)
        self.assertIn("GL_SRGB8_ALPHA8", renderer)
        self.assertIn("baseColorMap.sample", renderer)
        self.assertIn("normalMap.sample", renderer)
        self.assertIn("metalRoughnessMap.sample", renderer)
        self.assertIn("dfdx(v.uv)", renderer)
        self.assertIn("tangentRaw-=N*dot(N,tangentRaw)", renderer)
        self.assertIn("det<0?-1.0:1.0", renderer)
        self.assertIn("texture(baseColorMap,uv)", renderer)
        self.assertIn("texture(normalMap,uv)", renderer)
        self.assertIn("texture(metalRoughnessMap,uv)", renderer)
        self.assertIn("tangentRaw-=n*dot(n,tangentRaw)", renderer)
        self.assertIn("_whiteBaseColorTexture=[device newTextureWithDescriptor:whiteDescriptor]", renderer)
        self.assertIn("MTLPixelFormatRGBA8Unorm_sRGB width:1 height:1", renderer)
        self.assertIn("setFragmentTexture:_whiteBaseColorTexture atIndex:0", renderer)
        self.assertIn("p.metalTexture?:_whiteBaseColorTexture", renderer)
        guide_start = renderer.index("- (void)drawGuide:(const editorview::Vertices &)vertices\n            metal:")
        guide_end = renderer.index("- (void)drawGuide:(const editorview::Vertices &)vertices gl:", guide_start)
        guide = renderer[guide_start:guide_end]
        self.assertIn("setFragmentTexture:_whiteBaseColorTexture atIndex:0", guide)
        self.assertIn("setFragmentTexture:_whiteBaseColorTexture atIndex:1", guide)
        self.assertIn("setFragmentTexture:_whiteBaseColorTexture atIndex:2", guide)
        self.assertIn("setFragmentSamplerState:_materialSampler atIndex:0", guide)
        self.assertIn('static_assert(sizeof(Uniform)==880', renderer)
        self.assertIn('authoredPBRDirect(base,N,v.world,viewDirection,r,m,u,shadowMap,shadowSampler)', renderer)
        self.assertIn('authoredPBRDirect(base,N,worldPosition,V,r,m)', renderer)
        self.assertIn('u.pbr>0.5?authoredPBRDirect', renderer)
        self.assertIn(':authoredDirect(base,N,v.world,u,shadowMap,shadowSampler)', renderer)
        self.assertIn('pbr>0.5?authoredPBRDirect', renderer)
        self.assertIn(':authoredDirect(base,N,worldPosition)', renderer)
        self.assertIn("baseColorTextureId", transport)
        self.assertIn("baseColorPNG", transport)
        self.assertIn("normalTextureId", transport)
        self.assertIn("metalRoughnessTextureId", transport)
        self.assertIn("std::array<float,4> lightDirection", renderer)
        self.assertIn("std::array<float,3> lightDirection", renderer)
        self.assertIn("lightDirection.data()", renderer)
        self.assertIn("bytes.length % (stride * sizeof(float))", transport)

    def test_windows_player_uploads_and_shades_pbr_vertices(self):
        renderer = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
        transport = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        self.assertIn("textureViews[draw.resource][0].Get()", renderer)
        self.assertIn("textureViews[draw.resource][1].Get()", renderer)
        self.assertIn("textureViews[draw.resource][2].Get()", renderer)
        self.assertIn('"NORMAL"', renderer)
        self.assertIn("baseColorMap.Sample(materialSampler,v.uv)", renderer)
        self.assertIn("normalMap.Sample(materialSampler,v.uv)", renderer)
        self.assertIn("metalRoughnessMap.Sample(materialSampler,v.uv)", renderer)
        self.assertIn("mappedNormal(Out v)", renderer)
        self.assertIn("tangentRaw-=n*dot(n,tangentRaw)", renderer)
        self.assertIn("det<0?-1:1", renderer)
        self.assertIn("role==0?DXGI_FORMAT_R8G8B8A8_UNORM_SRGB:DXGI_FORMAT_R8G8B8A8_UNORM", renderer)
        self.assertIn("DXGI_FORMAT_R8G8B8A8_UNORM_SRGB", renderer)
        self.assertIn("decodeMaterialPNG", renderer)
        self.assertIn("TEXCOORD", renderer)
        self.assertIn("glTexCoordPointer", renderer)
        self.assertIn("glTexImage2D(GL_TEXTURE_2D,0,GL_RGBA,pixels.width", renderer)
        self.assertNotIn("GL_SRGB8_ALPHA8", renderer)
        self.assertIn("material.z", renderer)
        self.assertIn("authoredPBRDirect(base,N,v.world,V,r,m)", renderer)
        self.assertIn("sizeof(RuntimePBRConstants)", renderer)
        self.assertIn("matrixNormal", renderer)
        self.assertIn("part.stride()", renderer)
        self.assertIn("const size_t stride=hasTexture?11u:hasPBR?9u:6u", transport)
        self.assertIn("runtime.pbr.baseColorTexture.v1", transport)
        self.assertIn("glLoadMatrixf(view.data())", renderer)
        self.assertIn("glMultMatrixf(world.data())", renderer)
        self.assertIn("glLightfv(GL_LIGHT0,GL_POSITION,lightDirection.data())", renderer)
        self.assertIn("glEnable(GL_NORMALIZE)", renderer)
        self.assertIn("glGetFloatv(GL_LIGHT_MODEL_AMBIENT,previousGlobalAmbient)", renderer)
        self.assertIn("glLightModelfv(GL_LIGHT_MODEL_AMBIENT,noGlobalAmbient)", renderer)
        self.assertIn("glLightModelfv(GL_LIGHT_MODEL_AMBIENT,previousGlobalAmbient)", renderer)
        self.assertIn("!parts[draw.resource].texture||glTextures[draw.resource]!=0", renderer)
        self.assertIn("!parts[draw.resource].normalTexture&&!parts[draw.resource].metalRoughnessTexture", renderer)
        self.assertIn("if(s->gl&&std::any_of(next.begin(),next.end(),[](const Part &part){return bool(part.normalTexture||part.metalRoughnessTexture);}))", renderer)
        self.assertIn("법선·metal/roughness 맵은 Direct3D 11 플레이어에서 사용할 수 있습니다.", renderer)
        gate = renderer.split("for(const auto &draw:plan->draws) runtimecatalog::require(", 1)[1].split(
            ',"runtime GPU resource unavailable");', 1
        )[0]
        depth = 0
        for token in gate:
            if token == "(":
                depth += 1
            elif token == ")":
                depth -= 1
                self.assertGreaterEqual(depth, 0, "Windows GPU resource gate has an unmatched closing parenthesis")
        self.assertEqual(depth, 0, "Windows GPU resource gate has an unmatched opening parenthesis")


if __name__ == "__main__":
    unittest.main()
