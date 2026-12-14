---
worth: yes
added: 2026-12-14
---
# Ship an agrouter skill for Claude Code and Codex marketplaces

Add a skill inside this repository that knows how to install agrouter and how to use it once installed.
Distribution is a marketplace entry for Claude Code and Codex: the user adds the marketplace and invokes
something like `/agrouter` or `/agrouter-setup`. The skill runs a human input loop — first ask what the
user wants to do, then walk them through what the tool can do (decision vs `exec` mode), installing it,
and configuring it for the repository currently being worked on (writing the local config layer: selected
CLIs, models, efforts, classifier provider and key placement, request policies).

Open design questions before the work starts:

- one skill or two (`/agrouter` for using it, `/agrouter-setup` for install+configure), or one skill with a
  setup branch;
- packaging for each host: Claude Code plugin/marketplace layout vs Codex's plugin format, and whether the
  skill file can be shared between both or needs per-host copies generated in CI;
- where the skill lives in the repo (`skills/` at root, or a `plugin/` directory) and how it stays in sync
  with the README's install instructions (`scripts/install.sh`, `scripts/install-windows.ps1`, release
  archives);
- the setup flow's config writes: local `.agrouter` config file vs global, and it must never put a real
  classifier API key into a committed file.

The skill must respect the existing rules: no catalog names hardcoded in it beyond what config owns, and
`cmd/agrouter/guard_test.go`-style discipline if any Go ever generates it.
