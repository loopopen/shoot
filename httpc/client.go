package httpc

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/loopopen/shoot"
)

//go:generate go run github.com/loopopen/shoot/cmd/shoot new -getset -opt -short -type=ClientConf -ver=v0.0.0

// ClientIface is the runtime boundary used by generated HTTP clients.
// Implementations translate a semantic Request into the native request model
// of an HTTP library.
type ClientIface interface {
	Do(*Request) (*Response, error)
}

// ClientFunc adapts a function to ClientIface.
type ClientFunc func(*Request) (*Response, error)

// Do implements ClientIface.
func (f ClientFunc) Do(req *Request) (*Response, error) {
	return f(req)
}

// ClientConf holds configuration parameters for initializing a generated HTTP client.
type ClientConf struct {
	baseURL string
	//@def="0"
	timeout string
	//@def="10m"
	maxResponseSize string
	defaultHeaders  map[string]string
	retry           RetryConfig
	_client         ClientIface
}

// Client marks an interface for HTTP client generation.
type Client[T any] interface {
	ShootHTTP()
}

var (
	ctorMu       sync.RWMutex
	ctorRegistry = map[reflect.Type]any{}
)

// WithRetry sets the client-level retry policy. Request options can override
// the count, wait, strategy, idempotency, and conditions for one call.
func WithRetry(cfg RetryConfig) shoot.Option[ClientConf, *ClientConf] {
	return func(r *ClientConf) {
		r.retry = cfg
	}
}

// WithClient selects the runtime HTTP client implementation used by generated
// HTTP clients. Implementations are provided by clients/http, clients/resty,
// and other adapter packages.
func WithClient(client ClientIface) shoot.Option[ClientConf, *ClientConf] {
	return func(r *ClientConf) {
		if client == nil {
			panic("httpc: client must not be nil")
		}
		r._client = client
	}
}

// Client returns the client selected by WithClient. It is used by code
// generated into consumer packages.
func (r *ClientConf) Client() ClientIface {
	if r == nil {
		return nil
	}
	return r._client
}

// Register associates a constructor function with a generated Client implementation.
// The constructor must accept a ClientConf and return a concrete type that satisfies Client.
func Register[T Client[T]](ctor func(ClientConf) T) {
	typ := reflect.TypeOf((*T)(nil))
	ctorMu.Lock()
	defer ctorMu.Unlock()
	if _, ok := ctorRegistry[typ]; ok {
		panic(fmt.Errorf("ctor of interface %s should not be registered multiple times", typ.Elem()))
	}
	ctorRegistry[typ] = ctor
}

// NewClient creates a new instance of type T that implements the Client interface.
func NewClient[T Client[T]](opts ...shoot.Option[ClientConf, *ClientConf]) T {
	typ := reflect.TypeOf((*T)(nil))
	conf := shoot.NewWith(opts...)
	if conf.Client() == nil {
		panic("httpc: client is required; use httpc.WithClient")
	}
	ctorMu.RLock()
	ctor, ok := ctorRegistry[typ]
	ctorMu.RUnlock()
	if !ok {
		panic(fmt.Errorf("ctor of interface %s is not regstered", typ.Elem()))
	}
	typedCtor, ok := ctor.(func(ClientConf) T)
	if !ok {
		panic(fmt.Errorf("registered ctor of interface %s has invalid type %T", typ.Elem(), ctor))
	}
	return typedCtor(*conf)
}
