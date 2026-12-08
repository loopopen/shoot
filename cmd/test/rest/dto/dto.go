package dto

type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type QueryUsersReq struct {
	Name     string `query:"alias=name"`
	PageSize int    `query:"alias=size"`
	PageIdx  int    `query:"alias=page_idx"`
	Ignore   string `query:"-"`
}

type QueryUsersResp struct{}
