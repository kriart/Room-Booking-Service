package load

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/domain"
	"room-booking-service/internal/http/handlers"
	"room-booking-service/internal/service"
)

type slotStoreStub struct{}

func (slotStoreStub) RoomExists(ctx context.Context, roomID string) (bool, error) {
	return true, nil
}
func (slotStoreStub) EnsureSlotsGenerated(ctx context.Context, roomID string, requestedDate time.Time, horizonDays int) error {
	return nil
}
func (slotStoreStub) ListAvailableSlots(ctx context.Context, roomID string, date time.Time) ([]domain.Slot, error) {
	slots := make([]domain.Slot, 0, 16)
	for i := 0; i < 16; i++ {
		start := date.Add(time.Duration(i) * 30 * time.Minute)
		slots = append(slots, domain.Slot{
			ID:     roomID + "-slot",
			RoomID: roomID,
			Start:  start,
			End:    start.Add(30 * time.Minute),
		})
	}
	return slots, nil
}

func BenchmarkSlotsListHandler(b *testing.B) {
	svc := service.NewSlotService(slotStoreStub{})
	h := handlers.NewSlotsHandler(svc)

	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			req := httptest.NewRequest(http.MethodGet, "/rooms/room-1/slots/list?date=2026-04-06", nil)
			req.SetPathValue("roomId", "room-1")
			req = req.WithContext(auth.WithClaims(req.Context(), auth.Claims{Role: "user", UserID: "user-1"}))
			rr := httptest.NewRecorder()
			h.List(rr, req)
			if rr.Code != http.StatusOK {
				b.Fatalf("status = %d", rr.Code)
			}
		}
	})
}
