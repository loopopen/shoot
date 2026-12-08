package main

// Generate string JSON support for TaskStatus, build Swagger 2.0 documents with
// swag v2, then replace swag's integer enum schema with the public string values.
//
//go:generate go tool shoot enum -json -case=snake -type=TaskStatus ./model
//go:generate go tool swag init -g main.go -o docs
//go:generate go tool shoot xswag
