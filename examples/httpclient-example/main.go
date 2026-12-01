package main

import (
	"context"
	"examples/httpclientexample/myclient"
	"fmt"
	"net/http"
	"time"

	"github.com/loopopen/shoot/clients/nethttp"
	"github.com/loopopen/shoot/httpc"
)

func Wait(next http.RoundTripper) http.RoundTripper {
	return nethttp.RoundTripper(func(req *http.Request) (*http.Response, error) {
		time.Sleep(time.Second)
		return next.RoundTrip(req)
	})
}

func main() {
	startServer()

	myC := httpc.New[myclient.Client](
		httpc.WithClient(
			nethttp.New(
				&http.Client{},
				nethttp.WithLogging(),
				nethttp.WithMiddleware(Wait),
			)),
		httpc.BaseURL("http://localhost:8080"),
		httpc.Timeout("0ms"),
		httpc.WithRetry(httpc.RetryConf{
			Count: 30,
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
