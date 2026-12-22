# Лабораторная работа №4

- **Цель работы**: завершение бэкенда для SPA: авторизация по JWT (Golang) с чёрным списком токенов в Redis и описание всех методов для Swagger
- **Порядок показа**: через Swagger (инкогнито) выполнить аутентификацию `POST /api/users/auth` и получить список услуг `GET /api/patients_categories`. Из браузера взять куку или JWT из ответа аутентификации и с помощью Insomnia/Postman вызвать `GET /api/patients_categories` (работает независимо от токена), `PUT /api/patients_categories/:id/publish` (гость — `401`, авторизованный — успех и обновление полей). Показать содержимое Redis через командную строку (`KEYS *`), в StarUML — свойство `signature` у сообщений диаграммы последовательностей
- **Контрольные вопросы**: куки, сессия, Redis, JWT, авторизация и аутентификация, SSO, двухфакторная аутентификация, RSA
- **Диаграмма классов**: с детализацией бэкенда (домены методов по url с интерфейсами, перечислить все методы, модели, таблицы БД). Диаграмма последовательностей: вся бизнес-логика HTTP-запросов без БД и нативного приложения; у сообщений указано свойство `signature` из диаграммы классов
- **Задание**: реализовать методы аутентификации и регистрации, автозаполнение пользователя в таблице услуг при создании новой записи, добавить описание методов в Swagger

Веб-сервис услуг на Go (Gin, GORM, MinIO, PostgreSQL, Redis). Все методы — в `/api`, ответ — JSON ресурса без обёртки, ошибки — пустое тело со стандартным кодом.

# Авторизация и Swagger

## Blacklist в Redis

Деавторизация (`POST /api/users/logout`) не удаляет токен, а кладёт его в чёрный список Redis
на оставшийся срок жизни токена. При каждом запросе валидность токена сначала проверяется
по чёрному списку.

Посмотреть черный список можнос помощью команд:

```
docker exec body_mass_index_redis redis-cli -a password KEYS 'patients_categories.jwt.*'
docker exec body_mass_index_redis redis-cli -a password GET "patients_categories.jwt.ВСТАВИТЬ_ТОКЕН"
docker exec body_mass_index_redis redis-cli -a password TTL  "patients_categories.jwt.ВСТАВИТЬ_ТОКЕН"
```

## Swagger

Генерация из комментариев (`swag init -g cmd/patients_categories/patients_categories.go`),
файлы в `docs/`. UI: `http://localhost:8080/swagger/index.html`.

Без авторизации в Swagger доступно только чтение данных (плитка, лента), регистрация
и аутентификация. Методы создателя и все изменяющие методы помечены «замком»
(`@Security BearerAuth`): чтобы открыть их в UI, нажмите `Authorize` и введите `Bearer <token>`.

# HTTP-методы

Адрес сервера: `http://localhost:8080`. Все методы начинаются с `/api`.
Ответ — JSON самого ресурса, без обёртки: код состояния передаётся HTTP-статусом,
тело при ошибке пустое.

1. `GET /api/patients_categories` — плитка: страница опубликованных услуг с признаком `is_creator`, фильтрация по возрасту `?age=N`, пагинация `?page=N&limit=M` (page с 1, limit 1..100, по умолчанию 1 и 10).
   Открыт без авторизации. Успех: `200` + `{"total": N, "page": N, "limit": N, "data": [...]}`. Ошибки: `400` — некорректный `age`, `page` или `limit`.
2. `POST /api/patients_categories` — создать черновик услуги с файлами изображения и видео; создатель берётся из JWT.
   Требует авторизацию. Тело запроса: `multipart/form-data` с полями `name`, `image`, `video`.
   Успех: `201` + услуга. Ошибки: `400`, `401`, `409` (у пользователя уже есть черновик).
3. `GET /api/patients_categories/draft` — черновик текущего пользователя, id не указывается (не более 1 записи).
   Требует авторизацию. Успех: `200` + услуга. Ошибки: `401`.
4. `GET /api/patients_categories/feed` — лента опубликованных услуг с признаком `is_liked` (см. «Лента в Redis»): без параметров первая карточка сессии, `?next=true` — следующая, `?id=X` — конкретная услуга.
   Открыт без авторизации; гость передаёт заголовок `X-Session-Id`. Успех: `200` + услуга с `position` и `total`. Ошибки: `400` — нет `X-Session-Id` у гостя или некорректный `id`, `404` — услуга не найдена.
5. `PUT /api/patients_categories/:id/publish` — публикация черновика, статус `draft` → `published`; только создатель услуги.
   Требует авторизацию. Тело запроса: JSON с полями `description`, `age`, `weight`.
   Успех: `200` + услуга. Ошибки: `400`, `401`, `403` (услуга другого пользователя), `404` — услуги нет.
6. `POST /api/patients_categories/:id/like` — лайк от текущего пользователя: `1` поставить, `0` снять.
   Требует авторизацию. Тело запроса: JSON `{"like": 1}` или `{"like": 0}`.
   Успех: `200` + `{"id": N, "likes": K}`. Ошибки: `400`, `401`.
7. `DELETE /api/patients_categories/:id` — удаление услуги текущего пользователя, статус меняется на `deleted` (soft delete).
   Требует авторизацию. Успех: `200`. Ошибки: `400`, `401`, `403` (услуга другого пользователя), `404` — услуги нет.
8. `POST /api/users/register` — регистрация пользователя; пароль сохраняется как sha1-хэш.
   Тело запроса: JSON `{"username": "admin", "password": "123456"}`.
   Успех: `201` + пользователь. Ошибки: `400` — пустые поля, `409` — логин уже занят.
9. `POST /api/users/auth` — аутентификация, при успехе возвращает JWT.
   Тело запроса: JSON `{"username": "admin", "password": "123456"}`.
   Успех: `200` + `{"access_token": "...", "expires_in": 3600000000000, "token_type": "Bearer"}`.
   Ошибки: `400`, `401` — неверный логин или пароль.
10. `POST /api/users/logout` — деавторизация: текущий токен попадает в чёрный список Redis.
    Требует авторизацию (заголовок `Authorization: Bearer <token>`).
    Успех: `200`. Ошибки: `401` — нет или неверный токен.

### Модель услуги в JSON

Поля JSON фиксированы: если значение пустое, поле всё равно присутствует.

```
id · name · description · age
weight · image_url · video_url
likes · creator_id
created_at · updated_at
```

- `creator_id` — id создателя услуги, единственное поле пользователя в модели услуги: вложенного объекта нет.
- `likes` — количество лайков; в таблице не хранится, считается при сериализации.
- `status` и `user_id` клиенту не передаются: статус услуги — системное поле, вместо `user_id` отдаётся `creator_id`.

Эта базовая модель возвращается в ответах создания, черновика и публикации. Ещё два признака
добавляются только в своих запросах и в остальных ответах отсутствуют:

- `is_creator` — только в плитке (`GET /api/patients_categories`): `1`, если услуга создана текущим пользователем, иначе `0`.
- `is_liked` — только в ленте (`GET /api/patients_categories/feed`): `1`, если текущий пользователь лайкнул эту услугу, иначе `0` (вычисляется по таблице `likes`).
- `position`, `total` — только в ленте: порядковый номер карточки в наборе сессии (1..100) и размер набора (100); при просмотре конкретной карточки по `?id=X` вне текущего набора `position` = 0.

Создание услуги двухступенчатое: `POST` создаёт черновик (`name`, `image_url`, `video_url`,
остальные поля пустые), `PUT .../publish` заполняет `description`, `age`, `weight`
и переводит услугу в `published`. Вернуть услугу из `published` в `draft` нельзя.

# Таблицы БД

Взаимодействие с БД через ORM (GORM). Миграции — `cmd/migrate`, модели — `internal/app/ds`.

### `patients_categories` — услуги

- `id` — `bigint`, первичный ключ, автоинкремент. В JSON: `id`
- `name` — `varchar(255)`, `not null`. В JSON: `name`
- `description` — `text`. В JSON: `description`
- `status` — `varchar(20)`, `not null`, по умолчанию `draft`, CHECK `status_in` (`draft`, `published`, `deleted`), индекс. Клиенту не передаётся
- `image_url` — `varchar(255)`, `not null`, по умолчанию `/static/image/default.jpg`, ссылка на файл в MinIO. В JSON: `image_url`
- `video_url` — `varchar(255)`, `not null`, по умолчанию `/static/image/Default.mp4`, ссылка на файл в MinIO. В JSON: `video_url`
- `age` — `bigint`. В JSON: `age`
- `weight` — `numeric(5,2)`. В JSON: `weight`
- `created_at` — `timestamptz`, по умолчанию `now()`. В JSON: `created_at`
- `updated_at` — `timestamptz`, по умолчанию `now()`, меняется при публикации и удалении. В JSON: `updated_at`
- `user_id` — `bigint`, `not null`, индекс, внешний ключ на `users(id)`. Заполняется на бэкенде из JWT. В JSON не передаётся, вместо него отдаётся `creator_id`, а `is_creator` — только в плитке

Файлы изображений и видео хранятся в MinIO в бакете `body-mass-index` с именами
`pc_<id>_img.<ext>` и `pc_<id>_video.<ext>`; в БД сохраняются только ссылки на них.

### `likes` — лайки

- `id` — `bigint`, первичный ключ, автоинкремент
- `user_id` — `bigint`, `not null`, внешний ключ на `users(id)`
- `patients_categories_id` — `bigint`, `not null`, внешний ключ на `patients_categories(id)`

Уникальный индекс `idx_likes_user_patients_categories (user_id, patients_categories_id)` —
один пользователь не может поставить два лайка одной услуге. Количество лайков не хранится,
считается `COUNT` при сериализации.

### `users` — пользователи

- `id` — `bigint`, первичный ключ, автоинкремент. В JSON: `id`
- `username` — `varchar(50)`, `not null`, `unique`. В JSON: `username`
- `password_hash` — `varchar(255)`, `not null`. Клиенту не передаётся

Пароль хранится в виде sha1-хэша (`internal/app/handler/auth.go`, `generateHashString`).
Миграция `cmd/migrate` перевела пароли, созданные в лабораторной №3, из открытого текста
в хэши (идемпотентно: значение из 40 hex-символов уже считается хэшем). Значение `user_id`
в услугах подставляется из JWT на бэкенде и с клиента не передаётся.

# Доп: пагинация, индексы, лента в Redis

## Генерация 100 000 услуг

```bash
go run ./cmd/seed
go run ./cmd/seed -count=50000 -user=admin -password=123456
```

`cmd/seed` создаёт (если нет) пользователя-создателя и вставляет пачками по 1000
опубликованных услуг со случайными `name`/`description` (faker), `age` 0–99,
`weight` 30–150 и `created_at`. Проверка:

```bash
docker exec body_mass_index_db psql -U postgres -d body_mass_index -c \
  "SELECT count(*) FROM patients_categories WHERE status='published';"
```

## Индекс для фильтра по возрасту

```bash
docker exec -it body_mass_index_db psql -U postgres -d body_mass_index
```

```sql
ANALYZE patients_categories;
-- 1. Без индекса: Seq Scan
EXPLAIN ANALYZE SELECT * FROM patients_categories WHERE status='published' AND age=50;

-- 2. Создаём составной индекс под фильтр плитки (status + age) и обновляем статистику
CREATE INDEX idx_patients_categories_status_age ON patients_categories(status, age);
ANALYZE patients_categories;
-- 3. С индексом: Index Scan (в разы быстрее)
EXPLAIN ANALYZE SELECT * FROM patients_categories WHERE status='published' AND age=50;

-- 4. Удаляем индекс
DROP INDEX idx_patients_categories_status_age;
ANALYZE patients_categories;
-- 5. Снова Seq Scan (медленно)
EXPLAIN ANALYZE SELECT * FROM patients_categories WHERE status='published' AND age=50;
```

## Лента в Redis

Лента — случайный набор из 100 неповторяющихся карточек с порядковыми номерами,
хранится в Redis и формируется при загрузке приложения (первый запрос ленты).
После просмотра 100-й карточки (`?next=true`) формируется новый набор.

- Владелец ленты: `user.<id>` для авторизованного (id из JWT), `guest.<X-Session-Id>` для гостя.
- `X-Session-Id` — UUID сессии из `localStorage` фронтенда, уходит в заголовке; без него гость получает `400`.
- Ключи Redis: `patients_categories.feed.<owner>.ids` (LIST из 100 id) и `patients_categories.feed.<owner>.pos` (текущая позиция), TTL 24 часа.

```bash
docker exec body_mass_index_redis redis-cli -a password KEYS 'patients_categories.feed.*'
docker exec body_mass_index_redis redis-cli -a password LLEN "patients_categories.feed.guest.<X-Session-Id>.ids"
docker exec body_mass_index_redis redis-cli -a password LRANGE "patients_categories.feed.guest.<X-Session-Id>.ids" 0 -1
docker exec body_mass_index_redis redis-cli -a password GET "patients_categories.feed.guest.<X-Session-Id>.pos"
```
