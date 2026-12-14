package procbudget

import "testing"

func TestReadEventsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	const uuid = "0123abcd-0000-4000-8000-00000000abcd"
	if evs, err := ReadEvents(dir, uuid); err != nil || len(evs) != 0 {
		t.Fatalf("no file: ReadEvents = %v, %v; want none, nil", evs, err)
	}
	for _, ev := range []Event{
		{Limit: LimitMemory, Observed: 9800, Budget: 9216, Unit: "MB", Command: "jest"},
		{Limit: LimitWorkers, Observed: 2, Budget: 1, Unit: "workers"},
	} {
		if _, err := AppendEvent(dir, uuid, ev); err != nil {
			t.Fatal(err)
		}
	}
	evs, err := ReadEvents(dir, uuid)
	if err != nil || len(evs) != 2 || evs[0].Budget != 9216 || evs[1].Limit != LimitWorkers {
		t.Fatalf("ReadEvents = %+v, %v", evs, err)
	}
	if _, err := ReadEvents(dir, "../etc"); err == nil {
		t.Fatal("a non-uuid session id must be refused")
	}
}
