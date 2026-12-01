package shoot

// HTTP marks an interface for HTTP client generation.
type HTTP[T any] interface {
	ShootHTTP()
}
