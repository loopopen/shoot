package dto

import "time"

//go:generate go tool shoot new -getset -json -file=$GOFILE

type User struct {
	id   string
	name string
	age  string
}

type QueryUsersReq struct {
	name string
}

type QueryUsersResp struct {
	data []User
}

type Book struct {
	sn    string
	name  string
	price int
}

type QueryBooksReq struct {
	name      string
	language  string `query:"alias=lang,omitempty"`
	PageSize  int    `query:"alias=page_size"`
	PageIndex int
	Ignore    string    `query:"-"`
	PubDate   time.Time `query:"dateformat=2006-01-02"`
}

type QueryBooksResp struct {
	data []Book
}
