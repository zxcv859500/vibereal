# Initial checkpoint-order test fixture failure

The first targeted run failed only `TestSavegameCheckpointLevelIDsAreStrictAndOrdered/malformed_section_length`. The test attempted to replace the literal `1:` in its generated bundle; the actual first section length had multiple digits, so the checkpoint bytes were unchanged and the parser correctly accepted them.

The fixture now prefixes `0` to the actual first section length, producing a non-canonical leading-zero length. The same targeted command passed afterward. This was a test input construction issue; product code was not changed to satisfy the failed expectation.
