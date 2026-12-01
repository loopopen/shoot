package client1

import (
	"context"
	"examples/httpcexample/client1/dto"
	"fmt"
	"time"

	"github.com/loopopen/shoot"
	"github.com/loopopen/shoot/httpc"
)

//go:generate go tool shoot new -getset -json -file=$GOFILE
//go:generate go tool shoot enum -json -file=$GOFILE
//go:generate go tool shoot http -type=Client

type Gender int32

const (
	Unknown Gender = iota
	Male
	Femal
)

type User struct {
	id     string
	name   string
	age    int
	gender Gender
}

type QueryBooksReq struct {
	name      *string
	language  string `query:"alias=lang,omitempty"`
	PageSize  int    `query:"alias=page_size"`
	PageIndex *int
	Ignore    string    `query:"-"`
	PubDate   time.Time `query:"alias=pub_date,dateformat=2006-01-02"`
}

type Client interface {
	//@headers={Tenant-Id:123}
	shoot.HTTP[Client]

	//@Get("/users/{id}")
	//@alias={userID:id},{pageSize:size},{pageIdx:page_idx}
	GetUser(ctx context.Context, userID string, pageSize int, pageIdx *int) (*User, *httpc.Response, error)

	//@Post("/users")
	QueryUsers(ctx context.Context, req dto.QueryUsersReq) (*dto.QueryUsersResp, *httpc.Response, error)

	// //@Post("/users2")
	// //@headers={Content-Type:application/x-www-form-urlencoded}                           //todo: support this
	// QueryUsers2(ctx context.Context, req dto.QueryUsersReq) (*dto.QueryUsersResp, *httpc.Response, error)

	//@Get("/books")
	QueryBooks(ctx context.Context, req dto.QueryBooksReq) (*dto.QueryBooksResp, *httpc.Response, error)

	//@Get("/books")
	QueryBooks0(ctx context.Context, req QueryBooksReq) (*dto.QueryBooksResp, *httpc.Response, error)

	//@Get("/groups/{id}/books")
	//@alias={groupID:id}
	QueryBooks2(ctx context.Context, groupID int, params map[string]interface{}) (*dto.Book, *httpc.Response, error) //todo: return array?

	//@Put("/users/{id}")
	UpdateUser(ctx context.Context, id int, user User) (*httpc.Response, error)

	NoComment(ctx context.Context)
}

func (c *client) NoComment(ctx context.Context) {
	fmt.Println("NoComment called")
}
