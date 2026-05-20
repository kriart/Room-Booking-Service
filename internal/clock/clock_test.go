package clock

import "testing"

func TestSystemClockNow(t *testing.T) {
	t.Parallel()

	now := SystemClock{}.Now()
	if now.IsZero() {
		t.Fatal("expected non-zero time")
	}
	if now.Location().String() != "UTC" {
		t.Fatalf("expected UTC location, got %s", now.Location())
	}
}
