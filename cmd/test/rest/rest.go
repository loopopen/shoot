package restclient

import (
	"context"

	"github.com/loopopen/shoot"
	"github.com/loopopen/shoot/cmd/test/rest/alias"
	"github.com/loopopen/shoot/cmd/test/rest/dto"
	"github.com/loopopen/shoot/rest"
)

type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type APIError struct {
	Message string `json:"message"`
}

type QueryUsersReq struct {
	Name     string `query:"alias=name"`
	PageSize int    `query:"alias=size"`
	PageIdx  int    `query:"alias=page_idx"`
	Ignore   string `query:"-"`
}

type QueryUsersResp struct{}

type Resp[T any] struct {
	Data T      `json:"data"`
	Code string `json:"code"`
}

type Client interface {
	shoot.Rest[Client]

	//@Get("/users/{id}")
	//@alias={userID:id}
	GetUser(ctx context.Context, userID string, opts ...rest.RequestOption) (*User, *rest.Response, error)

	//@Get("/users/{id}/status")
	//@alias={userID:id}
	GetUserStatus(ctx context.Context, userID string) (*User, *APIError, *rest.Response, error)

	//@Get("/users")
	//@alias={pageSize:size},{pageIdx:page_idx}
	QueryUsers(ctx context.Context, key string, pageSize, pageIdx int) (*QueryUsersResp, *rest.Response, error)

	//@Get("/users")
	QueryUsers2(ctx context.Context, params map[string]string) (*QueryUsersResp, *rest.Response, error)

	//@Get("/users")
	QueryUsers3(ctx context.Context, params *map[string]string) (*QueryUsersResp, *rest.Response, error)

	//@Get("/users")
	QueryUsers4(ctx context.Context, req QueryUsersReq) (*QueryUsersResp, *rest.Response, error)

	//@Get("/users")
	QueryUsers5(ctx context.Context, req *QueryUsersReq) (*QueryUsersResp, *rest.Response, error)

	//@Get("/users")
	QueryUsers6(ctx context.Context, req *QueryUsersReq) ([]User, *rest.Response, error)

	//@Get("/users")
	QueryUsers7(ctx context.Context, req *dto.QueryUsersReq) ([]dto.User, *rest.Response, error)

	//@Get("/users")
	QueryUsers8(ctx context.Context, req *alias.QueryUsersReq) ([]alias.User, *rest.Response, error)

	//@Get("/users")
	QueryUsers9(ctx context.Context, req *QueryUsersReq) (*Resp[[]User], *rest.Response, error)

	//@Put("/users/{id}")
	UpdateUser(ctx context.Context, id int, user User, opts ...rest.RequestOption) (*rest.Response, error)

	//@Post("/ping")
	PostNoBody() (*rest.Response, error)

	//@Post("/enabled")
	SetEnabled(ctx context.Context, enabled bool) (*rest.Response, error)

	//@Patch("/users/{id}/labels")
	ReplaceLabels(ctx context.Context, id int, labels map[string]string) (*rest.Response, error)

	//@Get("/download")
	Download(ctx context.Context) (*rest.StreamResponse, error)
}
