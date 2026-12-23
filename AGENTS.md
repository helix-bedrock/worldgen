# AGENTS.md

Rules for AI coding agents working in this repo. Also read the org-wide rules in
`../.github/AGENT_RULES.md` (online:
<https://github.com/helix-bedrock/.github/blob/main/AGENT_RULES.md>). Where they
disagree, this file wins for this repo.

## What this repo is

Bedrock world generation that must match BDS block for block. Standard
library only, plus helix-data's stdlib-only data package. Only the newest game
version is kept, at the repo root; older versions are not kept. It never
imports the engine.

## No hard-coded values (strict)

No raw strings, keys, IDs or numbers for things that have a name: use typed values, or one named
constant in the package that owns them. Values belong to their type as fields and methods, come from
the game data or a rule, and have one source; no copied code and no special cases. What a server
owner may want to change goes in the config. Never add a new one, fix what you touch. Full rule:
"No hard-coded values" in `../.github/AGENT_RULES.md`.

## Invariants: do not break these

1. Output matches BDS (currently 1.26.60). Check changes with bdsdiff against
   a BDS world of the same seed. Do not guess vanilla behaviour.
2. Optimize for the lowest memory and the highest speed, but an optimization
   that changes the generated world so it no longer matches BDS is not worth
   it. Before and after: `WORLDGEN_FINGERPRINT=<file> go test -run Fingerprint ./overworld`
   must give the same hash.
3. Never paste decompiled Mojang code; use it only to understand behaviour.
4. No package-level mutable state, no panics.
