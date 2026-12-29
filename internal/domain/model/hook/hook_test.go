package hook

import (
	"net/netip"
	"testing"
)

func TestSubscription(t *testing.T) {
	c := Config{ID: "h", Business: "b", Version: 1, Name: " CRM ", URL: "https://example.org/hook", Headers: map[string]string{"authorization": "Bearer test"}, Events: []string{"booking.created"}, Delay: 1}
	s, e := New(c, nil, "")
	if e != nil {
		t.Fatal(e)
	}
	old := s.Config()
	if old.Name != "CRM" || old.Headers["Authorization"] != "Bearer test" {
		t.Fatal("normalization")
	}
	c.Headers["authorization"] = ""
	if _, e = New(c, &old, ""); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Config){
		func(x *Config) { x.ID = "" },
		func(x *Config) { x.Name = " " },
		func(x *Config) { x.URL = "http://example.org" },
		func(x *Config) { x.URL = "https://example.org:0" },
		func(x *Config) { x.URL = "https://127.0.0.1/" },
		func(x *Config) { x.URL = "https://other.example.org" },
		func(x *Config) { x.Retries = 11 },
		func(x *Config) { x.Events = nil },
		func(x *Config) { x.Events = []string{"other"} },
		func(x *Config) { x.Events = append(x.Events, x.Events[0]) },
		func(x *Config) { x.Headers = map[string]string{"host": "x"} },
		func(x *Config) { x.Headers = map[string]string{"X-Foo": "a\rb"} },
		func(x *Config) {
			x.Headers = map[string]string{}
			for k := 'A'; k < 'L'; k++ {
				x.Headers[string(k)] = "a"
			}
		},
	} {
		v := c.copy()
		change(&v)
		if _, err := New(v, &old, ""); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
	for _, ip := range []string{"::1", "10.0.0.1", "169.254.169.254", "100.64.0.1", "::ffff:127.0.0.1", "2001:db8::1"} {
		if Public(netip.MustParseAddr(ip)) {
			t.Fatal(ip)
		}
	}
	if !Public(netip.MustParseAddr("1.1.1.1")) || RetryDelay(2, 2) != 4 || RetryDelay(2, 10) != 512 {
		t.Fatal("retry policy")
	}
}
