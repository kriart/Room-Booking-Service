# Room Booking Service

Сервис бронирования переговорок на Go + PostgreSQL.

## Что реализовано

Обязательная часть:
- `GET /`
- `GET /_info`
- `POST /dummyLogin`
- `GET /rooms/list`
- `POST /rooms/create`
- `POST /rooms/{roomId}/schedule/create`
- `GET /rooms/{roomId}/slots/list?date=YYYY-MM-DD`
- `POST /bookings/create`
- `GET /bookings/list`
- `GET /bookings/my`
- `POST /bookings/{bookingId}/cancel`

Дополнительно:
- `POST /register`
- `POST /login`
- опциональная `conferenceLink` при бронировании через mock-клиент
- `Makefile`
- `make seed`
- Swagger-документация, сгенерированная из аннотаций в коде
- нагрузочный benchmark и отдельный HTTP load-runner для самого горячего endpoint
- конфиг линтера `.golangci.yml`

## Архитектура

- `internal/http` — handlers и middleware
- `internal/service` — бизнес-логика
- `internal/repository/postgres` — SQL и persistence
- `internal/auth` — JWT и auth middleware
- `internal/conference` — mock внешнего conference service

## Схема БД

Основные таблицы:
- `users`
- `rooms`
- `schedules`
- `schedule_days`
- `slots`
- `bookings`

Ключевые ограничения:
- одна активная бронь на слот: partial unique index по `bookings(slot_id) where status = 'active'`
- одна запись расписания на переговорку: `UNIQUE(room_id)`
- уникальность слота: `UNIQUE(room_id, start_time, end_time)`

## Стратегия генерации слотов

Слоты материализуются в БД и имеют стабильные UUID.

Выбранный подход:
- при создании расписания слоты генерируются на 14 дней вперед
- фоновый reconciler раз в `SLOTS_REFRESH_INTERVAL` дотягивает все расписания до окна `today + 13 days`
- при запросе `/rooms/{roomId}/slots/list` сервис при необходимости догенерирует окно вперед как fallback для дат за пределом текущего окна
- генерация идемпотентна через `ON CONFLICT DO NOTHING`

Почему так:
- `slotId` должен быть стабильным и храниться в БД
- самый нагруженный endpoint — выдача слотов, поэтому выгоднее читать уже материализованные данные
- 14 дней дают запас относительно основного сценария из ТЗ с 7 днями
- фоновое поддержание окна убирает maintenance-нагрузку с hot endpoint в обычном случае
- lazy-generation оставлена как страховка для запросов далеко вперед

## Авторизация

Поддерживаются два варианта:
- тестовый JWT через `/dummyLogin`
- полноценные `/register` и `/login`

JWT содержит:
- `user_id`
- `role`

Для `/dummyLogin` используются фиксированные пользователи:
- admin: `11111111-1111-1111-1111-111111111111`
- user: `22222222-2222-2222-2222-222222222222`

## Conference Link

В `POST /bookings/create` поддержан флаг `createConferenceLink`.

- используется встроенный mock client
- при `createConferenceLink=true` ссылка создается синхронно до сохранения брони
- при ошибке создания ссылки бронирование не создается, запрос завершается `500`

## Swagger

Swagger генерируется из аннотаций в коде:
```bash
make swagger
```

Сгенерированные файлы находятся в:
- `internal/http/docs/docs.go`
- `internal/http/docs/swagger.json`
- `internal/http/docs/swagger.yaml`

UI доступен по пути:
- `/swagger/`

## Запуск

### Docker Compose

Требуемый способ запуска:
```bash
make up
```
или
```bash
docker compose up --build
```

Сервис должен быть доступен на `localhost:8080`.

### Локально без Docker

```bash
make build
make test
make run
```

`Makefile` уже содержит рабочие настройки Go-кэшей и proxy для этого окружения.

Для фонового обновления окна слотов используется:
```bash
SLOTS_REFRESH_INTERVAL=1h
```

Если установить `SLOTS_REFRESH_INTERVAL=0s`, фоновый reconciler отключится.

## Seed

Для наполнения БД тестовыми данными:
```bash
make seed
```

Сид добавляет:
- тестовых пользователей
- 2 комнаты
- расписания
- дни расписаний
- несколько будущих слотов

## Миграции

Миграции лежат в `migrations/`.

Есть сид фиксированных dummy-пользователей для `/dummyLogin`.

## Тесты

Что покрыто:
- unit tests для `auth`, `service`, `middleware`, `config`, `conference`, `clock`
- repository tests через `sqlmock`
- integration tests для:
  - сценария создания переговорки -> расписания -> получения слота -> брони
  - сценария отмены брони пользователем

Текущее суммарное покрытие:
- `81.2%`

Проверенные команды:
```bash
go test ./...
go build -buildvcs=false ./cmd/app
```

Проверка покрытия:
```bash
make coverage
```
или
```bash
go clean -testcache
go test -count=1 ./... -coverprofile=coverage.out
go tool cover -func=coverage.out
```

## Нагрузочное тестирование

Для самого горячего endpoint сделаны два вида проверки:
- micro-benchmark handler/service-path
- отдельный HTTP load-runner по живому API

Файл:
- `tests/load/slots_benchmark_test.go`
- `cmd/loadtest/main.go`

Команда:
```bash
go test ./tests/load -bench=. -benchmem -run=^$
```

И отдельный HTTP load test:
```bash
make load-test
```
Пример результата локального запуска:


Результат локального запуска:
```text
goos: windows
goarch: amd64
cpu: 11th Gen Intel(R) Core(TM) i7-11800H @ 2.30GHz
BenchmarkSlotsListHandler-16    194697    5852 ns/op    12506 B/op    74 allocs/op
```

Результат HTTP load test против `localhost:8080`:
```text
requests_total: 10915
requests_success: 10915
requests_failed: 0
success_rate: 100.00%
throughput_rps: 1091.50
latency_avg: 18.308516ms
latency_p50: 17.6938ms
latency_p95: 26.7535ms
latency_p99: 32.3717ms
latency_max: 52.4221ms
status_codes:
  200: 10915
```
