package main

import (
	"context"
	"examples/httpcresty2example/myclient"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/loopopen/shoot/clients/resty2"
	"github.com/loopopen/shoot/httpc"
)

func main() {
	startServer()

	var mu sync.Mutex
	var jsonHooks, streamHooks int
	runtime := resty.New().
		SetDebug(true).
		SetTimeout(3*time.Second).
		SetBasicAuth("demo", "secret").
		SetHeader("X-App", "resty2-example").
		SetRetryCount(2).
		SetRetryWaitTime(10 * time.Millisecond).
		SetRetryMaxWaitTime(50 * time.Millisecond).
		AddRetryCondition(func(resp *resty.Response, _ error) bool {
			return resp != nil && resp.StatusCode() == http.StatusServiceUnavailable
		}).
		OnBeforeRequest(func(_ *resty.Client, req *resty.Request) error {
			req.SetHeader("X-Resty-Hook", "before")
			if len(req.Cookies) == 0 {
				req.SetCookie(&http.Cookie{Name: "session", Value: "resty-session"})
			}
			return nil
		}).
		OnAfterResponse(func(_ *resty.Client, resp *resty.Response) error {
			mu.Lock()
			defer mu.Unlock()
			if resp.Request.RawRequest != nil && resp.Request.RawRequest.URL.Path == "/download" {
				streamHooks++
			} else {
				jsonHooks++
			}
			fmt.Printf("resty OnAfterResponse %s %d\n", resp.Request.URL, resp.StatusCode())
			return nil
		})

	client := httpc.New[myclient.Client](
		httpc.Client(resty2.New(runtime)),
		httpc.BaseURL("http://localhost:8080"),
		httpc.Timeout("5s"),
	)

	ctx := context.Background()
	created, resp, err := client.CreateItem(ctx, myclient.NewItem("widget", "", "", "", "", 0))
	mustOK(created, resp, err)
	fmt.Printf("created: name=%s auth=%s hook=%s app=%s cookie=%s\n",
		created.Name(), created.Auth(), created.Hook(), created.App(), created.Cookie())

	got, resp, err := client.GetItem(ctx, "widget")
	mustOK(got, resp, err)
	fmt.Printf("fetched: name=%s\n", got.Name())

	recovered, resp, err := client.Unstable(ctx)
	mustOK(recovered, resp, err)
	fmt.Printf("unstable recovered after %d attempts\n", recovered.Attempts())

	stream, err := client.Download(ctx)
	if err != nil {
		panic(err)
	}
	body, err := io.ReadAll(stream.Body())
	stream.Close()
	if err != nil {
		panic(err)
	}
	fmt.Printf("download: %s\n", body)

	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("resty response hooks: json=%d stream=%d\n", jsonHooks, streamHooks)
	if jsonHooks == 0 || streamHooks != 0 {
		panic("resty response middleware should run for buffered calls and skip streaming calls")
	}
}

func mustOK(item *myclient.Item, resp *httpc.Response, err error) {
	if err != nil {
		panic(err)
	}
	if resp.IsFailure() {
		panic(resp.String())
	}
	if item.Auth() != "demo" || item.Hook() != "before" || item.App() != "resty2-example" || item.Cookie() != "resty-session" {
		panic(fmt.Sprintf("resty client settings were not applied: %+v", item))
	}
}
