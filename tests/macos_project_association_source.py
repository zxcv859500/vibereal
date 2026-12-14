"""Quota-free source contracts for the macOS .vibereal document workflow."""
from pathlib import Path
import sys
import unittest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "tools"))
import release


class MacProjectAssociationSourceTests(unittest.TestCase):
    def test_editor_bundle_registers_project_uti(self):
        info = release.editor_bundle_info("1.2.3", "9")
        self.assertEqual(info["CFBundleExecutable"], "Vibereal")
        self.assertEqual(info["UTExportedTypeDeclarations"][0]["UTTypeIdentifier"],
                         "studio.vibereal.project")
        self.assertEqual(info["UTExportedTypeDeclarations"][0]["UTTypeTagSpecification"],
                         {"public.filename-extension": ["vibereal"]})
        self.assertEqual(info["CFBundleDocumentTypes"][0]["CFBundleTypeRole"], "Editor")
        self.assertEqual(info["CFBundleDocumentTypes"][0]["LSItemContentTypes"],
                         ["studio.vibereal.project"])
        self.assertTrue(info["LSMultipleInstancesProhibited"])
        self.assertNotIn("LSUIElement", info)

    def test_native_app_launches_go_host_and_keeps_standalone_harness(self):
        source = (ROOT / "native/desktop/macos/main.m").read_text(encoding="utf-8")
        self.assertIn('Contents/Helpers/ViberealHost', source)
        self.assertIn('@"--desktop-pipe"', source)
        self.assertIn("dup2(hostOutput.fileHandleForReading.fileDescriptor, STDIN_FILENO)", source)
        self.assertIn("studio.vibereal.editor", source)
        self.assertIn("isExecutableFileAtPath:hostPath", source)

    def test_associated_file_event_is_queued_after_editor_ready(self):
        source = (ROOT / "native/desktop/macos/Studio.m").read_text(encoding="utf-8")
        self.assertIn("application:(NSApplication *)application openFiles:", source)
        self.assertIn("application:(NSApplication *)application openFile:", source)
        self.assertIn('@"type" : @"open", @"path" : standardized', source)
        self.assertIn("_pendingAssociatedProjects", source)
        self.assertIn("flushAssociatedProjectsAfterReady", source)
        self.assertLess(source.index('if (![type isEqual:@"state"])'),
                        source.index("[self flushAssociatedProjectsAfterReady]"))
        self.assertLess(source.index('_scene = packet[@"scene"]'),
                        source.index("[self flushAssociatedProjectsAfterReady]"))

    def test_packager_places_appkit_frontend_and_go_controller(self):
        source = (ROOT / "tools/release.py").read_text(encoding="utf-8")
        self.assertIn('contents / "MacOS/Vibereal"', source)
        self.assertIn('contents / "Helpers" / "ViberealHost"', source)
        self.assertIn("editor_bundle_info(version, build_number)", source)
        app = (ROOT / "native/desktop/macos/main.m").read_text(encoding="utf-8")
        self.assertIn("shouldForwardToGoCLI(args)", app)
        self.assertIn("runPackagedEditorCLI(args, &status, &cliError)", app)
        self.assertIn("command.arguments = [arguments subarrayWithRange:NSMakeRange(1, arguments.count - 1)]", app)
        self.assertIn("command.standardOutput = NSFileHandle.fileHandleWithStandardOutput", app)
        self.assertIn("[command waitUntilExit]", app)
        cli_docs = (ROOT / "docs/NATIVE-EXPORT-CLI.ko.md").read_text(encoding="utf-8")
        self.assertIn("Contents/MacOS/Vibereal", cli_docs)
        self.assertIn("내부 Go 호스트에", cli_docs)
        qa = (ROOT / ".github/scripts/native_qa.py").read_text(encoding="utf-8")
        self.assertIn('Contents/Helpers/ViberealHost', qa)


if __name__ == "__main__":
    unittest.main()
