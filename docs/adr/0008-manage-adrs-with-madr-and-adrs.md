---
number: 8
title: Manage ADRs with MADR and adrs
status: accepted
date: 2026-12-14
---

# Manage ADRs with MADR and adrs

## Context and Problem Statement

The initial decisions lived in one file. The maintainer requested a recognized
framework, separate records, and development-container tooling.

## Decision Drivers

- Concise context, options, reasoning, consequences, and confirmation.
- Versioned Markdown with no hosted service or custom helper scripts.
- Tool-supported numbering, lifecycle, supersession, and validation.

## Considered Options

- MADR 4.0 with the `adrs` CLI.
- Nygard records with Bash `adr-tools`.
- Log4brains publishing or a custom documentation workflow.

## Decision Outcome

Chosen option: [MADR 4.0](https://adr.github.io/madr/) and
[`adrs` 0.13.1](https://github.com/joshrotenberg/adrs/releases/tag/v0.13.1).
Keep numbered files in this directory and configure defaults in
[adrs.toml](../../adrs.toml). Use YAML metadata and the MADR full template,
omitting optional sections where they add no value.

Install the pinned prebuilt CLI through the devcontainer GitHub-release feature.
This is developer tooling, not a Rust toolchain or product runtime dependency.
Do not enable the CLI's optional MCP service automatically.

### Consequences

- Good: plain files remain usable without the tool; no documentation server.
- Good: built-in status, link, supersession, index, and health commands.
- Bad: tool format/support must be rechecked when upgrading the pinned release.
- Neutral: template headings do not replace architectural judgment or tests.

### Confirmation

Run `adrs doctor` and verify create/status/supersede behavior in a scratch repository.
See the [contributor guide](../../CONTRIBUTING.md) for the workflow.
Original decision IDs 1-7 are preserved.
