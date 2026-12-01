package main

import (
	"context"
	"examples/httpcreq3example/myclient"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/imroc/req/v3"
	"github.com/loopopen/shoot/clients/req3"
	"github.com/loopopen/shoot/httpc"
)

func main() {
	startServer()

	var mu sync.Mutex
	var jsonHooks, streamHooks int
	runtime := req.C().
		EnableDebugLog().
		SetTimeout(3*time.Second).
		SetCommonBearerAuthToken("req-token").
		SetCommonHeader("X-App", "req3-example").
		SetCommonRetryCount(2).
		SetCommonRetryFixedInterval(10 * time.Millisecond).
		SetCommonRetryCondition(func(resp *req.Response, _ error) bool {
			return resp != nil && resp.GetStatusCode() == http.StatusServiceUnavailable
		}).
		AddCommonRetryHook(func(resp *req.Response, _ error) {
			fmt.Printf("req retry after %s\n", resp.Request.RawURL)
		}).
		OnBeforeRequest(func(_ *req.Client, request *req.Request) error {
			request.SetHeader("X-Req-Hook", "before")
			request.SetCookies(&http.Cookie{Name: "session", Value: "req-session"})
			return nil
		}).
		OnAfterResponse(func(_ *req.Client, resp *req.Response) error {
			mu.Lock()
			defer mu.Unlock()
			if resp.Request != nil && resp.Request.RawURL != "" && resp.Request.URL != nil && resp.Request.URL.Path == "/download" {
				streamHooks++
			} else {
				jsonHooks++
			}
			fmt.Printf("req OnAfterResponse %s %d\n", resp.Request.RawURL, resp.GetStatusCode())
			return nil
		})

	client := httpc.New[myclient.Client](
		httpc.Client(req3.New(runtime)),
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
	fmt.Printf("req response hooks: json=%d stream=%d\n", jsonHooks, streamHooks)
	if jsonHooks == 0 || streamHooks == 0 {
		panic("req response middleware should run for buffered calls and streaming calls")
	}
}

func mustOK(item *myclient.Item, resp *httpc.Response, err error) {
	if err != nil {
		panic(err)
	}
	if resp.IsFailure() {
		panic(resp.String())
	}
	if item.Auth() != "req-token" || item.Hook() != "before" || item.App() != "req3-example" || item.Cookie() != "req-session" {
		panic(fmt.Sprintf("req client settings were not applied: %+v", item))
	}
}
