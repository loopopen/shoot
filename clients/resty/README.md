# shoot Resty adapter

This is an optional module. The core `github.com/loopopen/shoot` module does not
depend on Resty.

```go
import (
	"github.com/go-resty/resty/v2"
	"github.com/loopopen/shoot/httpc"
	shootresty "github.com/loopopen/shoot/clients/resty"
)

runtimeClient := resty.New().SetDebug(true)
client := httpc.NewClient[API](
	httpc.WithClient(shootresty.New(runtimeClient)),
	httpc.BaseURL("https://api.example.com"),
)
```

The adapter uses Resty's high-level request pipeline. Streaming calls use raw
response mode and therefore skip Resty response middleware.
