module rotationtutor

go 1.27.0

toolchain go1.27.5

require (
	github.com/wowsims/forever v0.0.0
	go.uber.org/fx v1.24.0
	google.golang.org/protobuf v1.36.12
)

require (
	go.uber.org/dig v1.19.0 // indirect
	go.uber.org/multierr v1.10.0 // indirect
	go.uber.org/zap v1.26.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace github.com/wowsims/forever => ./.deps/forever
