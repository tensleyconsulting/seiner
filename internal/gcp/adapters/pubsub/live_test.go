package pubsub

import (
	"testing"

	ps "google.golang.org/api/pubsub/v1"
)

func TestSanitizePushEndpoint(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "https://hook.example.com/events", "https://hook.example.com/events"},
		{"strips query token", "https://hook.example.com/events?token=supersecret&foo=bar", "https://hook.example.com/events"},
		{"strips userinfo", "https://user:pass@hook.example.com/events", "https://hook.example.com/events"},
		{"strips fragment", "https://hook.example.com/events#secret", "https://hook.example.com/events"},
		{"strips all", "https://user:pass@hook.example.com:8443/v1/push?key=abc#frag", "https://hook.example.com:8443/v1/push"},
		{"malformed url strips query", "://bad?token=secret#frag", "://bad"},
		{"malformed url strips userinfo", "https://user:pass@hook.example.com:badport/events?token=secret#frag", "https://hook.example.com:badport/events"},
		{"malformed url missing scheme strips userinfo", "://user:p@ss@bad/events?token=secret", "://bad/events"},
		{"malformed url no scheme strips userinfo", "user:pass@hook.example.com:badport/events", "hook.example.com:badport/events"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := sanitizePushEndpoint(tc.in); got != tc.want {
				t.Errorf("sanitizePushEndpoint(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestDeliveryTypeSanitizesPushEndpoint(t *testing.T) {
	t.Parallel()
	sub := fromSubscription(&ps.Subscription{
		Name:       "projects/p/subscriptions/s",
		PushConfig: &ps.PushConfig{PushEndpoint: "https://u:p@hook.example.com/push?token=xyz"},
	})
	if want := "push (https://hook.example.com/push)"; sub.Delivery != want {
		t.Fatalf("Delivery = %q, want %q", sub.Delivery, want)
	}
}
