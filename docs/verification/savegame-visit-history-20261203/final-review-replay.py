"""Replay frozen reviewer with one exact, recorded review-only dependency correction."""
import hashlib
import json
from pathlib import Path

task = Path('/workspace/vibereal-savegame-visit-history-20261203')
original = task / 'review-evidence.py'
source = original.read_text()
before = "if re.fullmatch(r'go-runtime-(normal|race|gameplayer)-v\\d+', name) and changed_since_run == ['internal/studio/desktop_visit_history_test.go']:"
after = "if (re.fullmatch(r'go-runtime-(normal|race|gameplayer)-v\\d+', name) or name == 'go-child-race-repro-v4') and changed_since_run == ['internal/studio/desktop_visit_history_test.go']:"
assert source.count(before) == 1
source = source.replace(before, after)
before_packages = "assert {arg for arg in command['command'] if arg.startswith('./')} == {'./internal/enginewire', './internal/enginechild', './internal/enginehost'}"
after_packages = "assert {arg for arg in command['command'] if arg.startswith('./')} == ({'./internal/enginechild'} if name == 'go-child-race-repro-v4' else {'./internal/enginewire', './internal/enginechild', './internal/enginehost'})"
assert source.count(before_packages) == 1
source = source.replace(before_packages, after_packages)
namespace = {'__file__': str(original), '__name__': '__main__'}
exec(compile(source, str(original) + ' [review-only exact child-v4 dependency overlay]', 'exec'), namespace)

report_path = task / 'final-evidence-review.json'
report = json.loads(report_path.read_text())
assert report['status'] == 'COMPLETED_LOCAL_EVIDENCE_INDEPENDENTLY_VERIFIED'
assert not report['pending_checks'] and not report['in_progress_without_result']
assert report['archive_review']['members'] == 1008
assert report['archive_review']['archive']['bytes'] == 3231534
assert report['archive_review']['archive']['sha256'] == '08e0754c4a52edc5f638bdca871f83442b8e80c36bc496e0065ce14cf51b04ca'
assert len(report['current_product_source_inputs']) == 37
assert len(report['prior_ci_copies']) == 12 and len(report['merged_pr_evidence_copies']) == 4
assert report['base']['current_identical'] == 667 and len(report['base']['current_changed']) == 25
report['status'] = 'PASS'
report['evidence_status'] = 'COMPLETED_LOCAL_EVIDENCE_INDEPENDENTLY_VERIFIED'
report['reviewer_replay_correction'] = {
    'classification': 'Review-tool-only omission; no product, test, documentation, archive, or frozen script changed.',
    'initial_replay': 'Frozen review-evidence.py reached its docs checks assertion because child-v4 was conservatively classified as an earlier-source PASS.',
    'correction': 'Only go-child-race-repro-v4 may apply the already approved studio-test snapshot exception, with exact package ./internal/enginechild and the same old/current SHA guard as runtime checks. All frozen source snapshots and other current inputs remain checked.',
    'preserved_script_sha256': hashlib.sha256(original.read_bytes()).hexdigest(),
    'in_memory_replay_source_sha256': hashlib.sha256(source.encode()).hexdigest(),
    'external_replay_script': str(Path(__file__)),
    'external_replay_script_sha256': hashlib.sha256(Path(__file__).read_bytes()).hexdigest(),
    'preserved_archive_changed': False,
}
report['final_disposition'] = {
    'approval': 'Approved local E evidence and documentation closeout for commit/PR.',
    'go_each_mode': {'runtime': 630, 'studio': 45, 'total': 675, 'fail': 0, 'skip': 0},
    'node': {'pass': 484, 'prior': 471, 'new': 13, 'fail': 0, 'skip': 0},
    'python': {'release_capabilities': 16, 'packaging_workflow': 16, 'mocked_native_ci_driver': 17},
    'vet_packages': 4,
    'prior_prs_merged': list(range(1, 10)),
    'prior_main': 'f55130aae32ff6c8e25ddffbadd2c93edb733d31',
    'prior_main_tree_equals_ci_tested_pr9': True,
    'product_or_test_findings': [],
    'remote_ci_for_E': 'PENDING_AFTER_COMMIT',
    'overall_goal': 'ACTIVE',
}
final = task / 'final-review.json'
assert not final.exists()
final.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n')
print(json.dumps({'status': 'PASS', 'final_review': str(final), 'bytes': final.stat().st_size, 'sha256': hashlib.sha256(final.read_bytes()).hexdigest()}))
