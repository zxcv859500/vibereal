"""Portable source guards for packaged native scalar-PBR wiring.

Cloud Linux cannot compile the AppKit/Metal or Win32/D3D11 player targets. These
checks cover source routing and vertex/material contracts only; they do not
claim shader compilation, GPU output, or device acceptance.
"""
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[1]


class NativeRuntimePBRSource(unittest.TestCase):
    def test_runtime_protocol_negotiates_scalar_pbr(self):
        go = (ROOT / "internal/studio/desktop_transport.go").read_text()
        catalog = (ROOT / "internal/enginewire/runtime_catalog.go").read_text()
        mac = (ROOT / "native/desktop/macos/HostBridge.m").read_text()
        windows = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        self.assertIn('"runtime.pbr.v1"', go)
        self.assertIn('@"runtime.pbr.v1"', mac)
        self.assertIn('"runtime.pbr.v1"', windows)
        self.assertIn("stride = 36", catalog)
        self.assertIn('"roughness"', mac)
        self.assertIn('"metalness"', windows)

    def test_macos_player_uploads_and_shades_pbr_vertices(self):
        renderer = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        transport = (ROOT / "native/desktop/macos/RuntimeRender.mm").read_text()
        self.assertIn("uint stride=u.pbr>0.5?9:6", renderer)
        self.assertIn("worldNormal=pbr>0.5", renderer)
        self.assertIn("metalness", renderer)
        self.assertIn("D=a2/", renderer)
        self.assertIn("std::array<float,4> lightDirection", renderer)
        self.assertIn("std::array<float,3> lightDirection", renderer)
        self.assertIn("lightDirection.data()", renderer)
        self.assertIn("bytes.length % (stride * sizeof(float))", transport)

    def test_windows_player_uploads_and_shades_pbr_vertices(self):
        renderer = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
        transport = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        self.assertIn('"NORMAL"', renderer)
        self.assertIn("material.x", renderer)
        self.assertIn("matrixNormal", renderer)
        self.assertIn("part.stride()", renderer)
        self.assertIn("const size_t stride=hasPBR?9u:6u", transport)
        self.assertIn("glLoadMatrixf(view.data())", renderer)
        self.assertIn("glMultMatrixf(world.data())", renderer)
        self.assertIn("glLightfv(GL_LIGHT0,GL_POSITION,lightDirection.data())", renderer)
        self.assertIn("glEnable(GL_NORMALIZE)", renderer)
        self.assertIn("glGetFloatv(GL_LIGHT_MODEL_AMBIENT,previousGlobalAmbient)", renderer)
        self.assertIn("glLightModelfv(GL_LIGHT_MODEL_AMBIENT,noGlobalAmbient)", renderer)
        self.assertIn("glLightModelfv(GL_LIGHT_MODEL_AMBIENT,previousGlobalAmbient)", renderer)


if __name__ == "__main__":
    unittest.main()
