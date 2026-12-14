# Agent skills

Project-local agent skills. Each directory is a verbatim copy of an upstream
skill, so refreshing one is a plain re-copy rather than a merge.

| Skill | Upstream | Revision | Installed |
| --- | --- | --- | --- |
| `mygo-maintenance/` | `egoist/mygo` at `cmd/mygo/template/shared/.agents/skills/mygo-maintenance` | `c971c903` (2026-11-01) | 2026-11-01 |

`mygo-maintenance` covers MyGo lifetime, identity, threading and testing rules
for `github.com/egoist/mygo`.

## Updating

`mygo-maintenance` ships with the MyGo CLI. From the repository root:

```sh
go tool mygo install-skills .
```

It replaces the bundled files and leaves unrelated skills and extra files
alone.
