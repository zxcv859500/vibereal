"""Package the optional per-user Windows installer beside a portable editor."""
from pathlib import Path
import stat
import zipfile

ROOT = Path(__file__).resolve().parents[1]
INSTALLER_FILES = (
    (ROOT / "packaging/windows/INSTALL.ko.txt", "INSTALL.ko.txt"),
    (ROOT / "packaging/windows/Install-ViberealStudio.ps1", "Install-ViberealStudio.ps1"),
    (ROOT / "packaging/windows/Uninstall-ViberealStudio.ps1", "Uninstall-ViberealStudio.ps1"),
)


def _regular_file(path):
    info = path.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_nlink != 1:
        raise ValueError(f"expected an independent regular file: {path}")


def package(executable, output, installer_files=INSTALLER_FILES):
    executable, output = Path(executable), Path(output)
    if not executable.is_file() or executable.is_symlink():
        raise ValueError(f"Windows editor executable is missing or linked: {executable}")
    _regular_file(executable)
    if output.exists() or output.is_symlink():
        raise ValueError(f"installer archive already exists: {output}")
    if not output.parent.is_dir() or output.parent.is_symlink():
        raise ValueError(f"installer output parent must be an existing real directory: {output.parent}")

    sources = [(executable, "Vibereal Studio.exe"), *installer_files]
    for source, _ in sources:
        if not source.is_file() or source.is_symlink():
            raise ValueError(f"installer input is missing or linked: {source}")
        _regular_file(source)

    with zipfile.ZipFile(output, "x", compression=zipfile.ZIP_DEFLATED, compresslevel=6) as archive:
        for source, name in sources:
            archive.write(source, name)


def main():
    raise SystemExit("This module is called by tools/release.py and has no standalone CLI.")


if __name__ == "__main__":
    main()
