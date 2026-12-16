# Architecture decision workflow

We use [MADR 4.0](https://adr.github.io/madr/) and
[`adrs` 0.13.1](https://github.com/joshrotenberg/adrs/releases/tag/v0.13.1).
See the [decision index](index.md). Defaults are in [adrs.toml](../../adrs.toml).

## Setup

Rebuild the devcontainer after pulling the tooling change, then run:

```sh
adrs --version
adrs config
adrs list
adrs doctor
```

The pinned prebuilt CLI is a development tool. No Rust toolchain, documentation
server, or MCP service is needed. Go remains the product implementation language.

## Author and review

From the repository root:

```sh
adrs new "Describe one architectural decision"
adrs status 12 accepted
{
  printf '# Architecture decision records\n\n'
  adrs generate toc
} > docs/adr/index.md
adrs doctor
```

The number `12` is illustrative: use the number printed by `adrs new`.
New records start **proposed** and do not open an editor automatically.
Fill in context, drivers, considered options, decision outcome, consequences, and
confirmation. Remove unused optional template sections and all placeholders.
Document evidence and implementation limits; acceptance is not implementation.

Use lowercase lifecycle values: `proposed`, `accepted`, `rejected`, `deprecated`,
or `superseded`. The maintainer approves decisions through review. Do not mark a
recommendation accepted just because its experiment passed.

## Replace a decision without losing history

After review, use the tool's reciprocal supersession workflow. For a replacement
that already exists (as ADR-0011 replaced ADR-0005):

```sh
adrs status 11 accepted
adrs status 5 superseded --by 11
adrs link 11 Supersedes 5
{
  printf '# Architecture decision records\n\n'
  adrs generate toc
} > docs/adr/index.md
adrs doctor
```

In the pinned CLI, `status --by` may already add both links; inspect the
front matter and remove any duplicate entry.
Inspect both records after status/link changes. Alternatively, when
creating an already-approved replacement, use
`adrs new --status accepted --supersedes NUMBER "Replacement title"`.
Do not use that option for an unapproved proposal: it changes the previous record.

Preserve accepted reasoning and IDs. Add a replacement rather than silently
rewriting an accepted choice. Correct factual errors with review. The initial
migration preserved IDs 1-7; ADR-0006 captures the maintainer's Kubernetes change
before the former deployment proposal was accepted.

`index.md` is generated from the tool's table of contents with a stable heading.
Regenerate it when records are added or renamed.
`adrs doctor` treats warnings as errors; keep numbering, metadata, and links valid.
