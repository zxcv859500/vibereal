"""Portable source guards for the native directional-shadow slice.

Cloud Linux cannot compile the AppKit/Metal or Win32/D3D11 renderer targets.
These checks pin the shared fit, runtime routing, alpha policy, and backend
resource/sample paths without claiming GPU or device acceptance.
"""

from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]


class NativeDirectionalShadowSource(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.camera = (ROOT / "native/desktop/shared/directional_shadow.hpp").read_text()
        cls.macos = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        cls.windows = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
        cls.catalog = (ROOT / "native/desktop/shared/runtime_catalog.hpp").read_text()
        cls.enginewire = (ROOT / "internal/enginewire/runtime_catalog.go").read_text()

    def test_shared_fit_is_bounded_and_resolution_limited(self):
        self.assertIn("supportedShadowResolution", self.camera)
        self.assertIn("fitDirectionalShadowCamera", self.camera)
        self.assertIn("object.bounds.hi", self.camera)
        self.assertIn("object.model", self.camera)
        self.assertIn("texelWorldSize", self.camera)
        self.assertIn("light.castShadow", self.catalog)
        self.assertIn("light.shadowResolution", self.catalog)

    def test_runtime_accepts_directional_only_and_preserves_resolution(self):
        self.assertIn("native point/spot shadows unsupported", self.catalog)
        self.assertIn("shadowResolution", self.enginewire)
        self.assertIn("light.CastShadow && light.Kind != \"directional\"", self.enginewire)
        self.assertIn("projectHasUnsupportedNativeShadowLights", (ROOT / "internal/studio/assets.go").read_text())

    def test_macos_metal_and_gl_render_depth_maps_and_sample_them(self):
        self.assertIn("shadowVS", self.macos)
        self.assertIn("shadowMaskFS", self.macos)
        self.assertIn("depth2d<float> shadowMap", self.macos)
        self.assertIn("sample_compare(shadowSampler", self.macos)
        self.assertIn("MTLPixelFormatDepth32Float", self.macos)
        self.assertIn("_shadowPipeline", self.macos)
        self.assertIn("GL_DEPTH_COMPONENT24", self.macos)
        self.assertIn("GL_COMPARE_REF_TO_TEXTURE", self.macos)
        self.assertIn("sampler2DShadow shadowMap", self.macos)
        self.assertIn("glCheckFramebufferStatus(GL_FRAMEBUFFER)", self.macos)
        self.assertNotIn("NSOpenGLPFASRGB", self.macos)
        self.assertIn("NSArray<DrawPart *> *runtimeResources=_runtime.resources;", self.macos)
        self.assertNotIn("_runtime.resources.count", self.macos)
        shadow_pass = self.macos.index("glViewport(0,0,caster->shadowResolution")
        main_scene = self.macos.index("glUseProgram(_program)", shadow_pass)
        shadow_state = self.macos[shadow_pass:main_scene]
        self.assertIn("glGetIntegerv(GL_DEPTH_FUNC,&previousDepthFunction)", self.macos)
        self.assertIn("glGetIntegerv(GL_POLYGON_MODE,previousPolygonMode)", self.macos)
        self.assertIn("glPolygonMode(GL_FRONT_AND_BACK,GL_FILL)", shadow_state)
        self.assertIn("glDepthFunc(static_cast<GLenum>(previousDepthFunction))", shadow_state)
        self.assertIn("glPolygonMode(GL_FRONT_AND_BACK,static_cast<GLenum>(previousPolygonMode[0]))", shadow_state)
        self.assertNotIn("glPolygonMode(GL_FRONT,", shadow_state)
        self.assertNotIn("glPolygonMode(GL_BACK,", shadow_state)

    def test_windows_d3d_uses_a_depth_srv_and_skips_blended_casters(self):
        self.assertIn("DXGI_FORMAT_R32_TYPELESS", self.windows)
        self.assertIn("DXGI_FORMAT_D32_FLOAT", self.windows)
        self.assertIn("DXGI_FORMAT_R32_FLOAT", self.windows)
        self.assertIn("SampleCmpLevelZero", self.windows)
        self.assertIn("SamplerComparisonState", self.windows)
        self.assertIn("part.alphaMode==viewportalpha::Mode::Blend)continue", self.windows)
        self.assertIn("part.alphaMode==viewportalpha::Mode::Mask", self.windows)
        self.assertIn("shadowMaskPS", self.windows)
        self.assertIn("shadowResolution", self.windows)

    def test_manual_and_asset_contract_state_the_same_native_limits(self):
        manual = (ROOT / "web/manual.html").read_text()
        contract = (ROOT / "docs/PROJECT-ASSET-CONTRACT.ko.md").read_text()
        for text in (manual, contract):
            self.assertIn("Windows OpenGL 1.1", text)
            self.assertIn("점·스폿", text)
            self.assertIn("256·512·1024·2048", text)
        self.assertIn("혼합 재질은 제외한다", contract)


if __name__ == "__main__":
    unittest.main()
