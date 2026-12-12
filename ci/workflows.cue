// CI workflows for natigen-cli. Edit this file, then run ci/generate.sh; the YAML is generated.
package ci

import "strings"

_checkout: {uses: "actions/checkout@v7"}
_mise:     {uses: "jdx/mise-action@v5"}

names: strings.Join([for name, _ in workflows {name}], "\n")

workflows: ci: {
	name: "CI"
	on: {
		push: branches: ["main"]
		pull_request: {}
	}
	permissions: contents: "read"
	concurrency: {
		group:                "ci-${{ github.ref }}"
		"cancel-in-progress": true
	}
	env: CGO_ENABLED: "0"
	jobs: {
		workflows: {
			name:      "Generated workflows are up to date"
			"runs-on": "ubuntu-24.04"
			steps: [
				_checkout,
				_mise,
				{name: "Regenerate", run: "ci/generate.sh"},
				{name: "Check for drift", run: "git diff --exit-code .github/workflows"},
			]
		}
		test: {
			name: "Test (${{ matrix.os }})"
			strategy: {
				"fail-fast": false
				matrix: os: ["ubuntu-24.04", "macos-15", "windows-2025"]
			}
			"runs-on": "${{ matrix.os }}"
			defaults: run: shell: "bash"
			steps: [
				_checkout,
				_mise,
				{name: "Format", run: "test -z \"$(gofmt -l .)\""},
				{name: "Test", run: "go test ./..."},
				{name: "Vet for every OS", run: "for os in darwin linux windows; do GOOS=$os go vet ./...; done"},
				{name: "Cross-build", run: "for t in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do GOOS=${t%/*} GOARCH=${t#*/} go build -o /dev/null ./cmd/natigen-cli; done"},
			]
		}
	}
}
