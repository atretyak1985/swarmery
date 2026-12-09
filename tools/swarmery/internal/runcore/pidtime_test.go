package runcore

import (
	"os"
	"testing"
	"time"
)

func TestProcessStartTimeSelf(t *testing.T) {
	start, ok := ProcessStartTime(os.Getpid())
	if !ok {
		t.Fatal("ProcessStartTime(self) not ok")
	}
	if since := time.Since(start); since < 0 || since > time.Hour {
		t.Fatalf("ProcessStartTime(self) = %v, not within the last hour (since=%v)", start, since)
	}
}

func TestProcessStartTimeUnknownPID(t *testing.T) {
	old := execPSLstart
	defer func() { execPSLstart = old }()
	execPSLstart = func(pid int) ([]byte, error) { return nil, &os.PathError{Op: "ps", Err: os.ErrNotExist} }
	if _, ok := ProcessStartTime(999999); ok {
		t.Fatal("ProcessStartTime should fail when ps fails")
	}
}
