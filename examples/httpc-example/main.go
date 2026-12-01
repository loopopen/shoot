package main

import (
	"context"
	"examples/httpcexample/myclient"
	"fmt"
	"net/http"
	"time"

	"github.com/loopopen/shoot/clients/nethttp"
	"github.com/loopopen/shoot/httpc"
)

func wait(next http.RoundTripper) http.RoundTripper {
	return nethttp.RoundTripper(func(req *http.Request) (*http.Response, error) {
		time.Sleep(time.Second)
		return next.RoundTrip(req)
	})
}

func main() {
	startServer()

	// c := nethttp.New(
	// 	&http.Client{},
	// 	nethttp.WithLogging(),
	// 	nethttp.WithMiddleware(wait),
	// )

	myC := httpc.New[myclient.Client](
		// httpc.Client(c),
		httpc.BaseURL("http://localhost:8080"),
		httpc.Timeout("0ms"),
		httpc.Retry(httpc.RetryPolicy{
			Count: 1,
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
		panic(err)
	}
	if resp.IsFailure() {
		fmt.Printf("error(%d): %s\n", resp.StatusCode(), resp.String())
	} else {
		fmt.Printf("result: %+v\n", *kv)
	}
}
