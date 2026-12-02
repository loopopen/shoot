module examples/restresty2example

go 1.24.0

tool github.com/loopopen/shoot/cmd/shoot

require (
	github.com/go-resty/resty/v2 v2.17.2
	github.com/loopopen/shoot v1.2.0-beta.4
	github.com/loopopen/shoot/adapters/resty2 v0.0.0
)

require (
	github.com/docker/go-units v0.5.0 // indirect
	golang.org/x/mod v0.32.0 // indirect
	golang.org/x/net v0.49.0 // indirect
	golang.org/x/sync v0.19.0 // indirect
	golang.org/x/tools v0.41.0 // indirect
)

replace github.com/loopopen/shoot => ../..

replace github.com/loopopen/shoot/adapters/resty2 => ../../adapters/resty2
