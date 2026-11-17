# Vendored skills

Every agent working in this repository loads its skills from here, so cloud
runs and CI see exactly what a local session sees. `.claude/skills` and
`.agents/skills` are links to this directory: Claude Code reads the first,
Codex the second.

Each skill is a pinned copy. Do not edit one in place; update it from its
source and change the commit below in the same pull request.

| Skill | Use it for | Source | Pinned at | License |
| --- | --- | --- | --- | --- |
| `domain-driven-design` | Contexts, language, aggregates, where rules live | github.com/mikezupper/domain-driven-design-skill | `c29789e3d6d8` | MIT |
| `designing-data-intensive-applications` | Storage, consistency, logs, failure handling, scaling | github.com/mikezupper/designing-data-intensive-applications-skill | `700101bcf7f9` | MIT |
| `enterprise-integration-patterns` | Messages, feeds, idempotent receivers, retries | github.com/mikezupper/enterprise-integration-patterns-skill | `d132bed6f300` | MIT |
| `test-driven-development` | Test-first work, test lists, reviewing tests | github.com/mikezupper/test-driven-development-skill | `2daef2aef486` | MIT |
| `sense-of-style-writing` | Every document, comment, commit and PR description | github.com/mikezupper/the-sense-of-style-writing-skill | `e93499a48ef1` | MIT |
| `beads` | Tracking work with `bd` | github.com/mikezupper/beads-skill (`skills/beads`) | `283dbe17de66`, written for `bd` 1.2.2 | MIT |
| `gyral` | Web components and apps | github.com/gyraljs/gyral (`skills/gyral`), written by `npx @gyral/mcp@0.3.10 skill` | Gyral 0.3.10 (see `gyral/VERSION`) | MIT (`gyral/LICENSE`, `gyral/NOTICE`) |
| `modern-css` | All CSS | github.com/mikezupper/modern-css-skill | `52a9eb3e5480` | MIT |
| `semantic-html` | All HTML | github.com/mikezupper/semantic-html-skill (`skills.md`, renamed `SKILL.md`) | `2f804ed7fc46` | CC BY 4.0 |
| `google-seo-fundamentals` | The public site's pages | github.com/mikezupper/google-seo-skill | `86842312b6b8` | MIT |

What a copy holds: `SKILL.md`, `references/`, the Codex agent profile in
`agents/` where the source has one, the license, and the examples for
`modern-css` and `semantic-html`. `semantic-html` has no `references/` and no
license file: its `SKILL.md` names its license. Each source's README,
changelog, evals and repository tooling are left out.

## Updating a skill

```bash
# From a checkout of the source at the new commit, for a skill that keeps SKILL.md at its root:
rm -rf skills/<name> && mkdir skills/<name>
cp -r <source>/SKILL.md <source>/references <source>/LICENSE skills/<name>/   # plus agents/ or examples/ when present

# Gyral: from web/, with the matching @gyral/core installed
npx @gyral/mcp@<version> skill --dir ../skills/gyral
```

Then update the commit in the table above.

## Never

- Run `bd setup codex`, or `bd init` without `--skip-agents`. Both overwrite
  `.agents/skills/beads/SKILL.md`, which is this directory's `beads/SKILL.md`,
  with beads' own short stub.
