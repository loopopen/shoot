module examples/restreq3example

go 1.24.0

tool github.com/loopopen/shoot/cmd/shoot

require (
	github.com/imroc/req/v3 v3.58.0
	github.com/loopopen/shoot v1.2.0-beta.2
	github.com/loopopen/shoot/adapters/req3 v0.0.0
)

require (
	github.com/andybalholm/brotli v1.2.0 // indirect
	github.com/docker/go-units v0.5.0 // indirect
	github.com/google/go-querystring v1.1.0 // indirect
	github.com/icholy/digest v1.1.0 // indirect
	github.com/klauspost/compress v1.18.2 // indirect
	github.com/quic-go/qpack v0.6.0 // indirect
	github.com/quic-go/quic-go v0.59.0 // indirect
	github.com/refraction-networking/utls v1.8.2 // indirect
	golang.org/x/crypto v0.47.0 // indirect
	golang.org/x/mod v0.32.0 // indirect
	golang.org/x/net v0.49.0 // indirect
	golang.org/x/sync v0.19.0 // indirect
	golang.org/x/sys v0.40.0 // indirect
	golang.org/x/text v0.33.0 // indirect
	golang.org/x/tools v0.41.0 // indirect
)

replace github.com/loopopen/shoot => ../..

replace github.com/loopopen/shoot/adapters/req3 => ../../adapters/req3
