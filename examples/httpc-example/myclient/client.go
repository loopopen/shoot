package myclient

import (
	"context"

	"github.com/loopopen/shoot"
	"github.com/loopopen/shoot/httpc"
)

//go:generate go tool shoot new -getset -json -file=$GOFILE
//go:generate go tool shoot http -type=Client

type KV struct {
	key   string
	value string
}

type Client interface {
	//@headers={Authorization:Basic dXNlcm5hbWU6cGFzc3dvcmQ=}
	shoot.HTTP[Client]

	//@Get("/get")
	Get(ctx context.Context, key string, opts ...httpc.RequestOption) (*KV, *httpc.Response, error)

	//@Post("/set")
	Set(ctx context.Context, kv *KV, opts ...httpc.RequestOption) (*httpc.Response, error)

	//@Get("/download")
	//@headers={Content-Type:application/zip}
	Download(ctx context.Context) (*httpc.StreamResponse, error)
}
