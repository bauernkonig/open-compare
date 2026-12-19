# Contributing

## Workflow

- One branch per workstream issue: `core/*`, `service/*`, `gui/*`, `infra/*`.
- No direct pushes to `main`. Open a PR; CI must pass.
- Keep changes inside your silo (see `.github/CODEOWNERS`). Cross-silo
  changes need the shared contract (`internal/model.ChangeSet`) reviewed first.
- Conventional Commits: `feat:`, `fix:`, `docs:`, `chore:`, `test:`, `refactor:`.

## Checks

```sh
make check
```

`testdata/` is gitignored and tests skip silently without fixtures —
`make check`/`make test` regenerate via `cmd/genfixtures` first. Never
commit generated fixtures.

## Legal docs

Real client documents are confidential. Never commit them. Use generated
fixtures or fully anonymized corpus samples only.

## License

Contributions are under Apache-2.0 (see `LICENSE`).
