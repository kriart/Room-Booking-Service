package domain

import "testing"

func TestAPIErrorError(t *testing.T) {
	t.Parallel()

	err := NewAPIError(400, "INVALID_REQUEST", "bad payload")
	if got := err.Error(); got != "INVALID_REQUEST: bad payload" {
		t.Fatalf("Error() = %q", got)
	}
}
