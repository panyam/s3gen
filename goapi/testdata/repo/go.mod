module example.com/repo

go 1.26

toolchain go1.27.5

require (
	github.com/acme/transport v0.4.0
	github.com/acme/widget v1.2.3
)

replace (
	github.com/acme/transport => ../transport
	github.com/acme/widget => ../widget
)
