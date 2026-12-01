package client2

import (
	"context"
	"examples/restexample/client2/dto"

	"github.com/loopopen/shoot"
	"github.com/loopopen/shoot/rest"
)

//go:generate go tool shoot rest -type=Client

type Client interface {
	shoot.Rest[Client]

	//@Put("/users/{id}")
	UpdateUser1(ctx context.Context, id int, user User) (*rest.Response, error)

	//@Put("/users/{id}")
	UpdateUser2(ctx context.Context, id int, user dto.User) (*rest.Response, error)

	//@Post("/ping")
	PostNoBody() (*rest.Response, error)

	//@Post("/enabled")
	SetEnabled(ctx context.Context, enabled bool) (*rest.Response, error)

	//@Patch("/users/{id}/labels")
	ReplaceLabels(ctx context.Context, id int, labels map[string]string) (*rest.Response, error)
}
