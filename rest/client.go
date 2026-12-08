package rest

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/loopopen/shoot"
)

//go:generate go run github.com/loopopen/shoot/cmd/shoot new -getset -opt -short -type=Conf -ver=v0.0.0

// Conf holds configuration parameters for initializing a generated REST client.
// @getter
type Conf struct {
	baseURL string
	//@def="0"
	timeout string
	//@def="10m"
	maxResponseSize string
	defaultHeaders  map[string]string
	retry           RetryPolicy
	//@def=NewStdClient(nil)
	adapter Executor
}

var (
	ctorMu       sync.RWMutex
	ctorRegistry = map[reflect.Type]any{}
)

// Client marks an interface for REST client generation.
type Client interface {
	ShootRest()
}

// Register associates a constructor function with a generated REST client.
// The constructor must accept a Conf and return a concrete type that satisfies Client.
func Register[T Client](ctor func(Conf) T) {
	typ := reflect.TypeOf((*T)(nil))
	ctorMu.Lock()
	defer ctorMu.Unlock()
	if _, ok := ctorRegistry[typ]; ok {
		panic(fmt.Errorf("ctor of interface %s should not be registered multiple times", typ.Elem()))
	}
	ctorRegistry[typ] = ctor
}

// New creates a new instance of type T that implements Client.
func New[T Client](opts ...shoot.Option[Conf, *Conf]) T {
	typ := reflect.TypeOf((*T)(nil))
	conf := shoot.NewWith(opts...)
	ctorMu.RLock()
	ctor, ok := ctorRegistry[typ]
	ctorMu.RUnlock()
	if !ok {
		panic(fmt.Errorf("ctor of interface %s is not regstered", typ.Elem()))
	}
	typedCtor, ok := ctor.(func(Conf) T)
	if !ok {
		panic(fmt.Errorf("registered ctor of interface %s has invalid type %T", typ.Elem(), ctor))
	}
	return typedCtor(*conf)
}

// Executor is the runtime boundary used by generated REST clients.
// Implementations translate a semantic Request into the native request model
// of an HTTP library.
type Executor interface {
	Do(*Request) (*Response, error)
}
