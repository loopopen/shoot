package myclient

import (
	"context"

	"github.com/loopopen/shoot"
	"github.com/loopopen/shoot/rest"
)

//go:generate go tool shoot new -getset -json -file=$GOFILE
//go:generate go tool shoot rest -type=Client

type KV struct {
	key   string
	value string
}

type User struct {
	name string
}

type Resp[T any] struct {
	data T
	code int
	msg  string
}

type Client interface {
	shoot.Rest[Client]

	//@Get("/get")
	Get(ctx context.Context, key string, opts ...rest.RequestOption) (*KV, *rest.Response, error)

	//@Post("/set")
	Set(ctx context.Context, kv *KV, opts ...rest.RequestOption) (*rest.Response, error)

	//@Get("/users/{id}")
	GetUser(ctx context.Context, id uint, opts ...rest.RequestOption) (*Resp[User], *rest.Response, error)

	//@Get("/download")
	//@headers={Content-Type:application/zip}
	Download(ctx context.Context) (*rest.StreamResponse, error)
}
