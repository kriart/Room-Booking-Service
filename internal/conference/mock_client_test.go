package conference

import (
	"context"
	"testing"
)

func TestMockClientCreateLink(t *testing.T) {
	t.Parallel()

	link, err := MockClient{}.CreateLink(context.Background(), "slot-1", "user-1")
	if err != nil {
		t.Fatalf("CreateLink() error = %v", err)
	}
	if link != "https://conference.local/user-1/slot-1" {
		t.Fatalf("unexpected link: %s", link)
	}
}
