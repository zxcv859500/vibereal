"""Real CLI closed-output regression; never runs a GUI, helper, game or provider.

Run: python3 -B tests/native_export_cli_io.py --editor PATH --project SAVED_FILE
         --output NEW_QA_DIRECTORY
The saved file is copied into this new QA directory. All three cases run and
retain their streams/exit codes even when an older candidate fails. No legacy
expectation or product bypass flag is used. Existing output is never replaced.
"""
import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
import time

from native_export_cli import clean_environment, digest, read_payload, reserve_output


def pin(path):
    raw = path.read_bytes()
    return {'path': str(path), 'sha256': digest(raw), 'bytes': len(raw)}


def closed_stream_process(command, closed, cwd, environment, timeout=90):
    """Pass a real pipe with no reader, deterministically before the child runs.

    The parent also closes its write descriptor immediately after Popen. The
    other stream is captured normally. No timing window or sleep is required.
    """
    read_fd, write_fd = os.pipe()
    os.close(read_fd)
    try:
        process = subprocess.Popen(command, stdin=subprocess.DEVNULL,
                                   stdout=write_fd if closed == 'stdout' else subprocess.PIPE,
                                   stderr=write_fd if closed == 'stderr' else subprocess.PIPE,
                                   cwd=cwd, env=environment, close_fds=True)
    finally:
        os.close(write_fd)
    try:
        stdout, stderr = process.communicate(timeout=timeout)
    except BaseException:
        try:
            if process.poll() is None:
                process.kill()
        except ProcessLookupError:
            pass
        stdout, stderr = process.communicate()
        # Keep captured output on timeout/interrupt as well as the final exit.
        return process.returncode, stdout or b'', stderr or b'', 'process did not finish before interruption/timeout'
    return process.returncode, stdout or b'', stderr or b'', None


def check_case(editor, project, source_hash, game_name, output, tmp, name, closed, usage):
    destination = output / (name + '-export')
    command = [str(editor), '--export-native', '--project', str(project), '--target',
               'not-a-target' if usage else 'windows-amd64', '--output', str(destination)]
    expected_exit = 2 if usage and closed == 'stderr' else 1
    entry = {'name': name, 'command': command, 'closedStream': closed, 'expectedExit': expected_exit,
             'status': 'FAIL', 'checks': {}, 'streams': {}, 'diskReport': None, 'artifact': None}
    stdout = stderr = b''
    start = time.monotonic()
    try:
        code, stdout, stderr, interruption = closed_stream_process(command, closed, output, clean_environment(tmp))
        entry['exit'] = code
        entry['checks']['expectedExit'] = code == expected_exit
        entry['checks']['finishedWithoutTimeout'] = interruption is None
        if interruption:
            entry['error'] = interruption
        if not usage:
            disk = destination / 'export-report.json'
            artifact = destination / 'Game-Windows-x64.exe'
            entry['checks']['artifactPreserved'] = artifact.is_file()
            if artifact.is_file():
                # Preserve its raw hash even if the report/payload later fails
                # parsing; a failed candidate's completed output is evidence.
                entry['artifact'] = pin(artifact)
            entry['checks']['diskReportExists'] = disk.is_file()
            if disk.is_file():
                disk_bytes = disk.read_bytes()
                (output / (name + '.disk-report.raw.json')).write_bytes(disk_bytes)
                entry['diskReport'] = {**pin(disk), 'rawCopy': name + '.disk-report.raw.json'}
                saved = json.loads(disk_bytes)
                entry['diskReport']['value'] = saved
                entry['checks']['failedAfterStdoutError'] = saved.get('status') == 'failed' and '표준 출력' in saved.get('error', '')
                entry['checks']['sourceSnapshotIdentity'] = (saved.get('project') == str(project)
                    and saved.get('sourceSHA256') == source_hash and saved.get('output') == str(destination))
                targets = saved.get('targets', [])
                target = targets[0] if isinstance(targets, list) and len(targets) == 1 else {}
                entry['checks']['targetStillSucceeded'] = (target.get('target') == 'windows-amd64'
                    and target.get('file') == 'Game-Windows-x64.exe' and target.get('status') == 'succeeded')
                if artifact.is_file():
                    payload, metadata = read_payload(artifact, 'windows-amd64', game_name)
                    entry['artifact'] = dict(path=str(artifact), **metadata)
                    entry['checks']['artifactHashMatchesSavedTarget'] = metadata['sha256'] == target.get('sha256')
                    entry['checks']['artifactContainsGame'] = (payload.get('name') == game_name
                        and payload.get('activeLevelId') == payload.get('startLevelId'))
                entry['checks']['onlyCompletedArtifactAndReportRemain'] = {p.name for p in destination.iterdir()} == {
                    'Game-Windows-x64.exe', 'export-report.json'}
            entry['checks']['stderrReportsStdoutFailure'] = '표준 출력' in stderr.decode('utf-8', 'replace')
        else:
            entry['checks']['noOutputDirectory'] = not destination.exists()
            if closed == 'stdout':
                entry['checks']['stderrReportsStdoutFailure'] = '표준 출력' in stderr.decode('utf-8', 'replace')
            else:
                failed = json.loads(stdout.decode('utf-8'))
                entry['stdoutReport'] = failed
                entry['checks']['stdoutUsageFailureJSON'] = (type(failed.get('version')) is int
                    and failed['version'] == 1 and failed.get('status') == 'failed'
                    and isinstance(failed.get('error'), str) and bool(failed['error']))
                entry['checks']['usageFailureDescribesTarget'] = '--target' in failed.get('error', '')
        entry['checks']['noExportTemporaryFiles'] = not list(output.rglob('.vibereal-export-*'))
        entry['status'] = 'PASS' if all(entry['checks'].values()) else 'FAIL'
    except BaseException as error:
        entry['error'] = type(error).__name__ + ': ' + str(error)
        entry['status'] = 'FAIL'
    finally:
        for channel, raw in [('stdout', stdout), ('stderr', stderr)]:
            path = output / (name + '.' + channel)
            path.write_bytes(raw)
            entry['streams'][channel] = {**pin(path), 'captured': channel != closed,
                'meaning': 'read endpoint deliberately closed; these empty bytes are not observed child output'
                           if channel == closed else 'actual captured child bytes'}
        entry['seconds'] = round(time.monotonic() - start, 3)
    return entry


def run(editor, project, output):
    output = reserve_output(output)
    report = {'result': 'RUNNING', 'scope': 'Actual export CLI with deliberately closed stdout/stderr pipe readers',
              'editor': str(editor), 'originalProject': str(project), 'cases': [],
              'limitations': ['No GUI/GPU/native helper/game/Wine/provider/credential-store execution.',
                             'Closed stream bytes are deliberately unobservable; only the other stream is captured.',
                             'This tests output delivery after export and usage handling, not forced termination or cancellation.']}
    original_path = copied = None
    original = None
    try:
        editor = Path(editor).resolve(strict=True)
        original_path = Path(project).resolve(strict=True)
        if not editor.is_file() or not original_path.is_file():
            raise ValueError('editor and saved project must be regular files')
        if original_path.stat().st_size > 32 << 20:
            raise ValueError('input project is too large for this driver')
        original = original_path.read_bytes()
        if len(original) > 32 << 20:
            raise ValueError('input project is too large for this driver')
        authored = json.loads(original)
        if not isinstance(authored, dict) or not isinstance(authored.get('name'), str):
            raise ValueError('expected a named saved project fixture')
        copied = output / 'source-project.vibereal.json'
        copied.write_bytes(original)
        tmp = output / 'tmp'
        tmp.mkdir()
        report.update(editor=str(editor), editorSHA256=digest(editor.read_bytes()),
                      originalProject=str(original_path), sourceSHA256=digest(original),
                      copiedProject=str(copied), scriptSHA256=digest(Path(__file__).read_bytes()))
        for name, closed, usage in [('success-stdout-closed', 'stdout', False),
                                    ('usage-stdout-closed', 'stdout', True),
                                    ('usage-stderr-closed', 'stderr', True)]:
            report['cases'].append(check_case(editor, copied, report['sourceSHA256'], authored['name'],
                                              output, tmp, name, closed, usage))
            (output / 'report.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n')
        report['sourcePreserved'] = original_path.read_bytes() == original and copied.read_bytes() == original
        report['result'] = ('PASS_REAL_NATIVE_EXPORT_CLI_IO' if report['sourcePreserved']
                            and all(case['status'] == 'PASS' for case in report['cases']) else 'FAIL_REAL_NATIVE_EXPORT_CLI_IO')
    except BaseException as error:
        report.update(result='FAIL_REAL_NATIVE_EXPORT_CLI_IO', error=type(error).__name__ + ': ' + str(error))
    finally:
        if original_path is not None and original is not None:
            report['sourcePreserved'] = original_path.is_file() and original_path.read_bytes() == original
            if copied is not None:
                report['sourcePreserved'] = report['sourcePreserved'] and copied.is_file() and copied.read_bytes() == original
            if not report['sourcePreserved']:
                report['result'] = 'FAIL_REAL_NATIVE_EXPORT_CLI_IO'
        (output / 'report.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n')
    return report


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--editor', required=True, type=Path)
    parser.add_argument('--project', required=True, type=Path)
    parser.add_argument('--output', required=True, type=Path)
    args = parser.parse_args()
    if sys.platform not in ('darwin', 'win32'):
        parser.error('Use a native Mac or Windows editor directly; Wine is not used.')
    try:
        report = run(args.editor, args.project, args.output)
    except Exception as error:
        print('FAIL: ' + str(error), file=sys.stderr)
        raise SystemExit(1)
    print(json.dumps(report, ensure_ascii=False, indent=2))
    raise SystemExit(0 if report['result'] == 'PASS_REAL_NATIVE_EXPORT_CLI_IO' else 1)
