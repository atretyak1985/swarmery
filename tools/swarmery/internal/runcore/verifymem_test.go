package runcore

import "testing"

func TestVerifyMemBudget(t *testing.T) {
	for _, tc := range []struct {
		session int
		raw     string
		want    int
	}{
		{9216, "", 9216},
		{9216, "12288", 12288},
		{9216, "off", 0},
		{9216, "OFF", 0},
		{9216, "junk", 9216},
		{9216, "-5", 9216},
		{0, "4096", 4096},
	} {
		if got := VerifyMemBudget(tc.session, tc.raw); got != tc.want {
			t.Errorf("VerifyMemBudget(%d, %q) = %d, want %d", tc.session, tc.raw, got, tc.want)
		}
	}
}
