# CLAUDE.md

OpenTofu/Terraform provider for the Rebrickable API v3, built on the Plugin Framework.

- `internal/rebrickable` is the HTTP client, `internal/provider` the resources. Keep them small.
- Tests run the provider against the fake API in `internal/provider/fake_test.go`; extend it with every new endpoint.
- After a schema or example change run `go generate ./...` and commit `docs/`.
- The repo will be public: no tokens, set lists or personal data in code, tests or commits.
- Commits: one short line.
