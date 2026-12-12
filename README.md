# Практическая работа 6

Вариант 1: сервис бронирования переговорных комнат.

Выполнила: **Бочагова Екатерина Алексеевна**.

Go 1.22 или новее. Используется только стандартная библиотека, сторонних зависимостей нет. Проверено на Go 1.26.2.

## Установка и запуск

```bash
git clone git@github.com:nekkkkate/test-lab-6-bochagova-ekaterina.git
cd test-lab-6-bochagova-ekaterina
git switch app
go run ./cmd/server
```

После слияния обоих PR в `main` можно работать в `main`. Пока PR не созданы, полная реализация находится в `app`.

Сервер слушает `127.0.0.1:8080`. При первом запуске создаёт `data/bookings.json` и две комнаты: `room1`, `room2`. При следующих запусках загружает сохранённые комнаты и брони.

```bash
go run ./cmd/server -addr 127.0.0.1:8081 -data data/demo.json
```

По умолчанию запрос уведомления записывается в журнал; реальные сообщения не отправляются. Для локальной заглушки Notification Service можно задать endpoint:

```bash
go run ./cmd/server -notification-url http://127.0.0.1:9001/notifications/bookings
```

Остановка: `Ctrl+C`. Сервер ждёт завершения активных HTTP-запросов до 5 секунд.

## Публичный API

Go-пакет `booking` предоставляет `Service.CreateBooking`, `GetBooking`, `ListBookings`, `CancelBooking`. Зависимости `Repository`, `NotificationService` и часы передаются в `NewService`.

| HTTP | Операция | Успех |
|---|---|---|
| `POST /bookings` | Создать бронь | `201`, объект Booking |
| `GET /bookings/{id}` | Получить бронь | `200`, объект Booking |
| `GET /rooms/{id}/bookings` | Список комнаты, включая отменённые записи | `200`, массив Booking |
| `POST /bookings/{id}/cancel` | Отменить свою будущую бронь | `200`, Booking со статусом CANCELLED |

Создание:

```bash
curl -i http://127.0.0.1:8080/bookings \
  -H 'Content-Type: application/json' \
  -d '{"room_id":"room1","user_id":"user1","start_at":"2030-01-15T10:00:00+03:00","end_at":"2030-01-15T11:00:00+03:00"}'
```

Ответ для первой записи в пустом файле:

```json
{"id":"booking-1","room_id":"room1","user_id":"user1","start_at":"2030-01-15T10:00:00+03:00","end_at":"2030-01-15T11:00:00+03:00","status":"ACTIVE"}
```

В следующих запросах нужно использовать `id` из фактического ответа:

```bash
curl http://127.0.0.1:8080/bookings/booking-1
curl http://127.0.0.1:8080/rooms/room1/bookings
curl -i http://127.0.0.1:8080/bookings/booking-1/cancel \
  -H 'Content-Type: application/json' -d '{"user_id":"user1"}'
```

Время передаётся в RFC3339 с часовым поясом. Проверка рабочего времени производится по Москве, UTC+03:00. Секунды и наносекунды сохраняются. Тело запроса ограничено 1 МиБ; лишние поля и несколько JSON-документов отклоняются.

Ошибки операций возвращаются как `{"code":"BOOKING_CONFLICT","message":"..."}`. Ошибка входных данных — `400`, чужая отмена — `403`, неизвестная комната/бронь — `404`, конфликт интервала или состояния — `409`, ошибка хранения — `500`. Внутренние детали ошибки хранения в HTTP-ответ не попадают.

## Правила варианта

| № | Правило | Проверка |
|---|---|---|
| 1 | Начало строго раньше конца | UnitIntervalOrder, APIInvalidInputHasNoSideEffects |
| 2 | Один рабочий день, 08:00–20:00 МСК | UnitWorkingHours, SystemValidationDoesNotPersist |
| 3 | Минимум 30 минут включительно | UnitDuration |
| 4 | Максимум 2 часа включительно | UnitDuration |
| 5 | ACTIVE-брони одной комнаты не пересекаются | UnitOverlap, SystemConflictAndNeighbours, SystemConcurrentCreate |
| 6 | Соседние интервалы разрешены | UnitOverlap, SystemConflictAndNeighbours |
| 7 | Новая бронь получает ACTIVE | APICreateBooking, SystemHTTPFlow |
| 8 | Отмена только владельцем | UnitCancellation, SystemForbiddenCancellation |
| 9 | Отмена только ACTIVE до начала | UnitCancellation, SystemConcurrentCancel |
| 10 | Отмена сохраняет CANCELLED-запись | SystemCancelAndRebook, SystemReopenPreservesRoomsStatusesAndIDs |
| 11 | Отменённая бронь освобождает интервал | SystemCancelAndRebook |
| 12 | После сохранения инициируется уведомление | APICreateBooking, ContractNotificationPayload, SystemHTTPFlow |

Имена тестов в таблице приведены без префикса `Test`.

## Четыре вида тестов

| Вид | Настоящие компоненты | Замены | Команда |
|---|---|---|---|
| Unit, 5 тестов | Чистые правила интервалов и отмены | Нет хранилища и сети | `go test ./booking -run '^TestUnit' -count=1` |
| API, 7 тестов | Service и бизнес-валидация | RepositoryStub, записывающий NotificationService, фиксированные часы | `go test ./tests/api -count=1` |
| Contract, 9 тестов | HTTPNotifier, HTTP-обработчик, сериализация JSON | Внешний endpoint через httptest, RepositoryStub | `go test ./tests/contract -count=1` |
| System, 15 тестов | Service, JSON-файл, HTTP API, отдельный процесс сервера | Внешний сервис через локальную заглушку, фиксированные часы в бизнес-сценариях | `go test ./tests/system -count=1` |

Всего **36 тестов и 61 вложенный сценарий**. Во всех наборах минимум четыре содержательных сценария. Процессный тест остановки использует Unix-сигналы и на Windows пропускается.

Полная проверка:

```bash
go test ./... -count=1
go test -race ./... -count=1
go vet ./...
go build ./...
```

Покрытие:

```bash
go test ./... -coverpkg=./booking,./httpapi -coverprofile=coverage.out
go tool cover -func=coverage.out
```

Результат проверки: все тесты проходят, race detector не обнаружил гонок; покрытие пакетов `booking` и `httpapi` — **92,4%**. Файл `coverage.out` не включён в репозиторий.

## Уведомления и хранение

`NotificationService.SendBookingCreated(context.Context, Notification) error` получает `user_id`, `booking_id`, `room_id`, `start_at`, `end_at`. HTTP-адаптер делает POST JSON на переданный endpoint; успех — любой ответ 2xx, таймаут стандартного клиента — 5 секунд. Contract-тесты закрепляют запрос, точность времени, ошибки HTTP и отмену контекста.

Отдельный интерфейс преподавателя не приложен, поэтому указан локальный Go-контракт. Проверяется потребительский контракт с тестовым endpoint; совместимость с конкретной реализацией преподавателя нужно сверить с её интерфейсом.

Уведомление вызывается один раз после успешной записи. Его ошибка фиксируется в журнале, сохранённая бронь остаётся ACTIVE, операция создания остаётся успешной. Повторная доставка и гарантия отправки после падения процесса в задание не входят.

FileRepository защищает проверку конфликта и изменение данных общим mutex. Снимок сначала записывается во временный файл, синхронизируется и атомарно заменяет прежний; состояние в памяти меняется только после успешной записи. Ошибочные запросы не сохраняются. Повреждённый JSON не перезаписывается; занятый ID не используется повторно даже при восстановлении файла с отставшим счётчиком.

На один файл допускается один общий активный FileRepository в одном процессе. Несколько процессов требуют хранилища с межпроцессными транзакциями. `user_id` задаёт пользователя учебного API; интеграция с системой аутентификации не реализуется. Ограничения на прошлые даты, выходные и праздники в варианте не заданы.

## История TDD

В каждом RED-коммите добавлены тесты и минимальные заглушки интерфейсов, затем сохранена проходящая реализация. История не объединена в один коммит.

| Шаг | RED | GREEN |
|---|---|---|
| Правила | [74f2b7f](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/74f2b7f) | [8d857a2](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/8d857a2) |
| Go API | [5441f47](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/5441f47) | [dbf5b8b](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/dbf5b8b) |
| Хранение | [5608a61](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/5608a61) | [59ea343](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/59ea343) |
| Уведомления | [0b146a8](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/0b146a8) | [d1ca94f](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/d1ca94f) |
| HTTP API | [be7af0f](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/be7af0f) | [6b56548](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/6b56548) |
| Остановка и восстановление ID | [1d27ff2](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/1d27ff2) | [7858cbb](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/commit/7858cbb) |

Итоговый коммит проверенной реализации: **7858cbb23f062756a13eb1d2a69f7a80eb5e7087**. Следующие коммиты содержат README и отчёт. Текущий хеш всей работы, включая документы: `git rev-parse HEAD`.

## Два PR

PR создаются вручную; приведённые ниже ссылки открывают форму создания и не являются номерами уже созданных PR.

1. [Создать added api: api → main](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/compare/main...api?expand=1). Правила, Go API, unit- и API-тесты.
2. После слияния первого: [создать added app: app → main](https://github.com/nekkkkate/test-lab-6-bochagova-ekaterina/compare/main...app?expand=1). Файловое хранение, HTTP, уведомления, contract/system-тесты, README и отчёт.

При слиянии выбрать **Create a merge commit**, чтобы сохранить TDD-коммиты. В `main` оставлен начальный коммит, поэтому сравнение для первого PR содержит самостоятельное изменение.

## Отчёт

[Скачать Word-отчёт](report/ПР6_Бочагова.docx). В документе сохранены структура и оформление образца, заполнены анализ функциональности и 26 сценариев четырёх видов тестирования.
