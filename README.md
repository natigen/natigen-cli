# natigen-cli

The natigen command line. It reads one configuration file, starts the selected
backend as a worker process, sends it one JSON request and writes the files the
backend returns:

| `--backend` | Worker binary | Module |
| --- | --- | --- |
| `kotlin` | `natigen-kotlin` | [natigen/natigen-kotlin](https://github.com/natigen/natigen-kotlin): Kotlin/Native cinterop `.def` files and Java FFM bindings, via libclang |
| `dart` | `natigen-dart` | [natigen/natigen-dart](https://github.com/natigen/natigen-dart): Dart bindings for six Flutter platforms |

The backends have no command line of their own. Both are started the same way on
macOS, Linux and Windows: `<binary> --worker`, request on stdin, response on stdout,
one shared exit-code table. The contract is [docs/contract.md](docs/contract.md),
with the schemas in [schema/](schema/).

natigen-cli is pure Go (`CGO_ENABLED=0`) and has no dependencies outside the standard library.

## Usage

```sh
natigen-cli generate --backend kotlin --config natigen.json
natigen-cli generate --backend dart --config natigen.json --platform linux --platform macos
natigen-cli generate --backend dart --check      # CI: exit 1 if committed output is stale
natigen-cli backends                             # where each worker binary was found
natigen-cli version
```

`natigen.json` is the request without `contract_version` and `base_dir`:

```json
{
  "name": "zlib",
  "output": "generated",
  "platforms": {
    "linux": { "driver": "c", "headers": ["include/zlib.h"], "compiler_options": ["-DZLIB_CONST"] },
    "macos": { "driver": "c", "headers": ["include/zlib.h"] }
  }
}
```

Paths are relative to the configuration file's directory. Generated files are
written under it, with the host's path separators.

### Finding the worker

1. `--backend-path FILE`
2. `NATIGEN_KOTLIN_BIN` / `NATIGEN_DART_BIN`
3. Next to the `natigen-cli` binary
4. `PATH`

On Windows a missing `.exe` suffix is added. A `--backend-path` or environment
variable that does not name a file is an error; there is no fallback.

### Exit codes

0 ok, 1 `--check` found stale files, 2 bad request or usage, 3 unsupported,
4 parse error, 5 libclang missing, 6 I/O, 7 environment, 8 backend not found or
not startable, 9 backend broke the contract, 70 backend bug. See
[docs/contract.md](docs/contract.md#exit-codes).

## Build

Requires Go (pinned in `mise.toml`).

```sh
mise install
CGO_ENABLED=0 go build -o bin/natigen-cli ./cmd/natigen-cli
```

Cross-compilation needs no C toolchain:

```sh
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -o bin/natigen-cli-darwin-arm64      ./cmd/natigen-cli
CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -o bin/natigen-cli-darwin-amd64      ./cmd/natigen-cli
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -o bin/natigen-cli-linux-amd64       ./cmd/natigen-cli
CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -o bin/natigen-cli-linux-arm64       ./cmd/natigen-cli
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o bin/natigen-cli-windows-amd64.exe ./cmd/natigen-cli
```

## Test

```sh
CGO_ENABLED=0 go test ./...
for os in darwin linux windows; do CGO_ENABLED=0 GOOS=$os go vet ./...; done
```

The contract tests build a reference worker from
`cmd/natigen-cli/testdata/fakeworker` under both backend names and check: the
request both backends receive is byte-identical, request and response schema
validation, flag names, the exit-code mapping, every path rule (forward slashes,
relative paths, no escape from `base_dir`, `.exe` resolution) and `--check`.
CI runs them on macOS, Linux and Windows; the workflows are generated from
`ci/workflows.cue` by `ci/generate.sh`.

## License

TBD.
