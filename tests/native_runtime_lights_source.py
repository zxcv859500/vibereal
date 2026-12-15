"""Portable contracts for authored native spot-light cone boundaries."""

import math
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]

def spot_falloff(cone, angle, penumbra):
    """CPU reference for the shader's step/soft-cone contract."""
    outer = math.cos(angle)
    inner = math.cos(angle * (1.0 - penumbra))
    if inner <= outer:
        return 1.0 if cone >= outer else 0.0
    t = min(1.0, max(0.0, (cone - outer) / (inner - outer)))
    return t * t * (3.0 - 2.0 * t)

class NativeRuntimeLightsSource(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.macos = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        cls.windows = (ROOT / "native/desktop/windows/viewport.cpp").read_text()

    def test_zero_penumbra_has_a_defined_hard_cutoff(self):
        edge = math.cos(0.5)
        self.assertEqual(spot_falloff(edge - 1e-6, 0.5, 0.0), 0.0)
        self.assertEqual(spot_falloff(edge, 0.5, 0.0), 1.0)
        self.assertEqual(spot_falloff(edge + 1e-6, 0.5, 0.0), 1.0)

    def test_soft_penumbra_keeps_smooth_transition(self):
        outer = math.cos(0.5)
        inner = math.cos(0.4)
        self.assertEqual(spot_falloff(outer, 0.5, 0.2), 0.0)
        self.assertAlmostEqual(spot_falloff((outer + inner) / 2, 0.5, 0.2), 0.5)
        self.assertEqual(spot_falloff(inner, 0.5, 0.2), 1.0)

    def test_each_native_shader_uses_the_degenerate_edge_guard(self):
        guard = "if(inner<=outer)return step(outer,cone);"
        self.assertEqual(self.macos.count("float spotFalloff("), 2)
        self.assertEqual(self.windows.count("float spotFalloff("), 2)
        self.assertEqual(self.macos.count(guard), 2)
        self.assertEqual(self.windows.count("if(inner<=outer)return step(outer,cone);"), 2)
        self.assertEqual(self.macos.count("attenuation*=spotFalloff("), 4)
        self.assertEqual(self.windows.count("attenuation*=spotFalloff("), 3)
        self.assertNotIn("smoothstep(cos(shape.y)", self.macos + self.windows)
        self.assertNotIn("smoothstep(outer,inner,cone)", self.macos + self.windows)

if __name__ == "__main__":
    unittest.main()
