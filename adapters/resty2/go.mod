module github.com/loopopen/shoot/adapters/resty2

go 1.24.0

require (
	github.com/go-resty/resty/v2 v2.17.2
	github.com/loopopen/shoot v1.1.1
)

require (
	github.com/docker/go-units v0.5.0 // indirect
	golang.org/x/net v0.43.0 // indirect
)

// Keep local development and CI on the checkout's core SPI. Before publishing
// this module, its shoot requirement must be updated to the matching root tag.
replace github.com/loopopen/shoot => ../..
