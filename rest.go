package shoot

// Rest marks an interface for REST client generation.
type Rest[T any] interface {
	ShootRest()
}
