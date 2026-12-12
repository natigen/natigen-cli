# natigen worker contract, version 1

natigen-cli is the only natigen command line. natigen-kotlin and natigen-dart
are backends: each ships one binary that only runs as a worker. The CLI starts
either backend in exactly the same way, on every OS. This document is the
canonical specification; `schema/request.schema.json` and
`schema/response.schema.json` are its machine-readable parts. Both backends
vendor those two files byte for byte and test that their copies match.

## Invocation

| Item | Rule |
| --- | --- |
| Binary | `natigen-kotlin` or `natigen-dart` (`.exe` suffix on Windows; added by the CLI, never by the request) |
| Arguments | Exactly one: `--worker`. Any other argument list is a bad request (exit 2). |
| stdin | Exactly one request document, then end of file. |
| stdout | Exactly one response document, for every exit code in the table below. Nothing else. |
| stderr | Free-form, human-readable logs. Never parsed. Never contains the request or file contents. |
| Requests per process | One. The worker exits after writing the response. |
| Working directory, environment | Must not change the result. Paths come from the request; the worker may read toolchain variables (for example `LIBCLANG_PATH`) only to locate tools. |
| Files | The worker writes no files. Generated files are returned in the response and written by the CLI. |

## Encoding

- UTF-8 JSON, no byte order mark, LF line endings only. The CLI sends the
  request as one line followed by one LF.
- Every path in the request and the response uses forward slashes, on every OS.
  The CLI converts with `filepath.ToSlash` and `filepath.FromSlash`.
- `base_dir` is absolute: `/home/me/sdk` or `C:/Users/me/sdk`.
- Every other request path is relative to `base_dir` (or absolute, for paths such
  as a `sysroot`).
- Every response file path is relative to `base_dir` and has no empty, `.` or
  `..` segments, no leading `/` and no drive letter. The CLI rejects anything else
  and never writes outside `base_dir`.
- File contents are UTF-8 text with LF line endings and are written byte for byte.
  A CRLF in a returned file is a contract violation.

## Request

One shared schema for both backends, modelled on the natigen-dart (bindsmith)
configuration: `schema/request.schema.json`.

| Field | Required | Meaning |
| --- | --- | --- |
| `contract_version` | yes | `1`. A worker that does not speak it exits 2. Set by the CLI. |
| `base_dir` | yes | Absolute directory of the configuration file. Set by the CLI. |
| `name` | yes | Base name of the generated library. |
| `output` | yes | Directory for the generated bindings, relative to `base_dir`. |
| `platforms` | yes | One entry per platform (`android`, `ios`, `macos`, `windows`, `linux`, `web`). |
| `platforms.*.driver` | | `c`, `objc`, `swift`, `jvm`, `winmd`, `dts`, `dbus` |
| `platforms.*.headers`, `include`, `sysroot`, `compiler_options`, `framework_paths`, `deps`, ... | | As in the natigen-dart configuration reference. |
| `facade`, `fixups`, `verify` | | Optional, as in the natigen-dart configuration reference. |

A backend that cannot honour a driver, a field or a value present in the request
exits 3 with an error diagnostic naming it. It never ignores a field silently.

The configuration file the user writes for natigen-cli is the same document
without `contract_version` and `base_dir`; the CLI adds both.

## Response

| Field | Meaning |
| --- | --- |
| `contract_version` | `1` |
| `files` | `[{"path", "content"}]`. Empty unless the exit code is 0. |
| `diagnostics` | `[{"severity": "error"\|"warning"\|"note", "message", "file"?, "line"?, "column"?}]`. `line` and `column` start at 1. |

Exit code 0 means no error diagnostics. Any other worker exit code means no files
and at least one error diagnostic.

## Exit codes

All codes are in 0..125, so no OS or shell reserves them.

| Code | Worker | CLI | Meaning |
| --- | --- | --- | --- |
| 0 | yes | yes | Success |
| 1 | | yes | `--check` found missing or out-of-date files |
| 2 | yes | yes | Bad request: invalid JSON, schema violation, wrong `contract_version`, wrong arguments; for the CLI also bad usage |
| 3 | yes | yes | Unsupported driver, field, value or header construct |
| 4 | yes | yes | The headers could not be parsed |
| 5 | yes | yes | libclang could not be found or loaded |
| 6 | yes | yes | An input could not be read; for the CLI also an output could not be written |
| 7 | yes | yes | Environment: a sysroot, SDK or other toolchain piece is missing |
| 8 | | yes | The worker binary was not found or could not be started |
| 9 | | yes | The worker broke this contract (bad JSON, bad path, CRLF, unknown exit code, ...) |
| 70 | yes | yes | Internal error in the worker |

A worker exit code outside the worker column is a contract violation (CLI exit 9).

## Versioning

`contract_version` changes when a change is not backwards compatible for either
side. The CLI and both backends test against the same vendored schema files, so a
schema change lands in natigen-cli first and is then copied into both backends.
