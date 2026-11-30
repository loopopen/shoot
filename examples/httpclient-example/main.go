package main

import (
	"context"
	"examples/httpclientexample/myclient"
	"fmt"
	"net/http"
	"time"

	shoothttp "github.com/loopopen/shoot/clients/http"
	"github.com/loopopen/shoot/httpc"
	"github.com/loopopen/shoot/middleware"
)

func WaitMiddeleware(next http.RoundTripper) http.RoundTripper {
	return middleware.RoundTripper(func(req *http.Request) (*http.Response, error) {
		time.Sleep(time.Second)
		return next.RoundTrip(req)
	})
}

func main() {
	startServer()

	myC := httpc.NewClient[myclient.Client](
		httpc.WithClient(
			shoothttp.New(
				&http.Client{},
				shoothttp.WithLogging(),
				shoothttp.WithMiddleware(WaitMiddeleware),
			)),
		httpc.BaseURL("http://localhost:8080"),
		httpc.Timeout("0ms"),
		httpc.WithRetry(httpc.RetryConfig{
			Count: 3,
		}),
	)

	ctx := context.Background()
	_, err := myC.Set(ctx, myclient.NewKV("foo", "bar"))
	if err != nil {
		panic(err)
	}

	kv, resp, err := myC.Get(
		ctx,
		"foo",
		httpc.WithHeader("X-Request-ID", fmt.Sprintf("request-%d", time.Now().UnixNano())),
		// httpc.WithTimeout(2*time.Second),
	)
	if err != nil {
		panic(string(resp.Body))
	}
	fmt.Printf("%+v\n", *kv)
}
