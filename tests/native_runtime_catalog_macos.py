"""Foundation-only shared-catalog adapter test; never creates a UI or GPU context."""
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def main():
    sdk = Path(subprocess.check_output(['xcrun', '--sdk', 'macosx', '--show-sdk-path'], text=True).strip())
    with tempfile.TemporaryDirectory(prefix='vibereal-runtime-foundation-') as directory:
        binary = Path(directory) / 'runtime-foundation'
        command = ['xcrun', 'clang++', '-std=c++17', '-fobjc-arc', '-O1', '-mmacosx-version-min=12.0',
                   '-isysroot', str(sdk), '-isystem', str(sdk / 'usr/include/c++/v1'),
                   str(ROOT / 'tests/native_runtime_catalog_macos.mm'),
                   str(ROOT / 'native/desktop/macos/RuntimeRender.mm'),
                   '-framework', 'Foundation', '-o', str(binary)]
        subprocess.run(command, check=True)
        subprocess.run([str(binary)], check=True, timeout=20)


if __name__ == '__main__':
    main()
