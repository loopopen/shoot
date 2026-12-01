module github.com/loopopen/shoot/adapters/req3

go 1.24.0

require (
	github.com/imroc/req/v3 v3.58.0
	github.com/loopopen/shoot v1.1.1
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
	golang.org/x/crypto v0.46.0 // indirect
	golang.org/x/net v0.48.0 // indirect
	golang.org/x/sys v0.39.0 // indirect
	golang.org/x/text v0.32.0 // indirect
)

// Keep local development and CI on the checkout's core SPI. Before publishing
// this module, its shoot requirement must be updated to the matching root tag.
replace github.com/loopopen/shoot => ../..
