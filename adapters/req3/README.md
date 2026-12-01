# shoot Req adapter

This is an optional module. The core `github.com/loopopen/shoot` module does not
depend on Req.

```go
import (
	"github.com/imroc/req/v3"
	"github.com/loopopen/shoot/rest"
	shootreq "github.com/loopopen/shoot/adapters/req3"
)

runtimeClient := req.C().EnableDebugLog()
client := rest.New[API](
	rest.Adapter(shootreq.New(runtimeClient)),
	rest.BaseURL("https://api.example.com"),
)
```

The adapter uses Req's high-level request pipeline, preserving configured
middleware, authentication, retries, debugging, tracing, automatic encoding and
decoding, and transport behavior. Streaming calls disable automatic response
body reads but still run Req response middleware.
