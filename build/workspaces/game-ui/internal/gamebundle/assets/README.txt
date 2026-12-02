Build these native runtime templates with python3 tools/build_game_templates.py.
The dedicated gameplayer build excludes this directory to avoid recursive bundles.

The generator publishes capabilities.json manifest version 2 with projectVersion 9,
meshVersion 2, desktopVersion 1 (UI/host) and engineVersion 3 (host/engine), plus
the SHA-256 hashes of all three runtime templates. These version numbers describe
separate contracts. A template's project version alone does not establish its
compatibility with the editor's UI and engine communication.

The editor rejects missing, malformed or incompatible manifests, including version
1, before creating export output; existing game files and authored data stay intact.
Rebuild all native UI helpers first, then run the template generator and release
packaging. Do not relabel an older binary by changing the manifest by hand.
Run python3 tools/verify_release.py after packaging to check version 1.12.0 build 13,
the manifest contracts, hashes, signatures and embedded UI/template consistency.
