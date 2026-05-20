FROM golang:1.25.1 AS builder
WORKDIR /app
ENV GOPROXY=https://goproxy.cn,direct
ENV GOSUMDB=off
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /room-booking-service ./cmd/app
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /room-booking-migrate ./cmd/migrate

FROM scratch AS runtime-base
WORKDIR /app

FROM runtime-base AS app
COPY --from=builder /room-booking-service /room-booking-service
EXPOSE 8080
CMD ["/room-booking-service"]

FROM runtime-base AS migrator
COPY --from=builder /room-booking-migrate /room-booking-migrate
COPY migrations /app/migrations
CMD ["/room-booking-migrate"]
