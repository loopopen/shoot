# shoot Resty v3 adapter

This is an optional module. The core `github.com/loopopen/shoot` module does not
depend on Resty. It targets Resty v3 (`resty.dev/v3`), which is a separate
module from `adapters/resty2`.

```go
import (
	"resty.dev/v3"

	"github.com/loopopen/shoot/rest"
	shootresty "github.com/loopopen/shoot/adapters/resty3"
)

runtimeClient := resty.New()
defer runtimeClient.Close()

runtimeClient.SetDebug(true)
client := rest.New[API](
	rest.Adapter(shootresty.New(runtimeClient)),
	rest.BaseURL("https://api.example.com"),
)
```

The adapter uses Resty's high-level request pipeline. Buffered calls keep the
response body readable after Resty unmarshals it, and translate Resty's
response size error into `*rest.ErrMaxResponseBytes`. Streaming calls disable
automatic response parsing. Resty v3 still runs user response middleware for
those calls; its built-in auto-parse middleware returns without reading the
body. Close the stream body when you finish reading it.

Close a long-lived Resty client during application shutdown. Do not close it
after each request.
