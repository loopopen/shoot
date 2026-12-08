# shoot Resty adapter

This is an optional module. The core `github.com/loopopen/shoot` module does not
depend on Resty.

```go
import (
	"github.com/go-resty/resty/v2"
	"github.com/loopopen/shoot/rest"
	shootresty "github.com/loopopen/shoot/adapters/resty2"
)

runtimeClient := resty.New().SetDebug(true)
client := rest.New[API](
	rest.Adapter(shootresty.New(runtimeClient)),
	rest.BaseURL("https://api.example.com"),
)
```

The adapter uses Resty's high-level request pipeline. Streaming calls use raw
response mode and therefore skip Resty response middleware.
