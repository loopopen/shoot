package myclient

import (
	"context"

	"github.com/loopopen/shoot"
	"github.com/loopopen/shoot/rest"
)

//go:generate go tool shoot new -getset -json -file=$GOFILE
//go:generate go tool shoot rest -type=Client

// Item is returned by the example service. The extra fields echo values that
// the Resty client added before the request reached the server.
type Item struct {
	name     string
	auth     string
	hook     string
	app      string
	cookie   string
	attempts int
}

type Client interface {
	shoot.Rest[Client]

	//@Post("/items")
	CreateItem(ctx context.Context, item *Item) (*Item, *rest.Response, error)

	//@Get("/items/{name}")
	GetItem(ctx context.Context, name string) (*Item, *rest.Response, error)

	//@Get("/unstable")
	Unstable(ctx context.Context) (*Item, *rest.Response, error)

	//@Get("/download")
	Download(ctx context.Context) (*rest.StreamResponse, error)
}
