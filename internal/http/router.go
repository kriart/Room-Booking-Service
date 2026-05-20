package http

import (
	stdhttp "net/http"

	httpSwagger "github.com/swaggo/http-swagger"

	"room-booking-service/internal/auth"
	"room-booking-service/internal/clock"
	"room-booking-service/internal/conference"
	_ "room-booking-service/internal/http/docs"
	"room-booking-service/internal/http/handlers"
	appmw "room-booking-service/internal/http/middleware"
	"room-booking-service/internal/repository/postgres"
	"room-booking-service/internal/service"
)

type Dependencies struct {
	JWTSecret string
	Store     *postgres.Store
}

func NewRouter(deps Dependencies) stdhttp.Handler {
	mux := stdhttp.NewServeMux()

	healthHandler := handlers.NewHealthHandler()
	authManager := auth.NewJWTManager(deps.JWTSecret)
	authService := service.NewAuthService(deps.Store, authManager)
	authHandler := handlers.NewAuthHandler(authManager, authService)
	authMiddleware := auth.NewAuthenticator(authManager)
	systemClock := clock.SystemClock{}
	roomService := service.NewRoomService(deps.Store)
	scheduleService := service.NewScheduleService(deps.Store, systemClock)
	slotService := service.NewSlotService(deps.Store)
	bookingService := service.NewBookingService(deps.Store, systemClock, conference.MockClient{})
	roomsHandler := handlers.NewRoomsHandler(roomService)
	schedulesHandler := handlers.NewSchedulesHandler(scheduleService)
	slotsHandler := handlers.NewSlotsHandler(slotService)
	bookingsHandler := handlers.NewBookingsHandler(bookingService)

	mux.HandleFunc("GET /", healthHandler.Root)
	mux.HandleFunc("GET /_info", healthHandler.Info)
	mux.HandleFunc("POST /dummyLogin", authHandler.DummyLogin)
	mux.HandleFunc("POST /register", authHandler.Register)
	mux.HandleFunc("POST /login", authHandler.Login)
	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)
	mux.Handle("GET /rooms/list", authMiddleware.Middleware(stdhttp.HandlerFunc(roomsHandler.List)))
	mux.Handle("POST /rooms/create", authMiddleware.Middleware(stdhttp.HandlerFunc(roomsHandler.Create)))
	mux.Handle("POST /rooms/{roomId}/schedule/create", authMiddleware.Middleware(stdhttp.HandlerFunc(schedulesHandler.Create)))
	mux.Handle("GET /rooms/{roomId}/slots/list", authMiddleware.Middleware(stdhttp.HandlerFunc(slotsHandler.List)))
	mux.Handle("POST /bookings/create", authMiddleware.Middleware(stdhttp.HandlerFunc(bookingsHandler.Create)))
	mux.Handle("GET /bookings/list", authMiddleware.Middleware(stdhttp.HandlerFunc(bookingsHandler.ListAll)))
	mux.Handle("GET /bookings/my", authMiddleware.Middleware(stdhttp.HandlerFunc(bookingsHandler.ListMy)))
	mux.Handle("POST /bookings/{bookingId}/cancel", authMiddleware.Middleware(stdhttp.HandlerFunc(bookingsHandler.Cancel)))

	return appmw.Chain(
		mux,
		appmw.RequestID,
		appmw.Recoverer,
		appmw.Logger,
	)
}
