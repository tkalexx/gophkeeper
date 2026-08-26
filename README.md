# GophKeeper

Клиент-серверный менеджер паролей: регистрация/логин, клиентское шифрование, синхронизация между устройствами, CLI под Windows/Linux/macOS.

## Архитектура

| Слой | Решение |
|------|---------|
| Протокол | REST JSON (`api/openapi.yaml` — OpenAPI 3) |
| Auth | bcrypt + JWT (Bearer) |
| Шифрование | на клиенте: Argon2id → AES-256-GCM; соль аккаунта хранится на сервере и общая для устройств |
| Серверное хранилище | PostgreSQL (или in-memory, если `DATABASE_URL` не задан) |
| Локальный кэш | SQLite (`~/.gophkeeper/vault.db`) |
| Sync | монотонный `revision` + optimistic concurrency (`expected_revision`) |
| Клиент | Cobra CLI + информация о версии/дате сборки |

Типы записей: `login`, `text`, `binary`, `card`, `otp` (TOTP). У каждой записи есть произвольная текстовая метаинформация в зашифрованном payload.

### Необязательные фичи

- OTP (TOTP)
- OpenAPI/Swagger описание протокола (`api/openapi.yaml`)
- Интеграционные HTTP-тесты API (`internal/server/api`)

## Быстрый старт

### Сервер (in-memory)

```bash
make run-server
# слушает :8080
```

### Сервер + PostgreSQL

```bash
docker compose up -d
export DATABASE_URL='postgres://gophkeeper:gophkeeper@localhost:5432/gophkeeper?sslmode=disable'
export JWT_SECRET='change-me'
make build-server-postgres
./bin/gophkeeper-server
```

Сборка без `-tags postgres` использует in-memory store; при установленном `DATABASE_URL` такая сборка завершится ошибкой с подсказкой.

### Клиент

```bash
make build
./bin/gophkeeper version
./bin/gophkeeper register --server http://localhost:8080
./bin/gophkeeper add login
./bin/gophkeeper sync
./bin/gophkeeper list
./bin/gophkeeper get <id>
```

Кросс-сборка клиента:

```bash
make build-client-all
```

## Переменные окружения

**Сервер**

| Переменная | Описание | По умолчанию |
|------------|----------|--------------|
| `GOPHKEEPER_ADDR` | listen address | `:8080` |
| `DATABASE_URL` | PostgreSQL DSN | пусто → memory |
| `JWT_SECRET` | секрет JWT | `dev-secret-change-me` |
| `TOKEN_TTL_HOURS` | TTL токена | `24` |

**Клиент**

| Переменная | Описание |
|------------|----------|
| `GOPHKEEPER_HOME` | каталог данных (по умолчанию `~/.gophkeeper`) |
| `GOPHKEEPER_SERVER` | URL сервера по умолчанию |

## Безопасность

1. Пароль аккаунта хешируется bcrypt на сервере (аутентификация).
2. Тот же пароль на клиенте через Argon2id даёт master key; им шифруются все payload до отправки на сервер.
3. Сервер никогда не видит plaintext логинов, паролей, карт и т.д.
4. TLS рекомендуется на уровне reverse-proxy в продакшене.

## Синхронизация и конфликты

1. Клиент пушит dirty-записи с `expected_revision`.
2. При несовпадении ревизии сервер возвращает id в `conflicts`.
3. Затем клиент pull’ит актуальные данные — **побеждает версия сервера**.

## CLI

```
gophkeeper version
gophkeeper register [--server URL]
gophkeeper login [--server URL]
gophkeeper logout
gophkeeper sync
gophkeeper list
gophkeeper get <id>
gophkeeper add login|text|binary|card|otp
gophkeeper delete <id>
gophkeeper otp <id>
```

## Тесты

```bash
make test
make coverage   # go test ./... — цель ≥ 70% (сейчас ~73%)
```

## Структура репозитория

```
cmd/server          — HTTP-сервер
cmd/client          — CLI
internal/domain     — общие модели
internal/crypto     — Argon2id + AES-GCM
internal/server/*   — API, auth, store
internal/client/*   — local SQLite, sync, vault, CLI
api/openapi.yaml    — описание протокола
```
