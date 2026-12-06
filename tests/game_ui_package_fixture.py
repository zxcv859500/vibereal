"""Failure-evidence checks for the package CPU driver; never launches a product."""
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import game_ui_package as driver


class PackageEvidence(unittest.TestCase):
    def test_template_setup_failures_keep_report_without_starting_editor(self):
        for mode in ['missing', 'malformed', 'missingGame', 'missingHelper']:
            with self.subTest(mode=mode), tempfile.TemporaryDirectory() as folder:
                root = Path(folder)
                editor, template, output = root / 'editor', root / 'template.zip', root / 'new-output'
                editor.write_bytes(b'non-executable test input')
                if mode == 'malformed':
                    template.write_bytes(b'not a ZIP')
                elif mode in ['missingGame', 'missingHelper']:
                    with zipfile.ZipFile(template, 'w') as archive:
                        archive.writestr('Contents/MacOS/Game' if mode == 'missingHelper'
                                         else 'Contents/MacOS/GameUI', b'never execute')
                with patch.object(driver, 'Studio', side_effect=AssertionError('unexpected product launch')) as launch:
                    with self.assertRaises((FileNotFoundError, zipfile.BadZipFile, KeyError, ValueError)):
                        driver.run(editor, template, output)
                    launch.assert_not_called()
                report = json.loads((output / 'report.json').read_text())
                self.assertEqual(report['result'], 'FAIL')
                self.assertTrue(report['error'])
                self.assertEqual(report['cases'], [])
                self.assertEqual(report['templatePath'], str(template))
                preserved = (output / 'report.json').read_bytes()
                with self.assertRaises(FileExistsError):
                    driver.run(editor, template, output)
                self.assertEqual((output / 'report.json').read_bytes(), preserved)

    def test_editor_setup_failure_also_keeps_template_evidence(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            editor, template, output = root / 'editor', root / 'template.zip', root / 'output'
            editor.write_bytes(b'never execute')
            with zipfile.ZipFile(template, 'w') as archive:
                archive.writestr('Contents/MacOS/Game', b'never execute')
                archive.writestr('Contents/MacOS/GameUI', b'never execute')
            with patch.object(driver, 'Studio', side_effect=RuntimeError('injected handshake failure')):
                with self.assertRaisesRegex(RuntimeError, 'injected handshake failure'):
                    driver.run(editor, template, output)
            report = json.loads((output / 'report.json').read_text())
            self.assertEqual(report['result'], 'FAIL')
            self.assertEqual(report['error'], 'injected handshake failure')
            self.assertEqual(report['playerTemplateSHA256'], driver.digest(b'never execute'))


if __name__ == '__main__':
    unittest.main()
