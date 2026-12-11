The checked-in runtime artifacts and capabilities manifest predate the current
template contract. Rebuild all native UI helpers first, then run
python3 tools/build_game_templates.py and release packaging. The generator publishes
manifest version 6, including Windows project compression version 1, only after it
has built all three current runtime templates. The Windows player reads both legacy
raw payloads and deterministic gzip overlays; the editor uses gzip only when it
reduces the complete appended overlay, including its format footer. Mac
game.json remains a deflated ZIP member.

The dedicated gameplayer build excludes this directory to avoid recursive bundles.
The editor rejects missing, malformed or incompatible manifests before creating
export output; existing game files and authored data stay intact. Do not relabel an
older binary by changing the manifest by hand. Run python3 tools/verify_release.py
after packaging to check manifest contracts, hashes, signatures and embedded
UI/template consistency.
