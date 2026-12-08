package main

import (
	"context"
	"examples/restexample/myclient"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/loopopen/shoot/rest"
)

func main() {
	startServer()

	myClient := rest.New[myclient.Client](
		rest.Adapter(rest.NewStdClient(&http.Client{
			Transport: logging(http.DefaultTransport),
		})),
		rest.BaseURL("http://localhost:8080"),
		rest.Timeout("0ms"),
		rest.Retry(rest.RetryPolicy{
			Count: 3,
		}),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	_, err := myClient.Set(ctx, myclient.NewKV("foo", "bar"))
	if err != nil {
		panic(err)
	}

	kv, resp, err := myClient.Get(
		ctx, "foo",
		rest.WithHeader("X-Request-ID", fmt.Sprintf("request-%d", time.Now().UnixNano())),
		rest.WithTimeout(2*time.Second),
		rest.WithBasicAuth("user", "password"),
	)
	if err != nil {
		panic(err)
	}
	if resp.IsFailure() {
		fmt.Printf("error(%d): %s\n", resp.StatusCode(), resp.String())
	} else {
		fmt.Printf("result: %+v\n", *kv)
	}

	showUser(ctx, myClient, 1)
	showUser(ctx, myClient, 2)
}

func showUser(ctx context.Context, client myclient.Client, id uint) {
	result, resp, err := client.GetUser(ctx, id)
	if err != nil {
		panic(err)
	}
	user := result.Data()
	outcome := "success"
	if resp.IsFailure() {
		outcome = "failure"
	}
	fmt.Printf(
		"GetUser(%d) %s: HTTP %d, model={code:%d, msg:%q, data:{name:%q}}\n",
		id, outcome, resp.StatusCode(), result.Code(), result.Msg(), user.Name(),
	)
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func logging(next http.RoundTripper) http.RoundTripper {
	return roundTripper(func(req *http.Request) (*http.Response, error) {
		start := time.Now()
		resp, err := next.RoundTrip(req)
		elapsed := time.Since(start)
		if err != nil {
			log.Printf("[HTTP] %s %s -> error: %v (%s)", req.Method, req.URL, err, elapsed)
			return resp, err
		}
		log.Printf("[HTTP] %s %s -> %d (%s)", req.Method, req.URL, resp.StatusCode, elapsed)
		return resp, nil
	})
}
