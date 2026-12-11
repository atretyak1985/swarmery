package loadsim

import (
	"testing"
	"time"
)

// Several open dashboard tabs each hold their own WebSocket and run their own
// reads; their polls are spread across a period rather than fired in lock step.
func TestClientStagger(t *testing.T) {
	cases := []struct {
		i, clients int
		want       time.Duration
	}{
		{0, 1, 0},
		{0, 4, 0},
		{1, 4, 1250 * time.Millisecond},
		{3, 4, 3750 * time.Millisecond},
		{6, 7, 6 * 5 * time.Second / 7},
	}
	for _, c := range cases {
		if got := ClientStagger(c.i, c.clients, 5*time.Second); got != c.want {
			t.Errorf("ClientStagger(%d, %d) = %v, want %v", c.i, c.clients, got, c.want)
		}
	}
}

func TestDefaultsOneClient(t *testing.T) {
	var c Config
	c.Defaults()
	if c.Clients != 1 {
		t.Fatalf("Defaults: Clients = %d, want 1 (the contract's one dashboard)", c.Clients)
	}
}
