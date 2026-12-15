"""Build and run shared native-light/shadow CPU contracts on Linux."""

import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


class NativeDirectionalShadowCPU(unittest.TestCase):
    def test_camera_fit_and_runtime_catalog(self):
        compiler = shutil.which("g++")
        self.assertIsNotNone(compiler, "Linux native QA requires g++ for shared CPU contracts")
        with tempfile.TemporaryDirectory(prefix="vibereal-shadow-cpu-") as directory:
            output = Path(directory)
            camera = output / "directional-shadow-camera"
            catalog = output / "runtime-catalog"
            subprocess.run([compiler, "-std=c++17", "-O2", "-Wall", "-Wextra", "-pedantic",
                            str(ROOT / "tests/native_directional_shadow_camera.cpp"), "-o", str(camera)], check=True)
            subprocess.run([str(camera)], check=True)
            subprocess.run([compiler, "-std=c++17", "-O2", "-Wall", "-Wextra", "-pedantic",
                            str(ROOT / "tests/native_runtime_catalog.cpp"), "-o", str(catalog)], check=True)
            subprocess.run([str(catalog), str(ROOT / "tests/fixtures/actor-registry.json")], check=True)


if __name__ == "__main__":
    unittest.main()
