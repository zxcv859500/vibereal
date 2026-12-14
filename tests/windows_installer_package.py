#!/usr/bin/env python3
"""CPU-only packaging and source-policy checks for the optional Windows install archive."""
from pathlib import Path
import importlib
import sys
import tempfile
import unittest
import zipfile

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "tools"))
installer = importlib.import_module("windows_installer")


class WindowsInstallerPackage(unittest.TestCase):
    def test_archive_is_optional_and_contains_portable_editor_and_install_scripts(self):
        with tempfile.TemporaryDirectory(prefix="vibereal-win-installer-") as temporary:
            root = Path(temporary)
            exe = root / "editor.exe"
            exe.write_bytes(b"portable editor fixture")
            output = root / "Vibereal-Studio-Windows-x64-Installer.zip"
            installer.package(exe, output)
            with zipfile.ZipFile(output) as archive:
                self.assertEqual(archive.namelist(), [
                    "Vibereal Studio.exe", "INSTALL.ko.txt", "Install-ViberealStudio.ps1", "Uninstall-ViberealStudio.ps1"])
                self.assertEqual(archive.read("Vibereal Studio.exe"), exe.read_bytes())
                self.assertEqual(archive.testzip(), None)
                self.assertIn("does not change the default app", archive.read("INSTALL.ko.txt").decode("utf-8"))
            with self.assertRaisesRegex(ValueError, "already exists"):
                installer.package(exe, output)

    def test_installer_is_current_user_openwith_and_does_not_take_default(self):
        source = (ROOT / "packaging/windows/Install-ViberealStudio.ps1").read_text(encoding="utf-8")
        self.assertIn("$env:LOCALAPPDATA", source)
        self.assertIn("HKCU:\\Software\\Classes", source)
        self.assertIn(".vibereal\\OpenWithProgids", source)
        self.assertIn('--open-project "%1"', source)
        self.assertIn('it does not change your default app', source)
        self.assertNotIn("HKEY_LOCAL_MACHINE", source)
        self.assertNotIn("\\UserChoice", source)
        self.assertNotIn("runas", source.lower())

    def test_uninstaller_removes_only_program_files_and_keeps_all_save_locations(self):
        source = (ROOT / "packaging/windows/Uninstall-ViberealStudio.ps1").read_text(encoding="utf-8")
        for program_file in ("Vibereal Studio.exe", "Install-ViberealStudio.ps1", "Uninstall-ViberealStudio.ps1"):
            self.assertIn(program_file, source)
        self.assertIn("$WaitForProcess", source)
        self.assertIn("Projects, user settings, save files and portable saves were preserved", source)
        self.assertNotIn("Remove-Item -LiteralPath $env:APPDATA", source)
        self.assertNotIn("Remove-Item -LiteralPath $env:LOCALAPPDATA", source)
        self.assertNotIn("Remove-Item -Recurse -Force $env:", source)


if __name__ == "__main__":
    unittest.main()
