module github.com/siyul-park/minivm

go 1.27.5

require (
	github.com/dave/jennifer v1.7.1
	github.com/spf13/cobra v1.10.2
	github.com/stretchr/testify v1.12.1
	golang.org/x/arch v0.34.0
	golang.org/x/tools v0.54.0
)

require (
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/jordanlewis/gcassert v0.0.0-20260313214104-ad3fae17affe // indirect
	github.com/spf13/pflag v1.0.9 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/telemetry v0.0.0-20261209163622-71384a4e5764 // indirect
)

tool (
	github.com/jordanlewis/gcassert/cmd/gcassert
	golang.org/x/tools/cmd/goimports
)
