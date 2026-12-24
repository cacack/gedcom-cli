module github.com/cacack/gedcom-cli

go 1.25.0

// The toolchain CI and releases build with (setup-go reads it).
toolchain go1.27.5

require (
	github.com/cacack/gedcom-go/v3 v3.29.0
	github.com/spf13/cobra v1.10.2
	github.com/spf13/pflag v1.1.0
)

require (
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	golang.org/x/text v0.41.0 // indirect
)
