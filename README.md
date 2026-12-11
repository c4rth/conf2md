# conf2md

## Build and test

If `proxy.golang.org` returns HTTP 403, let Go fall back to fetching modules
directly from their source repositories:

```powershell
$env:GOPROXY = 'https://proxy.golang.org|direct'
```

```sh
export GOPROXY='https://proxy.golang.org|direct'
```

```sh
go test ./...
go build -trimpath -ldflags='-s -w' -o bin/conf2md ./cmd/conf2md
```

Local builds report `dev` with `--version`. To set the version, commit and build
date manually, add `-X main.version=1.2.3 -X main.commit=abc1234 -X main.date=2026-01-31`
to `-ldflags`. GoReleaser injects all three automatically and builds for Linux,
Windows, and macOS on amd64 and arm64.

Shell completion is available through `conf2md completion bash|zsh|fish|powershell`.

Exit codes: `0` success, `1` execution or configuration failure, `2` invalid
flags or arguments, and `3` the export finished but some pages or attachments
failed (each failure and a summary count are logged).

## Supported macros

[MACROS_TAGS.md](MACROS_TAGS.md) lists every Confluence Data Center 10.2 macro
and whether conf2md supports it. A unit test
(`internal/confluenceplugin/macro_docs_test.go`) fails when that file and the
structured-macro renderer registry disagree, so update both together.

Currently handled: `anchor`, `code`, `noformat`, `details`, `detailssummary`,
`excerpt`, `excerpt-include`, `expand`, `include`, `info`, `tip`, `note`,
`warning`, `panel`, `section`, `status`, `toc`, `view-file`, `gliffy`.

Page Properties reports (`detailssummary`) fetch storage bodies in each search
batch rather than requesting every result page separately.

### Regenerate diagram fixtures

Regenerate the Draw.io diagrams from the local fixtures with:

```sh
go generate -tags playground ./internal/exporter
```

This requires the local fixtures in `tests/gliffy/` and overwrites their
`*_converted.drawio` outputs in `tests/gliffy/drawio/`.

### Regenerate emoji.json

`internal/emoji/emoji.json` is the `emoji` dictionary from the
[pymdown-extensions Emojione database](https://github.com/facelessuser/pymdown-extensions/blob/main/pymdownx/emoji1_db.py).
To download it again and overwrite `emoji.json` (requires network access):

```sh
go generate -tags emojigen ./internal/emoji
```

## Confluence

### Configuration

If present, `.env` in the current working directory is loaded automatically:

All options use the same precedence: explicit flags, environment variables,
`.env`, `config.yaml` (or another Viper-supported `config` file in the current
directory), then flag defaults. Existing environment variables are not
overwritten by `.env`. Explicit boolean flags such as `--children=false`
override environment/config values.

| Flag / config key | Environment variable | Default |
|---|---|---|
| `space` | `CONF2MD_SPACE` | empty |
| `page` | `CONF2MD_PAGE` | empty (required) |
| `output` | `CONF2MD_OUTPUT` | `output` |
| `url` | `CONF2MD_URL` | empty |
| `api` | `CONF2MD_API` | `/rest/api` |
| `token` | `CONF2MD_TOKEN` | empty |
| `children` | `CONF2MD_CHILDREN` | `true` |
| `local` | `CONF2MD_LOCAL` | `false` |
| `markdown` | `CONF2MD_MARKDOWN` | `pymdownx` (or `gfm`) |
| `log-level` | `CONF2MD_LOG_LEVEL` | `info` |
| `dump-json` | `CONF2MD_DUMP_JSON` | `false` |
| `timeout` | `CONF2MD_TIMEOUT` | `2m` |
| `concurrency` | `CONF2MD_CONCURRENCY` | `4` |

The converter always generates `mkdocs.yml`.

`markdown` (`-m`) selects the Markdown flavor. `pymdownx` (default) uses
pymdown-extensions syntax (`!!!`/`???` admonitions, `=== "tab"`, `==highlight==`,
`~sub~`, `^sup^`, `{: style}` image sizes). `gfm` uses GitHub Flavored Markdown:
alerts (`> [!NOTE]`), `<details>` for collapsible content, bold titles instead
of tabs, and `<mark>`, `<sub>`, `<sup>` and `<img>` HTML tags.

`timeout` limits each Confluence HTTP request, including downloading the
response body. It accepts Go durations such as `30s` or `5m`; `0` disables it.
Connection establishment has a separate 30s dial timeout and 10s TLS handshake
timeout, even when the overall request timeout is disabled.
`concurrency` bounds how many pages are crawled in parallel and, for each page, how
many attachments are downloaded in parallel. The navigation in `mkdocs.yml` keeps the
page order whatever the concurrency. Attachments are streamed to disk, so large
files are not held in memory. Writes to the same destination are serialized to
avoid Windows file-replacement conflicts; downloads remain parallel.
The shared HTTP client retains at least `concurrency` idle connections per host
and supports HTTP/2 and automatic gzip decompression.
Page requests include attachment metadata and child-page positions. Expanded
listings are reused, fetching only advertised next pages. Each export starts
with a clean `docs` directory; attachments are downloaded again on each run.
Press Ctrl-C (or send `SIGTERM`) to cancel an in-progress export.

A missing `.env` is allowed; an unreadable or malformed file logs a warning.
Invalid configuration files stop the command with an error. Keep API tokens out
of version control; `.env` is already ignored.

#### Cloud Token - scopes

- Readonly
    - readonly:content.attachment:confluence
- Search
    - search:confluence
- Read
    - readonly:content.attachment:confluence
    - read:account
    - read:confluence-content.all
    - read:confluence-content.permission
    - read:confluence-content.summary
    - read:confluence-groups
    - read:confluence-props
    - read:confluence-space.summary
    - read:confluence-user
    - read:me

### Logging and JSON dumps
```
 go run ./cmd/conf2md -p <pageid> --log-level debug > log.txt 2>&1
 go run ./cmd/conf2md -p <pageid> --log-level trace > log.txt 2>&1
 ```

`--log-level` accepts zerolog levels; it defaults to `info`. Trace level includes
HTTP request and response dumps. Use `--dump-json` independently to write raw
page JSON files under `<output-dir>/json`; it can also be set with
`CONF2MD_DUMP_JSON`.

### cloud id
https://<domain>.atlassian.net/_edge/tenant_info

### token

https://id.atlassian.com/manage-profile/security/api-tokens

## Backstage Techdocs

### Install

```
uv venv ./py-mkdocs
source ./py-mkdocs/bin/activate
uv pip install zensical mkdocs mkdocs-techdocs-core mkdocs-section-index mkdocs-git-revision-date-localized-plugin zensical
```

### View

### MkDocs
```
npx @techdocs/cli serve:mkdocs --no-docker --verbose
or
npx @techdocs/cli serve --no-docker --verbose
```

### Zensical
```
zensical serve
```

## References

https://github.com/Spenhouet/confluence-markdown-exporter

https://github.com/yousafgill/draw.io/

https://app.diagrams.net/js/gliffy/drawio-gliffy.min.js