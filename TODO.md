# TODO — Go standards, best practices and code structure

Review date: 2026-12-10. Items are ordered by priority inside each section.
Checkboxes are proposals, not commitments; each one names where the issue is and a suggested fix.

## Baseline

What was run, and the result:

| Check | Result |
|---|---|
| `gofmt -s -l cmd internal` | clean |
| `go vet ./...` | clean |
| `go test ./...` and `go test -race ./...` | all packages pass |
| `staticcheck -checks all` (current build, via `go run`) | 1 finding (ST1021, `SearchLinks` comment) |
| `deadcode ./...` | 9 unreachable functions (listed in section 3) |
| `go mod tidy -diff` | `go.sum` is not tidy |
| `go test ./... -coverpkg=./...` | 69.1% of statements |

Not run: `golangci-lint` and `govulncheck` (neither is installed), and `goreleaser check`.

Already in good shape, no action needed: context propagation and `signal.NotifyContext`, typed errors with
`errors.AsType`, atomic file writes, bounded concurrency, credentials stripped from trace dumps, `.env` ignored
and never committed, `SilenceUsage`/`SilenceErrors` set, modern idioms (`wg.Go`, range-over-int, `min`/`max`).

## 1. Security and data safety

- [ ] **Request URLs are built by string concatenation.** [`attachmentRequest`](internal/goconfluence/attachment.go)
  does `BaseURL.String() + downloadURL` with a link taken from the API response. A link such as
  `@other.host/x` resolves to `other.host`, and the bearer token is sent there (confirmed with
  `url.ParseRequestURI`). Build with `BaseURL.JoinPath` / `ResolveReference` and reject a result whose scheme
  or host differs from `BaseURL`. Same pattern in [`getEndpoint`](internal/goconfluence/api.go).
- [ ] **Page content is written into raw HTML/Markdown unescaped.** For example `renderMacroAnchor`
  (`<a id="…">`) and `renderMacroGliffy` (image alt) in
  [render_ac_structuredmacro.go](internal/confluenceplugin/render_ac_structuredmacro.go). Use
  `html.EscapeString` for attribute values and audit the other `writeString` call sites.
- [ ] `// #nosec G402` in [http_client.go](internal/goconfluence/http_client.go) has no justification; it
  becomes unnecessary once verification is on by default.

## 2. Tooling, CI and release

- [ ] Add a `.golangci.yml` (v2 format) and a lint job. Suggested minimum: `errcheck`, `govet`, `staticcheck`,
  `unused`, `ineffassign`, `errorlint`, `gocritic`, `revive`, `bodyclose`, `gosec`, `nolintlint`, `misspell`,
  `unparam`, plus `gofumpt`/`goimports` as formatters.
- [ ] Pin developer tools to the module instead of relying on globally installed binaries: the local
  `staticcheck` was built with Go 1.23.4 and cannot load a `go 1.27` module. Use `tool` directives
  (`go get -tool …`) or `go run pkg@version` from a Makefile.
- [ ] Add a `Makefile` (or Taskfile) with `build`, `test`, `race`, `cover`, `lint`, `fmt`, `tidy` targets, so
  the README, CI and local runs share one definition.
- [ ] [go.yml](.github/workflows/go.yml):
  - run `go test -race` and publish coverage;
  - add `govulncheck ./...` and `goreleaser check` (a config error is currently only found at tag time);
  - use `go-version-file: go.mod` instead of repeating `'1.27'` in both workflows;
  - add a `windows-latest` (and `macos-latest`) matrix entry: [storage/file.go](internal/storage/file.go) has
    Windows-specific logic (reserved names, rename races) that CI never executes;
  - set `permissions: contents: read`.
- [ ] Add `.github/dependabot.yml` for `gomod` and `github-actions`, and pin actions by commit SHA.
- [x] [.goreleaser.yaml](.goreleaser.yaml): inject commit and build date with the version in `ldflags`;
  replace deprecated `archives.builds` with `ids` and `format_overrides.format` with `formats`. In
  [release.yml](.github/workflows/release.yml), pin GoReleaser to the v2 release line.
- [x] Replaced the build-tagged generator tests with `//go:generate` directives and standalone tools in
  `internal/tools/`; updated the README commands.

## 3. Project layout and code structure

Current internal dependencies:

```mermaid
graph LR
  cmd[cmd/conf2md] --> config
  cmd --> confluence
  cmd --> exporter
  config --> flavor
  confluence --> goconfluence
  exporter --> confluenceplugin
  exporter --> flavor
  exporter --> gliffy
  exporter --> goconfluence
  exporter --> mkdocs
  exporter --> storage
  exporter --> tableplugin
  confluenceplugin --> bufpool
  confluenceplugin --> emoji
  confluenceplugin --> flavor
  confluenceplugin --> goconfluence
  confluenceplugin --> storage
  flavor --> bufpool
  tableplugin --> bufpool
```

- [x] Changed the module path to `github.com/c4rth/conf2md` and rewrote internal imports to match, enabling
  canonical module-qualified package paths.
- [x] Renamed `internal/converter` to `internal/exporter` and the package to `exporter`, distinguishing it from
  the upstream `html-to-markdown/v2/converter` package.
- [x] Consolidated Confluence client construction behind `NewSource(APIOptions)`, moved page lookup and child
  sorting helpers onto `Source`, and removed the CLI's direct `goconfluence` dependency.
- [ ] **Single source of truth for the Markdown flavor.** `config` imports `flavor` only to re-export two
  constants and validates the name, while [`flavor.New`](internal/flavor/flavor.go) silently falls back to
  pymdownx for an unknown name. Add `flavor.Parse(name) (Flavor, error)` (or a typed `flavor.Name`) and
  validate there.
- [ ] **Configuration loading in [root.go](cmd/conf2md/root.go).** Flags are bound twice: `StringVarP(&args.X)`
  and Viper, after which `args = resolveArgs(settings)` overwrites the struct. Declare flags without a target
  variable, or `viper.Unmarshal` into the struct. Rename `config.CmdLineArgs` (it also holds env and
  config-file values) to `Config` or `Settings`.
- [x] Slimmed `OutputWriter` to write operations, including streaming, and added `storage.FileSystem` as its
  filesystem-backed implementation. Local input now uses `os.ReadFile` directly.
- [x] Removed production-only helpers and unused table options; test-only conversion, rendering, crawler, and
  API-client helpers now live in `_test.go` files.
- [x] Unexported `exporter.Crawler` as `crawler`; its references are package-local.
- [x] **Long parameter lists.** Grouped the page crawl/export arguments in `pageRequest`, render dependencies in
  `renderOptions`, and Gliffy conversion data in `diagramInput`.
- [x] **Generic resolver singleflight.** Replaced `Resolver.do` with `call[T]`; waiter cancellation and panic
  forwarding are preserved without adding a dependency.
- [x] **Macro dispatch registry.** Replaced the structured-macro switch with a `map[string]macroRenderer` and
  updated the documentation test to read registry keys directly.
- [x] **Third-party provenance.** Added [NOTICE](NOTICE) with verified origins, licenses and local adaptations,
  manual update steps, and an explicit caveat about the historical draw.io mapping's GPLv3/commercial licensing
  versus this repository's MIT license.

## 4. CLI behaviour

- [x] **Flag defaults.** Removed hand-written defaults from flag descriptions; pflag now appends each default
  once.
- [x] **Validation errors.** Removed the help dump from `RunE`; usage errors are logged once to stderr by the
  CLI entry point without printing the full help.
- [x] **Exit codes.** Usage errors (invalid flags/arguments and invalid export options) now return `2`;
  partial exports return `3`. Updated the README.
- [x] **Debug and JSON-dump flags.** Replaced `-d/--debug` and its argument rewriting with `--log-level`
  parsed by `zerolog.ParseLevel`, plus an independent `--dump-json` option.
- [x] **Global logger.** Constructed the logger once in `main` and injected it into command/config setup.
  `exitCode` now only maps errors to statuses; logging is handled separately.
- [ ] **Config file discovery is too broad.** Any `config.*` in the working directory with a Viper-supported
  extension is loaded, which collides with unrelated projects. Use a specific name (`.conf2md.yaml`) and add
  `--config`.

## 5. Error handling and logging

- [ ] Use `errors.New` where `fmt.Errorf` has no verb (11 sites, e.g. [config.go](internal/config/config.go),
  [includes.go](internal/confluenceplugin/includes.go)). The duplicated
  `"detailssummary macro requires a Confluence connection"` should be one sentinel.
- [ ] Use `%q` instead of `'%s'` (14 sites) so empty and whitespace values stay visible.
- [ ] Add context where errors cross a package boundary. Bare `return err` versus `%w`: `goconfluence` 23 / 4,
  `gliffy` 20 / 6, `storage` 10 / 0.
- [ ] `requestJSON` returns `io.EOF` to signal an empty response
  ([request.go](internal/goconfluence/request.go)); it reaches callers of `SendSearchRequest` and `GetContent`
  as a bare `EOF`. Use a dedicated unexported sentinel.
- [ ] Give expected conditions a sentinel or typed error that callers can match, e.g. page not found in
  `GetPageID`.
- [ ] `Resolver.GliffyReferences` discards the parse error and returns `nil`; log or return it.
- [ ] `gliffyReferenceJobs` appends to `failures.errs` directly instead of using `failures.add`
  ([attachments.go](internal/exporter/attachments.go)).
- [ ] Pick one style for wrap messages: `"get content by ID"` (imperative) and `"searching page ID"` (gerund)
  are both in use.
- [ ] Logging: 12 `Msgf` calls interpolate titles and paths into the message. Keep messages constant and move
  values to fields (`.Str("title", …)`).
- [ ] Optional: `zerolog` is imported by six packages, including reusable ones (`goconfluence`,
  `tableplugin`). Accepting `*slog.Logger` there would keep the logging backend a `cmd` decision.
- [ ] Optional: no retry or backoff on `429`/`503`; honouring `Retry-After` would make large exports more
  robust.

## 6. Tests

- [ ] **Raise coverage where logic is dense.** With `-coverpkg=./...`: `gliffy` has 26 functions never
  executed, `confluenceplugin` 24, `tableplugin` 9. In-package numbers are far lower (`tableplugin` 0.3%,
  `flavor` 6.2%, `confluenceplugin` 35%) because they are exercised mostly through `exporter` tests. Add
  table-driven tests next to the code.
- [ ] **Fixtures are outside version control.** `tests/` is git-ignored (source, result, gliffy, mapping), so
  CI cannot use them and `playground_test.go` only works locally. Move the non-private ones to `testdata/` and
  add golden-file tests with an `-update` flag.
- [ ] **Add fuzz tests** for the parsers of untrusted input: `storage.SanitizeFilename`, `gliffy.Convert`,
  `confluenceplugin.ParseStorage`, `splitReportColumns`.
- [ ] Only 2 of 126 tests call `t.Parallel()`; enabling it also exercises the concurrent paths under `-race`.
- [ ] `internal/bufpool` has no test file.
- [ ] `cmd/conf2md` is at 46%: test the root command through `SetArgs`/`SetOut`/`SetErr`.

## 7. Documentation and style

- [ ] Add a package comment to the 11 packages that lack one (only `bufpool` and `flavor` have it); a
  `doc.go` per package works well.
- [ ] Godoc cleanup, mostly in `goconfluence`: `SearchLinks` comment form (ST1021), undocumented
  `confluenceplugin.Plugin` and the `flavor` constants, typos (`querys`, `searchng`, `lastest`), the
  `getSearchEndpoint` comment copied from `getContentEndpoint`, and `// NewAPI implements API constructor`.
- [ ] Small idiom fixes: `new(API)` plus field assignments → composite literal; `"GET"` → `http.MethodGet`
  (2 sites); `if found { switch … }` → early return in `renderAcStructuredMacro`.
- [ ] Check `SearchLinks.Context`, tagged `json:"content"` in [search.go](internal/goconfluence/search.go);
  it looks like a typo for `context`. The field is unused, so removing it is also an option.
- [ ] README: add an install section (`go install …`, release binaries), correct the GoReleaser claim (see
  section 2), and document the output-directory clean-up and the TLS behaviour.
- [ ] Add `CHANGELOG.md` and a short `CONTRIBUTING.md` (build, test, lint, fixture regeneration).
