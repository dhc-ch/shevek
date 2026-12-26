# Contributing to Shevek

Bug reports, ideas, documentation and code are welcome. Everyone who takes part follows the
[code of conduct](CODE_OF_CONDUCT.md).

- **A question or an idea:** open a [discussion](https://github.com/dhc-ch/shevek/discussions).
- **A bug:** open an [issue](https://github.com/dhc-ch/shevek/issues/new/choose).
- **A vulnerability:** report it privately, as the [security policy](SECURITY.md) explains.

## Before you write code

Send small fixes directly as a pull request. Open an issue first for anything that adds a feature,
changes the API, adds a dependency or changes the database, so that you don't write something that
can't be merged.

AWX's clients must keep working: the `awx` CLI, the `awx.awx` collection and the Terraform provider.
Where AWX has an endpoint, a field or an error message, Shevek has the same one.

## Set up

You need Go (the version in `go.mod`), Node 22, git and make. `make links` also needs Python 3.

```sh
git clone https://github.com/dhc-ch/shevek.git
cd shevek
make ui build        # the web UI, then the binary that embeds it
make test            # vet, and the short test suite
```

The tests start their own PostgreSQL 16, whose binaries they download on the first run. It refuses to
run as `root`. To use another server, set `SHEVEK_TEST_DATABASE_URL`. To run Shevek itself, see
[Development](docs/development.md).

## Test your change

Run the tests of what you changed. CI runs the rest on your pull request.

| You changed | Run |
|---|---|
| Go code | `make test lint`, then the full tests of the area: `go test ./test/ -run TestSurvey` |
| The web UI | `make test-ui lint-ui` |
| The Helm chart | `helm lint deploy/helm/shevek` |
| Documentation | `make links` |

`make test-full` runs every Go test, with the race detector. Tests that run jobs need
`ansible-runner` on the `PATH`; without it, they are skipped.

## What a change needs

- **Tests** that fail without it.
- **Documentation:** the page of `docs/` about it, and its row in [docs/parity.md](docs/parity.md) if
  it's a feature.
- **Formatted code:** `gofmt` for Go.
- **Generated files,** when you add or change a setting or an environment variable: run
  `go run ./cmd/gendocs`, and commit what it changes.
- **A new migration,** when you change the database: add `internal/db/migrations/NNNN_name.sql`, with
  the number after the last one. Never edit a migration that is on `main`.
- **Translations:** wrap the UI's texts in `tr()`, and add the French text to
  `ui/src/locales/fr.json` ([Translations](docs/translations.md)). If you don't speak French, say so
  in the pull request.
- **Dependencies** at an exact version, under a license that `make licenses` and `npm run build`
  accept.

Using an AI assistant is fine; much of Shevek is written with one. You answer for what you send: read
it, run it, and be able to explain it.

## License

Shevek is under the [Apache License 2.0](LICENSE). By sending a contribution, you agree that it is
under the same license, as its section 5 says. There is no contributor agreement to sign. Only send
code that you have the right to send, and name its origin if it comes from another project.
