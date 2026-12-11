"""Compile and run the portable PCM WAV stream cursor contract."""
from pathlib import Path
import shutil
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]


def main() -> None:
    compiler = next((shutil.which(name) for name in ("clang++", "g++", "c++") if shutil.which(name)), None)
    if compiler is None:
        raise RuntimeError("a C++17 compiler is required for the PCM audio stream check")
    source = ROOT / "tests/native_audio_stream.cpp"
    with tempfile.TemporaryDirectory(prefix="vibereal-audio-stream-") as temporary:
        executable = Path(temporary) / "native-audio-stream"
        subprocess.run(
            [compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror", str(source), "-o", str(executable)],
            check=True,
            cwd=ROOT,
        )
        subprocess.run([str(executable)], check=True)


if __name__ == "__main__":
    main()
