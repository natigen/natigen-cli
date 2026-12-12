# natigen-cli

Cross-platform command-line tool, written in Go with cgo, that generates
bindings from C, C++ and other platform headers by delegating to a natigen
backend module loaded through FFI:

| Backend flag      | Module                                                          |
|-------------------|-----------------------------------------------------------------|
| `--backend kotlin` | [natigen/natigen-kotlin](https://github.com/natigen/natigen-kotlin) |
| `--backend dart`   | [natigen/natigen-dart](https://github.com/natigen/natigen-dart)     |

> Status: scaffold. The command structure and backend selection exist;
> FFI loading and generation are not implemented yet.

## Usage

```sh
natigen-cli backends
natigen-cli generate --backend kotlin --lang c -o out include/foo.h
natigen-cli generate --backend dart --lang c++ --target x86_64-linux-gnu -o out include/bar.hpp
```

## How it will work

1. The `--backend` flag selects the module.
2. The CLI loads the module's shared library (`.dylib` on macOS, `.so` on
   Linux, `.dll` on Windows) at runtime via cgo (`dlopen` / `LoadLibrary`).
3. Headers, include paths, defines, language mode and target platform are
   passed to the module's generation entry point, which writes the bindings
   to the output directory.

## Build

Requires Go 1.23+ and a C toolchain (cgo).

```sh
CGO_ENABLED=1 go build -o bin/natigen-cli ./cmd/natigen-cli
```

### Cross-compilation with `zig cc`

cgo needs a C compiler for every target. The suggested toolchain is
[Zig](https://ziglang.org/) used as a drop-in C compiler:

```sh
# Linux x86_64
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 CC="zig cc -target x86_64-linux-gnu" \
  go build -o bin/natigen-cli-linux-amd64 ./cmd/natigen-cli

# Linux arm64
CGO_ENABLED=1 GOOS=linux GOARCH=arm64 CC="zig cc -target aarch64-linux-gnu" \
  go build -o bin/natigen-cli-linux-arm64 ./cmd/natigen-cli

# Windows x86_64
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="zig cc -target x86_64-windows-gnu" \
  go build -o bin/natigen-cli-windows-amd64.exe ./cmd/natigen-cli
```

macOS binaries are best built natively on macOS (Apple SDK and code signing).

## License

Licensed under the [Apache License 2.0](LICENSE).
