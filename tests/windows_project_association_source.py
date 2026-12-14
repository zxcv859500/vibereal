#!/usr/bin/env python3
"""Source contracts linking Windows file activation to the existing project-open command."""
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]


class WindowsProjectAssociationSource(unittest.TestCase):
    def test_editor_command_validates_and_passes_vibereal_path(self):
        cli = (ROOT / "internal/studio/export_cli.go").read_text(encoding="utf-8")
        host = (ROOT / "internal/studio/native.go").read_text(encoding="utf-8")
        native = (ROOT / "native/desktop/windows/main.cpp").read_text(encoding="utf-8")
        app = (ROOT / "internal/studio/app.go").read_text(encoding="utf-8")
        desktop = (ROOT / "internal/studio/desktop.go").read_text(encoding="utf-8")
        handoff = (ROOT / "internal/studio/instance_open.go").read_text(encoding="utf-8")
        self.assertIn('flags.StringVar(&options.openProject, "open-project"', cli)
        self.assertIn('strings.EqualFold(filepath.Ext(options.openProject), ".vibereal")', cli)
        self.assertIn('args = append(args, "--open-project", openProject)', host)
        self.assertIn('wcscmp(argv[i], L"--open-project")', native)
        self.assertIn('channel.send({{"type", "open"}, {"path", utf8(initialProjectPath)}})', native)
        self.assertIn('type == "state" && !initialProjectPath.empty() && !initialProjectOpenSent', native)
        self.assertIn("forwardProjectOpen(dataDir, openProject)", app)
        self.assertIn("case projectPath, ok := <-openRequests:", desktop)
        self.assertIn("canEnableInstanceOpen(readyForProject, initialOpenPath, d.loading)", desktop)
        self.assertIn('net.Listen("tcp4", "127.0.0.1:0")', handoff)
        self.assertIn("subtle.ConstantTimeCompare", handoff)
        self.assertIn("ip.IsLoopback()", handoff)

    def test_uninstall_registration_is_scoped_to_own_command(self):
        installer = (ROOT / "packaging/windows/Install-ViberealStudio.ps1").read_text(encoding="utf-8")
        uninstaller = (ROOT / "packaging/windows/Uninstall-ViberealStudio.ps1").read_text(encoding="utf-8")
        self.assertIn("$openCommand = '\"{0}\" --open-project \"%1\"'", installer)
        self.assertIn("$registeredCommand.Equals($expectedCommand", uninstaller)
        self.assertIn("Remove-ItemProperty -LiteralPath $openWith -Name $progId", uninstaller)
        self.assertIn("$registeredRoot", uninstaller)
        self.assertNotIn("Remove-Item -Path 'HKCU:\\Software\\Classes\\.vibereal'", uninstaller)


if __name__ == "__main__":
    unittest.main()
