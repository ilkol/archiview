# archiview

CLI-инструмент на Go: подключается к работающей базе PostgreSQL, читает её схему и выводит ER-диаграмму в формате Mermaid.

## Возможности

- Таблицы и колонки с типами, приведёнными к компактному виду (`character varying` → `varchar`, `timestamp with time zone` → `timestamptz`).
- Маркеры ключей: `PK`, `FK`, `UK`.
- Признак `?` у колонок, допускающих `NULL`.
- Связи с кардинальностью, которая определяется по данным схемы:
  - один ко многим (`||..o{`);
  - один к одному, если колонки внешнего ключа совпадают с первичным или уникальным ключом (`||..o|`);
  - необязательная связь, если колонка внешнего ключа допускает `NULL` (`|o`).
- Детерминированный вывод: таблицы и ключи отсортированы, поэтому результат стабилен.

## Пример

Тестовая схема:

```sql
CREATE TABLE users (
    id    int PRIMARY KEY,
    email text NOT NULL UNIQUE
);

CREATE TABLE orders (
    id      int PRIMARY KEY,
    user_id int NOT NULL REFERENCES users(id)
);

CREATE TABLE profiles (
    id      int PRIMARY KEY,
    user_id int UNIQUE REFERENCES users(id),
    bio     text
);
```

Вывод `archiview -dbname demo`:

```mermaid
erDiagram
	users ||..o{ orders : orders_user_id_fkey
	orders {
		integer id PK
		integer user_id FK
	}
	users |o..o| profiles : profiles_user_id_fkey
	profiles {
		integer id PK
		integer? user_id FK,UK
		text? bio
	}
	users {
		integer id PK
		text email UK
	}
```

Связь `users ||..o{ orders` — обязательная (`user_id NOT NULL`), каждый заказ ссылается на одного пользователя. Связь `users |o..o| profiles` — необязательная с обеих сторон: `profiles.user_id` допускает `NULL` и уникален.

## Установка

Требуется Go (версия в `go.mod`).

```bash
go install github.com/ilkol/archiview/cmd/cli@latest
```

Или из исходников:

```bash
git clone https://github.com/ilkol/archiview.git
cd archiview
go build -o archiview ./cmd/cli
```

## Использование

```bash
archiview -dbname demo
```

| Флаг        | По умолчанию | Описание                    |
|-------------|--------------|-----------------------------|
| `-dbname`   | —            | имя базы данных (обязательный) |
| `-user`     | `postgres`   | пользователь                |
| `-password` | `postgres`   | пароль                      |
| `-host`     | `localhost`  | адрес сервера               |
| `-port`     | `5432`       | порт сервера                |

Результат выводится в `stdout`, поэтому его можно сохранить в файл:

```bash
archiview -dbname demo > schema.mmd
```

Для быстрого старта можно поднять PostgreSQL в Docker:

```bash
docker run --name pg -e POSTGRES_PASSWORD=postgres -p 5432:5432 -d postgres:16-alpine
docker exec pg psql -U postgres -c "CREATE DATABASE demo;"
```

## Как устроено

Код разделён на три слоя:

- `cmd/cli/postgres.go` — **читатель**: SQL-запросы к `information_schema` и сборка сырых строк.
- `cmd/cli/schema.go` — **модель**: типы `Table`, `Column`, `ForeignKey`, сборка таблиц и предикаты связей. Не знает ни про SQL, ни про Mermaid.
- `cmd/cli/mermaid.go` — **писатель**: превращает модель в текст `erDiagram`.

`main.go` связывает их: загрузить схему → напечатать.

## Тесты

```bash
go test ./...
```

Тесты делятся на три группы:

- **Юнит-тесты** (table-driven) — модель, сборка связей, нормализация типов, маркеры колонок. Не требуют базы.
- **Golden-тесты** — вывод сравнивается целиком с эталонными файлами в `cmd/cli/testdata/`. После проверки эталон обновляется флагом:
  ```bash
  go test ./cmd/cli -update
  ```
- **Интеграционные тесты** — читают реальную схему из PostgreSQL. Запускаются, если задана переменная `ARCHIVIEW_TEST_DSN`, иначе пропускаются:
  ```powershell
  $env:ARCHIVIEW_TEST_DSN="postgres://postgres:postgres@localhost:5432/archiview_test?sslmode=disable"
  go test ./cmd/cli
  ```
  Тесты создают и удаляют свои таблицы, поэтому лучше использовать отдельную базу, а не рабочую.

## Ограничения

- Читается только схема `public`.
- Представления (views) и материализованные представления не выводятся.
- Ограничение `UNIQUE`, созданное через `CREATE UNIQUE INDEX` без ограничения, не видно: инструмент читает `information_schema.table_constraints`.
- Связи строятся только по внешним ключам внутри одной схемы.
- Типы приводятся приблизительно: известны несколько типов, остальные получают `_` вместо пробелов.
- Пароль передаётся флагом `-password`, поэтому попадает в историю шелла. Переменная окружения пока не поддерживается.
- Вывод только в `stdout`.

## Роадмап

- Флаг `-schema` и фильтры таблиц (`-include`, `-exclude`).
- Представления как отдельный вид сущности.
- Вывод в файл (`-o`).
- Другие источники схемы: SQL-файлы, `docker-compose`, импорты Go-пакетов.
