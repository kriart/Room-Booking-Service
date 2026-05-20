package conference

import (
	"context"
	"fmt"
)

type MockClient struct{}

func (MockClient) CreateLink(_ context.Context, slotID, userID string) (string, error) {
	return fmt.Sprintf("https://conference.local/%s/%s", userID, slotID), nil
}
