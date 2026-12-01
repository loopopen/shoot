package rest

import "testing"

type defaultClientAPI interface {
	ShootRest()
}

type defaultClientAPIImpl struct {
	conf Conf
}

func (*defaultClientAPIImpl) ShootRest() {}

type customClient struct{}

func (*customClient) Do(*Request) (*Response, error) { return nil, nil }

func TestNewSelectsClient(t *testing.T) {
	Register[defaultClientAPI](func(conf Conf) defaultClientAPI {
		return &defaultClientAPIImpl{conf: conf}
	})

	defaultAPI := New[defaultClientAPI]().(*defaultClientAPIImpl)
	if _, ok := defaultAPI.conf.Adapter().(*StdClient); !ok {
		t.Fatalf("default adapter = %T, want *rest.StdClient", defaultAPI.conf.Adapter())
	}

	custom := new(customClient)
	customAPI := New[defaultClientAPI](Adapter(custom)).(*defaultClientAPIImpl)
	if customAPI.conf.Adapter() != custom {
		t.Fatalf("configured adapter = %T, want supplied custom client", customAPI.conf.Adapter())
	}
}
