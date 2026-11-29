<!--
SPDX-FileCopyrightText: 2026 Josef Gallmetzer

SPDX-License-Identifier: CC0-1.0
-->

# Skills

The agent skill lives at [skills/open-data-hub-cli/SKILL.md](../skills/open-data-hub-cli/SKILL.md) and is structured for ClawHub/OpenClaw registries.

Frontmatter declares `odh` under `metadata.openclaw.requires.bins` with Homebrew (`galjos/odh/odh`) and Go (`github.com/galjos/odh-cli/cmd/odh@v0.7.3`) installers.

Publish to ClawHub after releasing the matching CLI version:

```bash
clawhub inspect open-data-hub-cli --versions
clawhub skill publish "$(pwd)/skills/open-data-hub-cli" --version 0.7.4 --clawscan-note "Uses network access only through the odh CLI to query public Open Data Hub endpoints. Declares odh as a required binary with Homebrew and Go installer hints."
```
