# shoot Req adapter

This is an optional module. The core `github.com/loopopen/shoot` module does not
depend on Req.

```go
import (
	"github.com/imroc/req/v3"
	"github.com/loopopen/shoot/httpc"
	shootreq "github.com/loopopen/shoot/clients/req"
)

runtimeClient := req.C().EnableDebugLog()
client := httpc.NewClient[API](
	httpc.WithClient(shootreq.New(runtimeClient)),
	httpc.BaseURL("https://api.example.com"),
)
```

The adapter uses Req's high-level request pipeline, preserving configured
middleware, authentication, retries, debugging, tracing, automatic encoding and
decoding, and transport behavior. Streaming calls disable automatic response
body reads but still run Req response middleware.
