"""Portable source guards for packaged native PBR base-color texture wiring.

Cloud Linux cannot compile the AppKit/Metal or Win32/D3D11 player targets. These
checks cover source routing and vertex/material contracts only; they do not
claim shader compilation, GPU output, or device acceptance.
"""
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[1]


class NativeRuntimePBRSource(unittest.TestCase):
    def test_runtime_protocol_negotiates_pbr_and_base_color_textures(self):
        go = (ROOT / "internal/studio/desktop_transport.go").read_text()
        catalog = (ROOT / "internal/enginewire/runtime_catalog.go").read_text()
        mac = (ROOT / "native/desktop/macos/HostBridge.m").read_text()
        windows = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        self.assertIn('"runtime.pbr.v1"', go)
        self.assertIn('"runtime.pbr.baseColorTexture.v1"', go)
        self.assertIn('@"runtime.pbr.v1"', mac)
        self.assertIn('@"runtime.pbr.baseColorTexture.v1"', mac)
        self.assertIn("((uint32_t)p[0]<<24)", mac)
        self.assertNotIn("uint32_t(p[0])", mac)
        self.assertIn('"runtime.pbr.v1"', windows)
        self.assertIn('"runtime.pbr.baseColorTexture.v1"', windows)
        self.assertIn("stride = 36", catalog)
        self.assertIn("stride = 44", catalog)
        self.assertIn("RuntimeTexture", catalog)
        self.assertIn("MaxRuntimeTextureRGBABytes", catalog)
        self.assertIn('"roughness"', mac)
        self.assertIn('"metalness"', windows)

    def test_macos_player_uploads_and_shades_pbr_vertices(self):
        renderer = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        transport = (ROOT / "native/desktop/macos/RuntimeRender.mm").read_text()
        self.assertIn("u.hasTexture>0.5?11:9", renderer)
        self.assertIn("worldNormal=pbr>0.5", renderer)
        self.assertIn("metalness", renderer)
        self.assertIn("D=a2/", renderer)
        self.assertIn("decodeMaterialPNG", renderer)
        self.assertIn("MTLPixelFormatRGBA8Unorm_sRGB", renderer)
        self.assertIn("GL_SRGB8_ALPHA8", renderer)
        self.assertIn("baseColorMap.sample", renderer)
        self.assertIn("texture(baseColorMap,uv)", renderer)
        self.assertIn("_whiteBaseColorTexture=[device newTextureWithDescriptor:whiteDescriptor]", renderer)
        self.assertIn("MTLPixelFormatRGBA8Unorm_sRGB width:1 height:1", renderer)
        self.assertIn("setFragmentTexture:_whiteBaseColorTexture atIndex:0", renderer)
        self.assertIn("p.metalTexture?:_whiteBaseColorTexture", renderer)
        guide_start = renderer.index("- (void)drawGuide:(const editorview::Vertices &)vertices\n            metal:")
        guide_end = renderer.index("- (void)drawGuide:(const editorview::Vertices &)vertices gl:", guide_start)
        guide = renderer[guide_start:guide_end]
        self.assertIn("setFragmentTexture:_whiteBaseColorTexture atIndex:0", guide)
        self.assertIn("setFragmentSamplerState:_materialSampler atIndex:0", guide)
        self.assertIn('static_assert(sizeof(Uniform)==256', renderer)
        self.assertIn("baseColorTextureId", transport)
        self.assertIn("baseColorPNG", transport)
        self.assertIn("std::array<float,4> lightDirection", renderer)
        self.assertIn("std::array<float,3> lightDirection", renderer)
        self.assertIn("lightDirection.data()", renderer)
        self.assertIn("bytes.length % (stride * sizeof(float))", transport)

    def test_windows_player_uploads_and_shades_pbr_vertices(self):
        renderer = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
        transport = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        self.assertIn('(!parts[draw.resource].texture||textureViews[draw.resource].Get()!=nullptr))),"runtime GPU resource unavailable");', renderer)
        self.assertIn('"NORMAL"', renderer)
        self.assertIn("baseColorMap.Sample(materialSampler,v.uv)", renderer)
        self.assertIn("DXGI_FORMAT_R8G8B8A8_UNORM_SRGB", renderer)
        self.assertIn("decodeMaterialPNG", renderer)
        self.assertIn("TEXCOORD", renderer)
        self.assertIn("glTexCoordPointer", renderer)
        self.assertIn("glTexImage2D(GL_TEXTURE_2D,0,GL_RGBA,pixels.width", renderer)
        self.assertNotIn("GL_SRGB8_ALPHA8", renderer)
        self.assertIn("material.z", renderer)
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
        self.assertIn("!parts[draw.resource].texture||textureViews[draw.resource].Get()!=nullptr", renderer)
        self.assertIn("!parts[draw.resource].texture||glTextures[draw.resource]!=0", renderer)


if __name__ == "__main__":
    unittest.main()
