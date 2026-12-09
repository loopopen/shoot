package main

import (
	"bufio"
	"context"
	"examples/restresty3example/myclient"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/loopopen/shoot/adapters/resty3"
	"github.com/loopopen/shoot/rest"
	"resty.dev/v3"
)

func main() {
	startServer()

	var mu sync.Mutex
	var jsonHooks, streamHooks int
	runtime := resty.New().
		SetDebug(true).
		SetTimeout(10*time.Second).
		SetBasicAuth("demo", "secret").
		SetHeader("X-App", "resty3-example").
		SetRetryCount(2).
		SetRetryWaitTime(10 * time.Millisecond).
		SetRetryMaxWaitTime(50 * time.Millisecond).
		AddRetryConditions(func(resp *resty.Response, _ error) bool {
			return resp != nil && resp.StatusCode() == http.StatusServiceUnavailable
		}).
		AddRequestMiddleware(func(_ *resty.Client, req *resty.Request) error {
			req.SetHeader("X-Resty-Hook", "before")
			if len(req.Cookies) == 0 {
				req.SetCookie(&http.Cookie{Name: "session", Value: "resty-session"})
			}
			return nil
		}).
		AddResponseMiddleware(func(_ *resty.Client, resp *resty.Response) error {
			mu.Lock()
			defer mu.Unlock()
			if resp.Request.RawRequest != nil && resp.Request.RawRequest.URL.Path == "/download" {
				streamHooks++
			} else {
				jsonHooks++
			}
			fmt.Printf("resty response middleware %s %d\n", resp.Request.URL, resp.StatusCode())
			return nil
		})
	defer runtime.Close()

	client := rest.New[myclient.Client](
		rest.Adapter(resty3.New(runtime)),
		rest.BaseURL("http://localhost:8080"),
		rest.Timeout("15s"),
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
	body, err := readSlowDownload(stream)
	stream.Close()
	if err != nil {
		panic(err)
	}
	const want = "chunk 1\nchunk 2\nchunk 3\n"
	if body != want {
		panic(fmt.Sprintf("download = %q", body))
	}
	fmt.Printf("download complete: %q\n", body)

	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("resty response hooks: json=%d stream=%d\n", jsonHooks, streamHooks)
	if jsonHooks == 0 || streamHooks == 0 {
		panic("resty response middleware should run for buffered calls and streaming calls")
	}
}

func readSlowDownload(stream *rest.StreamResponse) (string, error) {
	reader := bufio.NewReader(stream.Body())
	var received strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			received.WriteString(line)
			fmt.Printf("download received %s: %s", time.Now().Format("15:04:05"), line)
		}
		if err == io.EOF {
			return received.String(), nil
		}
		if err != nil {
			return received.String(), err
		}
	}
}

func mustOK(item *myclient.Item, resp *rest.Response, err error) {
	if err != nil {
		panic(err)
	}
	if resp.IsFailure() {
		panic(resp.String())
	}
	if item.Auth() != "demo" || item.Hook() != "before" || item.App() != "resty3-example" || item.Cookie() != "resty-session" {
		panic(fmt.Sprintf("resty client settings were not applied: %+v", item))
	}
}
