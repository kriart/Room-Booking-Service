package conference

import "context"

type Client interface {
	CreateLink(ctx context.Context, slotID, userID string) (string, error)
}
