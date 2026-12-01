package client2

import (
	"context"
	"examples/httpcexample/client2/dto"

	"github.com/loopopen/shoot"
	"github.com/loopopen/shoot/httpc"
)

//go:generate go tool shoot http -type=Client

type Client interface {
	shoot.HTTP[Client]

	//@Put("/users/{id}")
	UpdateUser1(ctx context.Context, id int, user User) (*httpc.Response, error)

	//@Put("/users/{id}")
	UpdateUser2(ctx context.Context, id int, user dto.User) (*httpc.Response, error)

	//@Post("/ping")
	PostNoBody() (*httpc.Response, error)

	//@Post("/enabled")
	SetEnabled(ctx context.Context, enabled bool) (*httpc.Response, error)

	//@Patch("/users/{id}/labels")
	ReplaceLabels(ctx context.Context, id int, labels map[string]string) (*httpc.Response, error)
}
