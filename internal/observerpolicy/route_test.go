package observerpolicy

import "testing"

func TestRouteChannels(t *testing.T) {
	for _, c := range []struct {
		route                    string
		desktop, webhook, failed bool
	}{
		{route: ""},
		{route: `null`},
		{route: `{"other":{"desktop":true,"webhook":true}}`},
		{route: `{"k":{"desktop":true,"webhook":false}}`, desktop: true},
		{route: `{"k":{"desktop":false,"webhook":true}}`, webhook: true},
		{route: `{"k":{"desktop":true}}`, failed: true},
		{route: `{"k":{"desktop":null,"webhook":true}}`, failed: true},
		{route: `{"k":{"desktop":"true","webhook":true}}`, failed: true},
		{route: `{"k":null}`, failed: true},
		{route: `true`, failed: true},
		{route: `{`, failed: true},
	} {
		desktop, webhook, err := RouteChannels([]byte(c.route), "k")
		if desktop != c.desktop || webhook != c.webhook || (err != nil) != c.failed {
			t.Errorf("RouteChannels(%s) = %v %v %v", c.route, desktop, webhook, err)
		}
	}
}
