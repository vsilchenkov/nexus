# DEPLOYMENT.md — установка, эксплуатация, обновление и откат Nexus

Руководство по развёртыванию Nexus в продакшене: установка на чистом Linux-сервере,
запуск полностью в Docker и с внешними хранилищами, конфигурация адресов/логинов/паролей,
обновление, смена версии и откат. Запуск под Docker на Windows — в конце документа.

> Для **локальной разработки и отладки в VS Code** см. отдельный файл
> [DEVELOPMENT.md](./DEVELOPMENT.md). Этот документ — только про эксплуатацию.

---

## 1. Что разворачиваем

Nexus — три stateless Go-сервиса плюс набор хранилищ:

| Сервис     | Порт(ы)                         | Назначение                                            |
|------------|---------------------------------|-------------------------------------------------------|
| `web`      | `8000`                          | REST API `/api/*`, SPA-админка, Swagger UI, единый вход боевого трафика (`/api/v1/*` → проксируется в Receiver) |
| `receiver` | `8080`                          | Приём `/api/v1/request/*`, `/api/v1/requestAsync/*`, `/api/v1/callback/*` |
| `sender`   | `9190` (gRPC) + `9093→9091` (admin/health/metrics) | Доставка во внешние URL, запись логов в ClickHouse |

| Зависимость | Версия | Порт(ы)        | Для чего                                      |
|-------------|--------|----------------|-----------------------------------------------|
| PostgreSQL  | 16     | `5432`         | Конфиг узлов, пользователи, audit, настройки  |
| Redis       | 7      | `6379`         | Кеш узлов, сессии, rate-limit, circuit breaker |
| ClickHouse  | 24     | `8123`/`9000`  | Логи всех вызовов                             |
| Kafka       | 3.9 (KRaft) | `9092`     | Очередь async-запросов (`nexus.async`/`.dlq`/`.paused`) + durable-буфер проваленных CH-батчей (`nexus.logs.retry`, §38) |
| Prometheus  | 2.55   | `9091→9090`    | Scrape метрик сервисов **и источник дашбордов панели** (KPI/очередь/графики, §21) |

Сервисы — stateless: всё состояние в хранилищах. Поэтому обновление и откат сводятся
к замене бинарей/образов; данные остаются в PostgreSQL/ClickHouse/Kafka/Redis.

Целевая версия Go для сборки из исходников — **1.27.4** (`go.mod`; образы собираются на `golang:1.27.4-alpine`).

---

## 2. Конфигурация: где задавать адреса, логины и пароли

Конфигурация разнесена на два слоя:

- **`.env`** — секреты и адреса хранилищ (логины, пароли, хосты, порты, `ENCRYPTION_KEY`).
  В git не коммитится. Шаблон — [.env.example](./.env.example).
- **`config/config.yml`** — параметры приложения (таймауты, размеры пулов, лимиты).
  В git не коммитится; шаблон — [config/config.example.yml](./config/config.example.yml).
  Значения вида `${PG_HOST:postgres}` подставляются из `.env` (после `:` — дефолт).

> В Docker-образы зашит `config.example.yml` как `/app/config/config.yml` (см. Dockerfile'ы
> в [deploy/docker/](./deploy/docker/)). Поэтому **в Docker реальный конфиг отдельно готовить
> не нужно — достаточно `.env`**: все адреса/секреты подставятся в плейсхолдеры
> `${VAR:default}`. Файл `config/config.yml` нужен только при нативном запуске бинарей.

Приоритет выбора конфига бинарём: `--config <path>` → `$NEXUS_CONFIG` → `--debug`
(берёт `config_debug.yml`) → `config/config.yml`.

### Полная карта переменных `.env`

| Переменная            | Назначение                                              | Дефолт в шаблоне      |
|-----------------------|---------------------------------------------------------|-----------------------|
| `VERSION`             | Не используется (registry-путь убран, §9.2); версия приложения — из git (§9.0). Можно удалить | —        |
| `PG_HOST`             | Хост PostgreSQL                                         | `postgres`            |
| `PG_PORT`             | Порт PostgreSQL                                         | `5432`                |
| `PG_USER`             | Логин PostgreSQL                                        | `nexus`               |
| `PG_PASSWORD`         | Пароль PostgreSQL                                       | `change_me_in_production` |
| `REDIS_HOST`          | Хост Redis                                              | `redis`               |
| `REDIS_PORT`          | Порт Redis                                              | `6379`                |
| `REDIS_USER`          | ACL-юзер Redis (6+); пусто = default-юзер               | пусто                 |
| `REDIS_PASSWORD`      | Пароль Redis                                            | пусто                 |
| `CH_HOST`             | Хост ClickHouse                                         | `clickhouse`          |
| `CH_PORT`             | Нативный порт ClickHouse (TCP 9000)                     | `9000`                |
| `CH_USER`             | Логин ClickHouse                                        | `default`             |
| `CH_PASSWORD`         | Пароль ClickHouse                                       | пусто                 |
| `KAFKA_BROKERS`       | Список брокеров через запятую                           | `kafka:9092`          |
| `PROMETHEUS_URL`      | Адрес сервера Prometheus (query API) — источник дашбордов панели (§21). Пусто = метрики панели деградируют | `http://prometheus:9090` (в `.env.example`); в `config.example.yml` пусто |
| `PROMETHEUS_RETENTION`| Глубина хранения метрик Prometheus (`--storage.tsdb.retention.time` в compose). Определяет доступную историю графиков/KPI и объём тома `prometheus_data` | `90d` |
| `DOCKER_LOG_MAX_SIZE` | §112: размер одного файла лога контейнера (`json-file`) до ротации, суффиксы `k`/`m`/`g`. Потолок лога контейнера = `DOCKER_LOG_MAX_SIZE × DOCKER_LOG_MAX_FILE` (§5.4.3). Применяется только пересозданием контейнера (`up -d`) | `50m` |
| `DOCKER_LOG_MAX_FILE` | §112: сколько файлов лога хранить на контейнер, включая текущий | `5` |
| `SENTRY_USE`          | Включить Sentry                                         | `false`               |
| `SENTRY_DSN`          | DSN Sentry                                              | пусто                 |
| `SENTRY_ENVIRONMENT`  | Окружение для Sentry                                    | `production`          |
| `ENCRYPTION_KEY`      | **Обязателен.** Ключ AES-256-GCM для шифрования кредов узлов и секретов настроек приложения в БД (§90.1) — 32 байта в base64 | заглушка |
| `NEXUS_RECEIVER_MAX_HOPS` | §32: лимит переходов запроса через шину (`X-Nexus-Hops`) до ответа 508 Loop Detected. `0` = дефолт 5; `<0` = защита от зацикливания выключена | `5` |

Дефолты `KAFKA_TOPIC_REPLICATION_FACTOR=1` и `KAFKA_TOPIC_MIN_INSYNC_REPLICAS=1` рассчитаны
на поставку из docker-compose — один брокер в KRaft-режиме, и менять их там не нужно.
**На кластере из 3+ брокеров** поднимите значения до `3` и `2` в `.env`: иначе топики
создаются в одной копии, и падение брокера теряет непрочитанные сообщения.
Обратное (RF выше числа брокеров) недопустимо — создание топиков упадёт с
`InvalidReplicationFactor`, а `ISR=2` на одной реплике завалит каждую запись producer'а
с `acks=all`. Значения применяются ТОЛЬКО при создании топика: существующему нужен
`kafka-reassign-partitions`.

> **Внешний Kafka — лимит размера сообщения.** §38 durable-retry при недоступности
> ClickHouse шлёт проваленные батчи логов (с телами request/response, до неск. МБ) в
> топик `nexus.logs.retry`. Топики создаются с `max.message.bytes` из
> `kafka.topic.max_message_bytes` (по умолчанию **64 МиБ** — запас под
> `receiver.max_async_body_bytes` 300 МиБ × 1.4 base64 async-envelope, §68), но **брокерский**
> дефолт `message.max.bytes`/`replica.fetch.max.bytes` (~1 МиБ) перебивает
> per-topic-конфиг. В bundled-compose это уже выставлено (`KAFKA_MESSAGE_MAX_BYTES`/
> `KAFKA_REPLICA_FETCH_MAX_BYTES = 67108864`). При **внешнем** Kafka-кластере выставьте
> на брокерах `message.max.bytes` и `replica.fetch.max.bytes` **не ниже**
> `kafka.topic.max_message_bytes`, иначе крупные retry-батчи отвергаются
> (`Message Size Too Large`) и логи теряются.

> **Большие тела сквозь шину (§42).** Лимит размера одного gRPC-сообщения Receiver↔Sender
> задаётся `receiver.sender_grpc.max_message_bytes` и `sender.grpc_max_message_bytes` (оба
> дефолт **64 МиБ**). Прежний дефолт gRPC (4 МиБ) рвал большой ответ апстрима
> `ResourceExhausted desc = grpc: received message larger than max`. Значения **двух сервисов
> должны совпадать**; держите их `≥ receiver.max_body_bytes`. Для ответов крупнее 64 МиБ —
> поднимите оба параметра. Async-путь: producer публикует сообщение размером до
> `kafka.topic.max_message_bytes` (BatchBytes продьюсера авто-подтягивается до этого лимита) —
> убедитесь, что брокерский `message.max.bytes` его не перебивает (см. выше).

> **С 1.34.0 конфиг задаёт ПОТОЛОК, а не действующий лимит (§97).** Значения ниже говорят,
> сколько шина способна переварить: под них настроены nginx, gRPC, Kafka и память сервисов.
> Сколько разрешено фактически — задаёт администратор в «Настройки → Общие» (по умолчанию
> **100 МиБ** для sync и async), меняется без рестарта и выше потолка не поднимается. Поэтому
> после обновления фактический лимит = 100 МиБ, даже если в конфиге 300: поднимать его надо в
> интерфейсе, а не в файле. Всё, что описано ниже про согласование потолков, в силе — просто
> потолок теперь именно потолок.
>
> **Два лимита тела, а не один.** `receiver.max_body_bytes` (300 МиБ) ограничивает ТОЛЬКО
> sync-путь `/api/v1/request/*`: тело идёт напрямую по gRPC, очередь не участвует.
> `receiver.max_async_body_bytes` (300 МиБ) ограничивает всё, что уезжает в Kafka —
> `/requestAsync/*`, `/callback/*` и sync-запрос к **paused**-узлу (§3.6, он тоже попадает в
> очередь). Async-потолок ниже потому, что тело едет в конверте base64 (+33%) и упирается в
> размер сообщения брокера, а не в память Receiver'а. Значение `0` → `min(10 МиБ,
> max_body_bytes)`, то есть конфиг без нового ключа ведёт себя как раньше.
>
> **С 1.34.0 оба лимита равны 300 МиБ**, но цепочка потолков под ними разная: у sync это
> gRPC и память, у async — Kafka (топик, брокер, consumer) и снова память. Async-цепочка
> длиннее, и при её подъёме НИ ОДНО звено нельзя пропустить.
>
> **Поднятие `receiver.max_body_bytes` на РАБОТАЮЩЕЙ установке** требует действий помимо правки
> `config.yml` — иначе крупное тело отвергается раньше, чем доходит до шины, либо теряется:
>
> 1. **Фронт-прокси — КАЖДЫЙ в цепочке.** `client_max_body_size` в nginx (см. раздел про
>    reverse-proxy) — не ниже нового лимита плюс запас; иначе клиент получает 413 от nginx,
>    и в логах шины запроса нет вовсе. Если nginx шины НЕ первый (признак — два адреса в
>    `X-Forwarded-For` боевого запроса), тот же потолок поднимается И на внешнем прокси —
>    иначе 413 придёт оттуда и до nginx шины запрос вообще не дойдёт.
> 2. **Брокер.** `message.max.bytes`/`replica.fetch.max.bytes` — не ниже
>    `kafka.topic.max_message_bytes` (в bundled-compose с 1.34.0 — 448 МиБ; для внешнего
>    кластера — руками). Брокерский дефолт ~1 МиБ **перебивает** per-topic конфиг.
>    `message.max.bytes` — динамический: меняется `kafka-configs --entity-type brokers --alter`
>    без рестарта брокера (проверено 02.09.2026), простой не нужен.
> 3. **Существующие топики — ОБЯЗАТЕЛЬНО при подъёме `max_async_body_bytes`** (в 1.34.0 он
>    поднимался): `kafka.topic.*` применяется лишь при создании топика, поэтому живые
>    `nexus.async`, `nexus.async.dlq`, `nexus.async.paused`, `nexus.logs.retry` остаются со
>    старым `max.message.bytes` — поднимите его `kafka-configs --alter` (команда ниже).
>    Пропуск этого шага = приём отвечает 200, а публикация падает «Message Size Too Large».
> 3a. **Consumer.** `kafka.consumer.fetch_max_bytes` и `max_partition_fetch_bytes` — не ниже
>    `topic.max_message_bytes`. Иначе сообщение записано, но **не вычитывается никогда**, и
>    партиция встаёт вместе со всем, что за ним стоит.
> 4. **Таймаут чтения.** `receiver.read_timeout_ms` включает приём тела: 300 МиБ на медленном
>    канале не влезают в прежние 10 с, клиент получает обрыв, а в логах шины запроса нет вовсе.
>    В поставке 600000 (10 мин) — 300 МиБ на канале 10 Мбит/с едут ~250 с, прежние 5 мин шли
>    впритык. Согласуйте с `client_body_timeout` на фронт-прокси (в поставке 600s).
> 5. **Память сервисов — главный ограничитель.** Тело sync-запроса лежит в RAM целиком — и в
>    Receiver, и в Sender, причём не в одном экземпляре. **Async дороже sync**: к телу
>    добавляются base64-конверт (+33%) и буфер продьюсера kafka-go (BatchBytes =
>    `topic.max_message_bytes`, 448 МиБ). Замеры на стенде 02.09.2026 (тело 300 МиБ,
>    `GOMEMLIMIT` как в контейнере):
>
>    | Сценарий | Receiver | Sender |
>    |---|---|---|
>    | sync, два одновременных | 1717 МиБ | 2304 МиБ |
>    | sync, три одновременных | 1835 МиБ | 2488 МиБ |
>    | async, один | 1809 МиБ | — |
>    | async, два одновременных | 2679 МиБ | 2647 МиБ |
>
>    Отсюда потолки receiver 3072m / sender 3072m (`override.yml` и `ha.yml`) — ~390 и ~425 МиБ
>    запаса на двух одновременных async. Брокер после сообщений на 420 МиБ держит ~832 МиБ,
>    его потолок поднят до 2560m (heap 1792m).
>    **С §93 (реплики receiver, sender и web) это ≈ 12.4 ГиБ потолков приложения плюс ≈ 4.3 ГиБ
>    инфраструктуры, итого ≈ 16.7 ГиБ** — сверьте с `free -g` ДО выката и снижайте вместе с
>    обоими лимитами тела, если памяти меньше.
>
> Sync-путь ограничен `receiver.max_body_bytes` (300 МиБ) и gRPC-лимитом (384 МиБ, обе стороны
> обязаны совпадать); async — `receiver.max_async_body_bytes` (300 МиБ) и Kafka: тело едет в
> конверте base64 (+33%), то есть 300 МиБ тела ≈ 420 МиБ сообщения при потолке топика 448 МиБ.
>
> **Цена async на 300 МиБ, принятая осознанно.** Kafka рассчитана на сообщения в единицы МиБ, и
> 420 МиБ — далеко за её типовым профилем. Что это значит на практике:
> - **партиция занята на всё время доставки** одного такого сообщения; всё, что стоит за ним в
>   той же партиции (а это все сообщения того же узла — ключ `node_path`, §80.1), ждёт;
> - брокер держит сообщение в heap на приёме и на отдаче — отсюда heap 1792m и `mem_limit` 2560m;
> - продьюсер Receiver'а выделяет буфер `BatchBytes` = `topic.max_message_bytes` (448 МиБ);
> - `retention.bytes` расходуется быстрее: 40 ГиБ на партицию — это ~95 таких сообщений.
>
> Если крупные тела нужны только «доставить», а очередь с ретраями и DLQ не нужна — sync дешевле
> по всем четырём пунктам.
>
> **Побочный эффект для ClickHouse.** У узла с `log_request_body` и выключенным `max_body_size`
> тело пишется в лог ЦЕЛИКОМ: после поднятия лимитов (обоих — sync и async) одна запись может
> весить 300 МиБ. Для узлов с
> крупными телами включайте `max_body_size` (он режет только лог-копию, на проброс не влияет) либо
> отключайте логирование тела — иначе таблица узла растёт на порядок быстрее расчётного retention.

Переменные `VERSION` и `REGISTRY_BASE` больше не используются: registry-путь деплоя убран
(§9.2), деплой — сборкой из исходников на сервере (§9.1). Версия приложения берётся из git
при сборке (§9.0).

> **Таймауты HTTP-серверов.** У Receiver они настраиваются (`receiver.read_timeout_ms`,
> `write_timeout_ms`, `idle_timeout_sec`), и `write_timeout_ms` обязан превышать максимальный
> `timeout_ms` узла — иначе долгий sync-запрос рвёт сам Receiver (рекомендация — 610000, см. §8).
> У Web задаётся только `web.idle_timeout_sec` (дефолт 120): read/write-таймауты там намеренно
> отсутствуют, потому что через Web идут SSE-стримы live-tail и проксирование тех же долгих
> sync-запросов. Админ-порт Sender таймауты имеет фиксированные (там только `/health`, `/ready`
> и `/metrics`).

### Метрики панели и Prometheus (§21)

Дашборды Web-панели (KPI на Overview: входящие/исходящие/очередь/ошибки за 24ч; per-node
throughput; на странице узла — KPI, перцентили p95/p99 и график трафика) питаются из **единого
источника — Prometheus** (секция `prometheus.url`). Это адрес query API сервера Prometheus (напр.
`http://prometheus:9090`), **а не** `/metrics` самих сервисов. В Docker — задаётся через
`PROMETHEUS_URL` (см. таблицу). ClickHouse в метриках больше не участвует — он остаётся чисто
хранилищем логов (поиск/просмотр/replay). per-node KPI/график узла считаются по per-node счётчикам
Sender'а (`nexus_requests_total`, `nexus_request_incomplete_total`, гистограмма
`nexus_request_duration_seconds`), причём счётчики пишутся **независимо** от `logging_enabled` узла —
поэтому метрики узла видны, даже если логирование в ClickHouse у узла выключено.

**Глубина истории.** Доступный период графиков/KPI ограничен retention Prometheus — переменная
`PROMETHEUS_RETENTION` (по умолчанию `90d`). Чем больше глубина и кардинальность (число узлов ×
методов × бакетов гистограммы), тем больше объём тома `prometheus_data` — следите за его размером.

**Деградация без Prometheus.** Если `prometheus.url` пуст или сервер недоступен — панель не
падает: глобальные KPI, очередь Kafka, per-node throughput и per-node KPI/график узла отдают нули с
флагами `prometheus_available=false` / `chart_available=false` в ответе API. Поэтому для prod с
дашбордами Prometheus нужно поднять и указать его URL; без него вся остальная панель (узлы, логи,
настройки, audit) работает как прежде.

**§22 — Telegram-уведомления теперь требуют Prometheus.** Планировщик алертов считает ошибки узлов
из метрики Sender `nexus_request_incomplete_total` через Prometheus query API (единый источник с
графиками), а не из ClickHouse. Без настроенного `prometheus.url` уведомления **не запускаются**
(в лог пишется warning). Если используете Telegram-алерты — Prometheus обязателен. Метрика
`nexus_request_incomplete_total{method,node}` отдаётся на `/metrics` Sender'а и должна попадать в
scrape-конфиг.

### Мониторинг Kafka (§31)

Admin-only экран `/kafka` (раздел «Аудит») питается из **Prometheus** (throughput/lag/ошибки/top-узлы)
и **Kafka Admin API** (топики/брокеры/ping). Что нужно для прод-развёртывания:

- **Сетевой доступ Web → Kafka-брокеры.** Web Service теперь опционально подключается к брокерам
  (read-only metadata: Metadata/ListOffsets/ListGroups/OffsetFetch) по адресам `kafka.brokers`
  (`KAFKA_BROKERS`). Если доступа нет или `kafka.brokers` пуст — admin-клиент не создаётся, блоки
  «Топики»/«Брокеры»/«Проверить кластер» помечаются недоступными (`kafka_available=false`), остальной
  экран (KPI/графики из Prometheus) работает.
- **Размер топиков — только через JMX-агент на брокере (§75).** Админ-протокол Kafka размера не
  отдаёт (`DescribeLogDirs` в клиенте не реализован), `kafka_exporter` его не экспортирует вовсе,
  поэтому колонка «Размер» питается метрикой `kafka_log_log_size{topic,partition}` из Prometheus.
  В compose-стеке это уже настроено: сервис `kafka` собирается из
  [deploy/docker/kafka.Dockerfile](deploy/docker/kafka.Dockerfile) (`apache/kafka` +
  `jmx_prometheus_javaagent`), агент включается `KAFKA_OPTS` и отдаёт `/metrics` на `7071`
  (наружу порт не публикуется), а Prometheus снимает его job'ом `kafka-jmx`. Следствия для
  эксплуатации:
  - образ брокера **собирается на сервере**, но сеть для этого не нужна: jar агента лежит в
    репозитории ([deploy/vendor/](deploy/vendor/), Apache-2.0). Другая версия или внутреннее
    зеркало — `docker compose build --build-arg JMX_AGENT_SRC=<путь-или-url> kafka`;
  - применение требует **пересоздания контейнера**: `docker compose up -d --build kafka`. Штатная
    команда обновления (`up -d --build web receiver sender`, §9.5) брокера не касается, поэтому
    после раскатки релиза это отдельный шаг. Javaagent грузится при старте JVM, значит брокер
    недоступен 30–60 с и `POST /v1/requestAsync/*` на это время отвечает ошибкой — ставьте в окно
    обновления;
  - **Prometheus обязан перечитать конфиг — иначе job `kafka-jmx` не появится.** Файл
    `deploy/prometheus.yml` монтируется bind'ом и читается только при старте процесса, а
    `--web.enable-lifecycle` в compose не включён, то есть `POST /-/reload` недоступен. Штатная
    команда обновления Prometheus не трогает, поэтому после релиза, добавившего или изменившего
    scrape job (§75 — первый такой), нужен отдельный шаг:

    ```bash
    docker compose restart prometheus   # перечитает конфиг: процесс стартует заново
    # ВНИМАНИЕ: `up -d prometheus` здесь НЕ работает. Спецификация сервиса не
    # менялась (образ, порты, монтирования те же), поэтому compose оставляет
    # контейнер как есть — «Container … Running», и в памяти остаётся старый
    # конфиг. Проверено на стенде: up -d новый job не подхватил, restart подхватил.
    # проверка: цель должна быть в состоянии up
    curl -s 'http://localhost:9091/api/v1/targets?state=active' | jq '.data.activeTargets[] | select(.labels.job=="kafka-jmx") | .health'
    ```

    Перезапуск безопасен: TSDB лежит в volume `prometheus_data`, история не теряется, простой —
    секунды (на это время не снимаются метрики и не считаются алерты). Пропуск шага выглядит
    ровно как «фича не завезли»: брокер отдаёт метрику, но её никто не собирает, и колонка
    «Размер» показывает «—» с подсказкой про ненастроенный экспортёр;
  - **ошибка в [deploy/kafka-jmx.yml](deploy/kafka-jmx.yml) не даст брокеру стартовать** (JVM не
    запускается с невалидным javaagent) — правки конфига агента проверяйте на стенде;
  - в версионировании образов §74.5 (`scripts/deploy/images.sh`, `NEXUS_SERVICES = web receiver
    sender`) брокер не участвует: откат кода Nexus его не затрагивает.
  - **внешний Kafka (вариант B)** свой агент не получает: попросите администраторов кластера
    поднять `jmx_exporter` на брокерах и добавить scrape job. Nexus не требует ничего, кроме
    метрики `kafka_log_log_size{topic}` в том же Prometheus. Без неё колонка показывает «—» с
    подсказкой — это штатное состояние, остальной экран работает.
- **Prometheus** тот же (`prometheus.url`). Async-трафик берётся из существующих
  `nexus_requests_total`/`nexus_request_incomplete_total` по `method="requestAsync"`. Дополнительно
  Receiver/Sender теперь экспонируют две новые серии на тех же `/metrics` (отдельный scrape не нужен):
  `nexus_kafka_in_flight{component="sender"}` (сообщения в обработке) и
  `nexus_kafka_produce_duration_seconds{topic}` (длительность публикации) — источник KPI «In-flight»
  и порога produce-latency.
- **Новые параметры конфига** (секция `web:`): `kafka_monitor_rate_limit_per_min` (дефолт 60 —
  лимит `/api/kafka/*` на пользователя) и `kafka_alerts_thresholds.*` (пороги health-banner/KPI,
  §31.5). Дефолты безопасны — задавать необязательно.
- **Доступ.** Раздел и все `/api/kafka/*` — только для роли `admin` (для остальных 403); метаданные
  кешируются в Redis (TTL 30с).

**§28 — Публичный адрес приложения (после публикации за доменом/reverse-proxy).** Полный адрес
узла, который показывает UI (`<origin>/api/v1/<verb>/<path>` + кнопка «Скопировать»), по умолчанию
берётся от адреса хоста в браузере. Когда приложение опубликовано под доменом (за reverse-proxy),
задайте публичный адрес в **Settings → Общие → Публичный адрес приложения** (например
`https://nexus.example.com`, только origin без пути и хвостового слеша). Значение хранится в
`app_settings` (БД, не env), правится admin'ом без рестарта; пустое — снова используется origin
браузера.

**§51 — Консоль служебных логов и runtime-уровень логирования.** Новый пункт сайдбара «Логи»
(admin): хвост slog-логов всех трёх сервисов + смена уровня логирования без рестарта. Для деплоя:

- **Миграций нет.** Уровень хранится в `app_settings.value → logging.level` (JSONB, 2=error..5=debug);
  не задан → используется `logging.level` из YAML каждого сервиса. Меняется через UI («Логи» →
  сегмент уровня) или `PUT /api/settings/app {"logging":{"level":N}}`; применяется во всех трёх
  сервисах через существующий Redis pub/sub (`nexus:config:reload`, секция `logging`).
- **Новые Redis-ключи** `nexus:logs:{receiver,sender,web}` — кольца последних ~2000 строк на сервис
  (LTRIM) с TTL 1 ч (логи мёртвого сервиса истекают). Память ~2–3 МБ суммарно; чистить вручную не
  нужно. Отдельный конфиг не требуется — используется общий Redis.
- Чувствительные значения атрибутов маскируются (`***`) ДО записи в Redis; лог-путь неблокирующий
  (при недоступном Redis строки дропаются, сервисы не тормозят).

**§52 — Трёхсостоянье статуса узла (OK/Degraded/Down).** Миграций и новой ENV нет. Для деплоя:

- **Метрика `nexus_node_last_request_error{node}` меняет значения**: было 0/1 («последний вызов
  ошибочен»), стало **0=ok (2xx), 1=degraded (ответил не-2xx <500), 2=down (транспортная ошибка
  или 5xx)**. Внешние алерты `>= 1` продолжают ловить любую проблему; порог «только down» — `>= 2`.
  Если на метрику завязаны дашборды с точным равенством `== 1` — обновите их.
- **Redis-ключ `nexus:node:last_error:<path>` меняет кодировку**: `"0"`=ok, `"1"`=down,
  `"2"`=degraded (кодировка НЕ совпадает с метрикой — намеренно, ради legacy-совместимости).
  Rolling-деплой безопасен: старые значения `"1"` новый Web читает как down (worst case,
  обновится следующим вызовом узла); старый Web при новом Sender degraded покажет как OK
  (транзиентно). Чистить ключи не нужно.
- API `GET /api/metrics/nodes`: новое поле `items[].last_outcome` (`ok|degraded|down`);
  `last_error` сохранено (back-compat, = `last_outcome != "ok"`).

### Генерация `ENCRYPTION_KEY`

Это 32 байта, закодированные в base64. Без валидного ключа сервисы не стартуют (exit 1).

```bash
# Linux / macOS
openssl rand -base64 32
```

Тонкие настройки приложения (таймауты, размеры пулов, лимиты узлов, параметры
ClickHouse-батчинга, cookie-флаги) живут в `config/config.example.yml` — правьте при
нативном запуске; в Docker они уже зашиты в образ и при необходимости переопределяются
монтированием своего `config.yml` (см. §7).

### Безопасность Web (Phase AUD.4)

- **Анти-брутфорс логина**: `web.login_rate_limit_per_min` (дефолт 10) — попыток
  `/api/auth/login` в минуту на IP и отдельно на login; превышение → 429 + запись в audit.
  `-1` отключает. При недоступном Redis лимит fail-open (вход не блокируется).
- **CSRF**: мутации `/api/*` под session-cookie дополнительно проверяются по заголовку
  `Origin` (несовпадение с Host → 403). Если публикуете Web за reverse-proxy, проследите,
  чтобы proxy не переписывал `Host` относительно того origin'а, с которого открыт UI
  (стандартная настройка `proxy_set_header Host $host` в nginx — корректна).
- **Security-заголовки**: Web выставляет CSP/nosniff/X-Frame-Options/Referrer-Policy
  автоматически; на `/swagger/*` CSP не ставится. Внешних источников CSP не разрешает
  вовсе: шрифты Inter/JetBrains Mono с §89.1 лежат локально и встроены в бинарь через
  `embed.FS` (`web-ui/src/assets/fonts` → `/assets/*.woff2`), запросов к
  `fonts.googleapis.com`/`fonts.gstatic.com` панель больше не делает — интерфейс
  полностью работоспособен в изолированном контуре. Обновление шрифтов —
  `scripts/fonts/update-google-fonts.ps1` (зеркало `.sh`).
- **Secure-флаг session-cookie (§90.2)**: `session_cookie_secure: true` означает «ставить
  `Secure`, когда запрос пришёл по HTTPS». Схема определяется по прямому TLS-соединению,
  заголовкам прокси (`X-Forwarded-Proto`, `X-Forwarded-Ssl`, `Front-End-Https`,
  `X-Url-Scheme`) и — если их нет — по `Origin` самого браузера. По обычному HTTP (вход по
  `http://<IP>:8000`) кука выдаётся без `Secure` и вход работает, поэтому менять конфиг при
  переходе между DNS-именем и IP больше не нужно. `false` запрещает `Secure` при любой схеме
  (аварийный выключатель).

  **Настраивать прокси не обязательно.** Если он не добавляет `X-Forwarded-Proto` — типовой
  случай, когда общий HAProxy правит другая команда, — схему подскажет `Origin`: браузер
  присылает его на всех мутациях, а кука ставится только в `Login`/`Logout`. Заголовок
  (`proxy_set_header X-Forwarded-Proto $scheme;` в nginx,
  `http-request set-header X-Forwarded-Proto https` в HAProxy) остаётся рекомендацией: он даёт
  прямой сигнал и не зависит от того, прислал ли браузер `Origin`.
- `session_cookie_samesite: none` без `session_cookie_secure: true` даёт warning
  при старте — такая комбинация отбрасывается браузерами. Учтите, что при `samesite: none`
  вход по обычному HTTP невозможен в принципе (браузеры требуют `Secure` для `None`);
  для схемы «и по DNS, и по IP» оставляйте `strict` или `lax`.
- **Доверенные прокси (Phase AUD.5)**: `receiver.trusted_proxies` и `web.trusted_proxies` —
  CIDR/IP, чьим заголовкам `X-Forwarded-For` сервис верит при определении IP клиента
  (аудит, логи ClickHouse). Дефолт — loopback + приватные сети (RFC1918/ULA), что покрывает
  docker-compose. Если перед Nexus стоит внешний reverse-proxy с публичным адресом —
  перечислите его адрес явно, иначе IP клиента в логах будет адресом прокси.

---

## 3. Вариант A — полностью в Docker (рекомендуемый путь установки)

Поднимает **всё**: три сервиса Nexus + PostgreSQL + Redis + ClickHouse + Kafka + Prometheus
из одного файла [deploy/docker-compose.yml](./deploy/docker-compose.yml).

### 3.1. Подготовка чистого Linux-сервера

```bash
# Docker Engine + плагин compose (Ubuntu/Debian; для RHEL см. docs.docker.com)
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker "$USER"   # перелогиньтесь, чтобы группа применилась
docker compose version            # проверка: должен быть v2+
```

### 3.2. Развёртывание

```bash
# 1. Получить код на сервер (git clone по вашему remote, либо распаковать архив)
git clone <repo-url> nexus && cd nexus

# 2. Подготовить секреты
cp .env.example .env
#    Отредактируйте .env: PG_PASSWORD, REDIS_PASSWORD, CH_PASSWORD,
#    и обязательно ENCRYPTION_KEY (см. §2). Дефолты KAFKA_TOPIC_* рассчитаны на
#    один брокер; на кластере 3+ брокеров поднимите их до 3 и 2 (см. §2).

# 3. Собрать образы и поднять стек
docker compose -f deploy/docker-compose.yml up -d --build

# 4. Дождаться, пока зависимости станут healthy
docker compose -f deploy/docker-compose.yml ps
```

Миграции схемы PostgreSQL применяются **автоматически** при старте контейнеров `web` и
`receiver` (см. §8). Отдельный шаг не нужен.

### 3.3. Bootstrap пароля администратора

Миграция создаёт пользователя `admin` с пустым (NULL) паролем — войти нельзя, пока пароль
не задан:

```bash
docker compose -f deploy/docker-compose.yml run --rm web --set-admin-password 'СильныйПароль'
```

Команда подключится к PostgreSQL, установит пароль и завершится.

### 3.4. Проверка

```bash
curl http://localhost:8000/health          # web
curl http://localhost:8080/health          # receiver
curl http://localhost:9093/health          # sender (admin-порт)

curl -X POST http://localhost:8000/api/auth/login \
  -H "Content-Type: application/json" \
  -d '{"login":"admin","password":"СильныйПароль"}'
```

- UI: `http://<сервер>:8000/`
- Swagger UI (§25): Web API — `http://<сервер>:8000/swagger/web/index.html`,
  Receiver API — `http://<сервер>:8000/swagger/receiver/index.html`
  (старый `/swagger/index.html` редиректит на web). Оба дока раздаёт Web-бинарь.

### 3.5. Управление стеком

```bash
docker compose -f deploy/docker-compose.yml logs -f web receiver sender   # логи
docker compose -f deploy/docker-compose.yml stop                          # остановить
docker compose -f deploy/docker-compose.yml down                          # снести контейнеры (данные в volume сохранятся)
docker compose -f deploy/docker-compose.yml down -v                       # снести вместе с данными (ОПАСНО)
```

---

## 4. Вариант B — Docker + внешние сервисы (PostgreSQL/ClickHouse/Kafka/Redis)

Когда хранилища уже развёрнуты отдельно (управляемый PostgreSQL, кластер ClickHouse,
общий Kafka и т.д.) — поднимаем только три сервиса Nexus через
[deploy/docker-compose.app.yml](./deploy/docker-compose.app.yml) (бундл-зависимости не запускаются).

**Внешний PostgreSQL — версии не ниже 16** (с 1.42.0, §116): миграции следующих релизов могут
использовать синтаксис PostgreSQL 13–16. Нативный PostgreSQL 12 на самом docker-хосте переносится в
контейнер стека целиком — все базы и роли — по §5.4.4.

### 4.1. Где указывать адреса/логины/пароли

Всё — в `.env`. Замените дефолтные хосты на адреса ваших сервисов:

```dotenv
# PostgreSQL
PG_HOST=pg.internal.example.com
PG_PORT=5432
PG_USER=nexus
PG_PASSWORD=<пароль>

# Redis
REDIS_HOST=redis.internal.example.com
REDIS_PORT=6379
REDIS_USER=               # если включён ACL — укажите юзера
REDIS_PASSWORD=<пароль>

# ClickHouse
CH_HOST=ch.internal.example.com
CH_PORT=9000             # нативный TCP-протокол
CH_USER=nexus
CH_PASSWORD=<пароль>

# Kafka (через запятую для нескольких брокеров)
KAFKA_BROKERS=kafka1.internal:9092,kafka2.internal:9092,kafka3.internal:9092

# Обязательно
ENCRYPTION_KEY=<base64 32 байта>
```

Если внешние сервисы крутятся **на самом docker-хосте**, используйте `host.docker.internal`
(в `docker-compose.app.yml` он уже проброшен через `extra_hosts`):

```dotenv
PG_HOST=host.docker.internal
CH_HOST=host.docker.internal
REDIS_HOST=host.docker.internal
KAFKA_BROKERS=host.docker.internal:9092
```

### 4.2. Запуск

```bash
docker compose -f deploy/docker-compose.app.yml up -d --build

# bootstrap пароля admin (как в §3.3, но с app-compose)
docker compose -f deploy/docker-compose.app.yml run --rm web --set-admin-password 'СильныйПароль'

docker compose -f deploy/docker-compose.app.yml ps
docker compose -f deploy/docker-compose.app.yml logs -f web receiver sender
```

### 4.3. Предусловия на стороне внешних сервисов

- **PostgreSQL**: должна существовать БД `nexus`, доступная под `PG_USER`/`PG_PASSWORD`.
  Таблицы создадутся автомиграцией (§8). У роли нужны права `CREATE` в этой БД.
- **ClickHouse**: пользователь должен иметь право создавать БД и таблицы — Nexus заводит
  по БД на команду (`nexus_<slug>`, для default — `nexus_default`) и создаёт таблицы логов.
- **Kafka**: автосоздание топиков на брокере должно быть **разрешено**, либо заранее
  создайте `nexus.async`, `nexus.async.dlq`, `nexus.async.paused` и `nexus.logs.retry` (Nexus сам пытается их завести с
  `retention.ms=7 дней` + `retention.bytes=40 ГиБ` **на партицию**; RF/ISR по умолчанию `1`/`1` —
  на кластере из 3+ брокеров поднимите до `3`/`2`, см. §2). Топик `nexus.logs.retry`
  (§38) — durable-буфер проваленных CH-батчей при недоступности ClickHouse; его retention должен
  покрывать максимально ожидаемый простой CH × объём логов (иначе при очень долгом простое старые
  батчи истекут по retention и не доедут в CH). Имя настраивается `kafka.retry_topic`; пустое
  значение полностью выключает retry (батчи теряются при сбое CH).

  Топик `nexus.async.paused` (§3.6, имя — `kafka.paused_topic`) — delay-очередь сообщений узлов,
  стоящих на паузе: они переносятся туда, чтобы не задерживать другие узлы в той же партиции
  основного топика. Обслуживается sweeper'ом Sender'а (`sender.paused_sweep`: `disabled`,
  `interval_sec` — тик планировщика и максимальная задержка доставки после снятия паузы,
  `max_scan`, `backstop_sec`, `continuous`). **Выключение sweeper'а означает, что накопленный за паузу
  бэклог не будет доставлен вообще**, а его retention должен покрывать максимально ожидаемую
  длительность паузы. Контроль — метрика `nexus_kafka_lag` по consumer-group
  `<kafka.consumer_group>-paused`: не убывающий после снятия пауз lag означает, что sweeper не
  работает (алерт `NexusPausedBacklogStuck`, §113.4).

  **§113.3: проход очереди — только по событию.** На тике `interval_sec` sweeper проходит очередь,
  только если судьба сообщений могла измениться: правка любого узла, «Очистить» во вкладке
  «Очередь» (сигнал через Redis), старт Sender'а или страховочный раунд раз в `backstop_sec`
  (6 ч). До §113 проход шёл каждые 30 с и переписывал всю очередь узла на паузе в хвост топика —
  на бою 06.10.2026 это дало 17 ГБ за 4 дня в одной партиции. Следствия для эксплуатации:

  - **`retention.ms` на `nexus.async.paused` не опускайте ниже 4 × `backstop_sec`** (24 ч при
    дефолте). Сообщение на паузе теперь переписывается не каждые 30 с, а раз в backstop, и
    при коротком retention протухнет, не дождавшись снятия паузы. Sender сам ограничивает backstop
    четвертью реального retention топика (читает его у брокера раз в 10 минут), а `Validate`
    отклоняет явно заданный `backstop_sec` больше `kafka.topic.retention_ms / 4`. Без ключа
    `backstop_sec` значение по умолчанию подгоняется само: 6 ч, а при `retention_ms` меньше суток —
    четверть retention. При `disabled: true` секция не проверяется вовсе — `Validate` общий для
    трёх сервисов, и выключенный sweeper не мешает стартовать Receiver'у и Web.
  - **Аварийный выключатель:** `PAUSED_SWEEP_CONTINUOUS=true` в `.env` и пересоздание Sender'а
    (`docker compose up -d sender`; `restart` не перечитывает `.env`) возвращают проход на каждом
    тике (поведение до §113) без отката кода — если раунды по событию почему-то не доставляют
    снятую с паузы очередь. Цена — перезапись очереди каждые `interval_sec`. В `config.yml` ключ
    `sender.paused_sweep.continuous` читает эту переменную; сам файл не правится — он приезжает с
    тегом.
  - Наблюдение: `nexus_paused_sweep_passes_total{reason}` (рост `reason!="skip"` без действий
    людей — очередь снова переписывается вхолостую), `nexus_paused_nodes`,
    `nexus_paused_requeued_total{team,node}` (повторные переносы в хвост очереди паузы; в
    `nexus_requests_total` они больше не попадают).

  > **Смена retention/размера на УЖЕ существующем топике.** Nexus применяет `kafka.topic.*` из
  > `config.yml` **только при создании топика** (`CreateTopics`); `AlterConfigs` в коде нет, поэтому
  > правка `config.yml` **не меняет живой топик**. Чтобы изменить retention или лимит размера
  > сообщения на работающем брокере **без пересоздания и без простоя** — примените конфиг напрямую
  > (изменение мгновенное, данные и оффсеты сохраняются):
  >
  > ```bash
  > # retention.bytes — ПЕР-ПАРТИЦИЯ (суммарно по топику = значение × partitions)
  > docker compose exec -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-configs.sh \
  >   --bootstrap-server localhost:9092 --entity-type topics --entity-name nexus.async --alter \
  >   --add-config retention.ms=604800000,retention.bytes=42949672960
  > # лимит размера сообщения (например, после поднятия receiver.max_async_body_bytes):
  > docker compose exec -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-configs.sh \
  >   --bootstrap-server localhost:9092 --entity-type topics --entity-name nexus.async --alter --add-config max.message.bytes=469762048
  > # брокерский потолок — ТОЖЕ динамический, рестарт не нужен (проверено 02.09.2026).
  > # Без него per-topic значение не спасает: брокер отвергнет сообщение.
  > docker compose exec -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-configs.sh \
  >   --bootstrap-server localhost:9092 --entity-type brokers --entity-name 1 --alter --add-config message.max.bytes=469762048
  > # проверить: --describe вместо --alter/--add-config
  > ```
  >
  > Команда идёт в контейнер брокера по имени СЕРВИСА (`kafka`), а не контейнера
  > (`container_name` в compose не задан).
  > (образ `apache/kafka` — путь `/opt/kafka/bin`). **Сброс `KAFKA_OPTS` обязателен** (§75): в
  > переменной лежит `-javaagent` JMX-экспортёра, она действует и на CLI-утилиты, а порт 7071 уже
  > занят брокером — без сброса команда падает с «Prometheus JMX Exporter exiting», а не выполняет
  > работу. Повторите для `nexus.async.dlq`, `nexus.async.paused`
  > и `nexus.logs.retry`, чтобы все топики совпадали с `config.yml`. Альтернатива (с кратким
  > простоем) — обновить `KAFKA_LOG_RETENTION_*` в compose и `docker compose up -d kafka`, но
  > брокерный дефолт бьёт **только по новым** топикам; существующие всё равно правятся
  > `kafka-configs --alter`.
  > **Увеличение числа ПАРТИЦИЙ на живом топике.** Партиции — потолок параллелизма обработки
  > (§80.1): все сообщения одного узла идут с ключом `node_path`, попадают в одну партицию и
  > обрабатываются строго последовательно. Пока узлов на партицию немного, 4 партиций хватает; когда
  > соседи по хешу начинают ждать друг друга (растёт `nexus_kafka_lag` при живых приёмниках) —
  > партиции увеличивают. Значение `kafka.topic.partitions` в `config.yml` на существующий топик
  > **не действует** (применяется только при `CreateTopics`), менять нужно брокерной командой:
  >
  > ```bash
  > # 1. Посмотреть текущее состояние (партиции, лидеры, ISR)
  > docker compose exec -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-topics.sh \
  >   --bootstrap-server localhost:9092 --describe --topic nexus.async
  >
  > # 2. Увеличить до 8 (ТОЛЬКО увеличение; уменьшить нельзя — см. ниже)
  > docker compose exec -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-topics.sh \
  >   --bootstrap-server localhost:9092 --alter --topic nexus.async --partitions 8
  >
  > # 3. Те же топики очереди — чтобы поведение не разъезжалось
  > docker compose exec -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-topics.sh \
  >   --bootstrap-server localhost:9092 --alter --topic nexus.async.dlq --partitions 8
  > docker compose exec -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-topics.sh \
  >   --bootstrap-server localhost:9092 --alter --topic nexus.async.paused --partitions 8
  >
  > # 4. Проверить
  > docker compose exec -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-topics.sh \
  >   --bootstrap-server localhost:9092 --describe --topic nexus.async
  > ```
  >
  > Имя СЕРВИСА (`kafka`), а не контейнера: `container_name` в compose намеренно не задан, и
  > реальное имя зависит от имени проекта (`<project>-kafka-1`). Для вариантов A/B добавьте
  > свой `-f` (§9.1). **Плейсхолдеры в угловых скобках в bash не подставляйте:** такую строку
  > shell разберёт как перенаправление ввода и упадёт с `No such file or directory`.
  > — **сброс `KAFKA_OPTS` обязателен** (§75), иначе команда падает на занятом порту JMX-агента.
  >
  > Что обязательно знать ДО выполнения:
  >
  > - **Уменьшить число партиций нельзя.** Kafka такой операции не поддерживает; единственный путь
  >   назад — удалить и создать топик заново, потеряв всё, что в нём лежит. Увеличивайте с запасом,
  >   но не «на всякий случай»: пустые партиции стоят файловых дескрипторов и памяти брокера.
  > - **Порядок доставки узла разрывается на границе изменения.** Партиция выбирается хешем от
  >   `node_path` по ЧИСЛУ партиций, поэтому после `--alter` сообщения того же узла поедут в другую
  >   партицию, чем лежащие там уже. FIFO внутри узла сохранится только внутри каждой партиции, а
  >   между «старыми» и «новыми» сообщениями порядок не гарантирован. Для узлов, которым порядок
  >   важен, выполняйте изменение **на разобранной очереди**: поставьте узлы на паузу (§3.6) либо
  >   дождитесь `nexus_kafka_lag ≈ 0`, и только потом меняйте партиции.
  > - **Само по себе увеличение партиций не ускоряет обработку.** Потолок параллелизма —
  >   `min(partitions, число читающих горутин Sender'а)`; горутин столько же, сколько партиций у
  >   consumer-группы на инстанс. Если Sender один и упирается в CPU или во внешний приёмник,
  >   партиции не помогут — смотрите §80.4 (`async_max_inflight`) и латентность получателя.
  > - **Consumer-группа переживает изменение**: после `--alter` происходит ребаланс, оффсеты по
  >   существующим партициям сохраняются, новые партиции стартуют с нуля. Простоя нет, но в момент
  >   ребаланса возможна пауза обработки в несколько секунд.
  > - **`retention.bytes` считается ПЕР-ПАРТИЦИЯ.** После увеличения партиций суммарный потолок
  >   топика вырастает пропорционально (`retention.bytes × partitions`) — если место на диске
  >   ограничено, пересчитайте значение (см. блок про `kafka-configs` выше).
  > - **`config.yml` тоже обновите** (`kafka.topic.partitions`): на живой топик это не влияет, но
  >   новая инсталляция и пересозданные топики должны получать то же число, иначе стенд и бой
  >   разъедутся.
  >
  > **Отдельно про размер DLQ.** Раздутый `nexus.async.dlq` (гигабайты, сотни тысяч сообщений) —
  > это не проблема партиций, и увеличением партиций он не лечится. Смотрите §36: работает ли
  > репроцессор, не истекает ли `dlq_ttl_seconds` быстрее, чем сообщения успевают доставиться, и
  > нет ли узла, который льёт в DLQ постоянно (метрика `nexus_dlq_reprocess_total{result}` и
  > вкладка «Очередь» узла). Размер топика виден в UI Kafka (§75).
>
> **DLQ — источник тела для повтора (§96).** С этого раздела «Повторить» и «Повторить все сейчас»
> берут тело не из журнала ClickHouse (там лежит копия, усечённая по `max_body_size`), а из
> оригинального конверта в `nexus.async.dlq`. Отсюда два эксплуатационных следствия:
> - **окно повтора с полным телом = `kafka.topic.retention_ms`** (по умолчанию 7 суток) и короче
>   срока хранения логов; за его пределами повтор записи с усечённой копией отклоняется с причиной
>   `original_unavailable` — это защита, а не сбой (иначе в приёмник ушёл бы обрезанный JSON);
> - **Web обязан видеть брокеры** (`kafka.brokers` в его конфиге). Без Kafka повтор деградирует до
>   журнальной копии: мелкие тела повторяются как раньше, крупные — отклоняются.
>
> Чем на самом деле кормится приёмник, показывает `nexus_replay_body_source_total{node,source}`:
> рост `source=log` на узле с включённым лимитом тела означает, что окно retention коротко,
> `rejected` — что тело потеряно и запись придётся пересылать из системы-источника.
- **Redis**: при включённом ACL задайте `REDIS_USER` и `REDIS_PASSWORD`.

---

## 5. Вариант C — Docker, внешний только ClickHouse (PG/Redis/Kafka — в Docker) — основной прод-путь

Когда есть отдельный (управляемый или кластерный) ClickHouse, а PostgreSQL, Redis и Kafka
удобнее держать рядом в Docker. Это **рекомендуемый прод-вариант**, поэтому его compose лежит
в корне проекта — [docker-compose.yml](./docker-compose.yml) — и запускается стандартной
командой `docker compose up -d` **без** `-f` (не нужно помнить, какой файл прод). Поднимает
bundled PostgreSQL + Redis + Kafka + Prometheus + три сервиса Nexus, **без** контейнера ClickHouse.

> Корневой `docker-compose.yml` уже монтирует `config/config.yml` поверх зашитого в образ
> `/app/config/config.yml` для всех трёх сервисов (см. §7) — отдельный override для конфига не
> нужен. Перед первым запуском создайте `config/config.yml` из
> [config/config.example.yml](./config/config.example.yml) (если правите дефолты; плейсхолдеры
> `${VAR}` в нём берутся из `.env`).

### 5.1. Где указывать адрес/логин/пароль ClickHouse

В `.env` задаются только параметры внешнего ClickHouse; PG/Redis/Kafka остаются на дефолтных
именах контейнеров — их хосты менять не нужно:

```dotenv
# Внешний ClickHouse
CH_HOST=ch.internal.example.com
CH_PORT=9000              # нативный TCP-протокол
CH_USER=nexus
CH_PASSWORD=<пароль>

# Bundled PG/Redis — задайте только пароли (хосты по умолчанию: postgres / redis):
PG_PASSWORD=<пароль>
REDIS_PASSWORD=<пароль>
# KAFKA_BROKERS=kafka:9092, PG_HOST=postgres, REDIS_HOST=redis — НЕ меняем

# Обязательно
ENCRYPTION_KEY=<base64 32 байта>
```

Если внешний ClickHouse крутится на самом docker-хосте — укажите `CH_HOST=host.docker.internal`
(проброшен в compose через `extra_hosts`).

### 5.2. Запуск

Из корня проекта, стандартной командой (compose сам берёт корневой `docker-compose.yml`):

```bash
docker compose up -d --build

# bootstrap пароля admin:
docker compose run --rm web --set-admin-password 'СильныйПароль'

docker compose ps
docker compose logs -f web receiver sender
```

Миграции PostgreSQL применяются автоматически (§8) — БД `nexus` и Redis/Kafka подняты в этом
же стеке, готовить их вручную не нужно.

### 5.3. Предусловия на стороне ClickHouse

Только для ClickHouse (как в §4.3): CH-юзер должен иметь право создавать БД и таблицы — Nexus
заводит БД на команду (`nexus_<slug>`, для default — `nexus_default`) и создаёт таблицы логов.
PostgreSQL/Redis/Kafka — bundled, как в Варианте A.

**ClickHouse должен быть доступен к моменту старта Sender'а.** `sender` подключается к CH на
старте и при неудаче завершается с кодом 1 (`bootstrap.MustClickHouse`), после чего Docker
перезапускает контейнер по кругу. `web` при недоступном CH стартует (replay и live-tail
отключаются), `receiver` в CH не ходит вовсе.

### 5.3.1. Закрытая самодостаточная установка (публичный сервер)

Если отдельного ClickHouse нет, весь стек должен жить в одном docker-compose, а сервер смотрит
в интернет — накладывайте на корневой файл
[deploy/docker-compose.standalone.override.yml](./deploy/docker-compose.standalone.override.yml).
Он делает две вещи:

1. **Добавляет контейнер `clickhouse`** (том `clickhouse_data`, healthcheck, `ulimits nofile`)
   и вписывает его в `depends_on` у `sender`. Внешних сервисов после этого не остаётся вовсе.
2. **Прячет на `127.0.0.1` всю инфраструктуру.** Корневой `docker-compose.yml` выставляет
   `postgres:5432`, `redis:6379`, `kafka:9092`, `prometheus:9091` и служебные порты `sender`
   на `0.0.0.0` — на публичном IP это открытые наружу хранилища. Снаружи остаётся только
   `web:8000`: через него идут и панель, и боевой трафик.

> **`!override` в этом файле обязателен, и это не стилистика.** Списки `ports` при наложении
> Compose **сливаются**, а не заменяются: без тега `postgres` получает ОБА маппинга —
> `0.0.0.0:5432` и `127.0.0.1:5432`, — то есть порт остаётся открытым наружу при полном
> ощущении, что он закрыт (проверено `docker compose config`). Тег заменяет список целиком.

Два способа применить:

```bash
# 1. Копией в корень — Compose подхватит автоматически, команды не меняются:
cp deploy/docker-compose.standalone.override.yml docker-compose.override.yml
docker compose up -d --build

# 2. Либо вторым -f, ничего не копируя (повторять в КАЖДОЙ команде compose):
docker compose -f docker-compose.yml -f deploy/docker-compose.standalone.override.yml up -d --build
```

**Проверить, что наружу действительно ничего не торчит** (после любой правки compose-файлов):

```bash
docker compose config --format json | python3 -c "
import json,sys
d=json.load(sys.stdin); bad=[]
for n in sorted(d['services']):
    for p in d['services'][n].get('ports',[]):
        ip=p.get('host_ip','0.0.0.0'); print(n, ip+':'+str(p['published']), '->', p['target'])
        if ip!='127.0.0.1': bad.append((n,ip,p['published']))
print('ОТКРЫТО НАРУЖУ:', bad or 'ничего')
"
```

Ожидаемый результат — 10 строк, из них ровно одна наружу: `web` (8000). Любая другая строка
с `0.0.0.0` — дефект конфигурации, наружу смотрит то, что не должно.

**Почему 8080 наружу не нужен.** Receiver обслуживает только `/api/v1/*`
([handler.go](../internal/receiver/adapter/in/http/handler.go)); прямой формы `/v1/request/...`
у него больше нет — она отвечает `404 API version required`. Весь боевой трафик приходит на Web,
который проксирует `/api/v1/*` в Receiver внутри `nexus_net` (§17.1, единый вход), и панель
раздаёт клиентам адреса узлов ровно в этом виде — `https://<хост>/api/v1/<команда>/<путь>`.
Поэтому `RECEIVER_BIND` по умолчанию `127.0.0.1`.

Ставить `RECEIVER_BIND=0.0.0.0` имеет смысл в одном случае: если приём запросов выносится
отдельным хостом, чтобы падение Web не останавливало боевой трафик (сейчас Web — единая точка
отказа для него). Тогда клиентам придётся раздать адрес, отличный от того, что показывает панель.

**`WEB_BIND` — когда появится reverse-proxy.** По умолчанию `0.0.0.0`, то есть панель доступна
сразу после `up -d` по открытому **HTTP**: сессионная кука и токены команд идут по сети
незашифрованными. На публичном сервере правильная схема — nginx/caddy на хосте слушает 443 с TLS
и проксирует на `127.0.0.1:8000`. Когда обёртка поднята и проверена, допишите в `.env`:

```dotenv
WEB_BIND=127.0.0.1
```

— порт уйдёт на loopback без правки compose-файлов. Минимум, который обязана делать обёртка:

```nginx
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;   # иначе все клиенты = 127.0.0.1
proxy_set_header X-Forwarded-Proto $scheme;
proxy_read_timeout 600s;      # sync-вызов живёт по таймауту узла, дефолтные 60 с его оборвут
client_max_body_size 320m;    # ≥ receiver.max_body_bytes (300 МиБ) + запас на заголовки
client_body_timeout  600s;    # приём 300 МиБ на медленном канале; согласовано с receiver.read_timeout_ms
```

Со стороны Nexus настраивать ничего не нужно: `trusted_proxies` по умолчанию покрывает loopback
и приватные сети, поэтому `X-Forwarded-For` от локального прокси принимается, и `client_host`
(§67) с rate-limit по IP продолжают видеть реальных клиентов.

В `.env` меняется ровно одна строка против §5.1 — адрес CH становится именем контейнера:

```dotenv
CH_HOST=clickhouse        # имя сервиса в сети nexus_net, НЕ внешний адрес
CH_PORT=9000              # нативный TCP; 8123 — это HTTP, он тут не нужен
CH_USER=default
CH_PASSWORD=<пароль>      # тот же попадёт в контейнер CH при первом старте
```

> **Смена пароля ClickHouse требует пересоздания контейнера, а не `restart`.** Entrypoint
> образа при каждом старте перезаписывает `/etc/clickhouse-server/users.d/default-user.xml`
> из `CLICKHOUSE_PASSWORD` (путь лежит в контейнере, не в томе), так что новый пароль
> подхватится — но переменные окружения фиксируются в момент СОЗДАНИЯ контейнера, поэтому
> после правки `.env` нужен `docker compose up -d` (пересоздаст), а не `docker compose restart`
> (перезапустит со старым значением). Том `clickhouse_data` при этом сохраняется, логи не
> теряются.

Порты CH публикуются только на `127.0.0.1` (`8123`, `9000`) — снаружи сервер их не отдаёт, а
операторские задачи (дампы, ручной SQL для внешних таблиц §64) делаются с самой машины или через
ssh-туннель. Открывать наружу — осознанно и только с непустым `CH_PASSWORD`.

**Ограничение автоподхвата.** Корневой `docker-compose.override.yml` — один на сервер. Если
нужен ещё и профиль малой памяти (§5.4, [deploy/docker-compose.override.yml](./deploy/docker-compose.override.yml)),
скопировать оба файла под одним именем нельзя — накладывайте оба через `-f`:

```bash
docker compose -f docker-compose.yml \
               -f deploy/docker-compose.standalone.override.yml \
               -f deploy/docker-compose.override.yml up -d --build
```

Альтернатива — [deploy/docker-compose.yml](./deploy/docker-compose.yml) (Вариант A, §3): тот же
полный стек одним файлом, но запускается только через `-f` и содержит дополнительно
`rabbitmq`/`loadtest` за профилями `stand`/`loadtest`.

### 5.4. Минимальные ресурсы сервера при низкой нагрузке

Сценарий: вариант C (внешний ClickHouse), единицы запросов в секунду, один узел шины,
десятки настроенных nodes. Числа в таблице сняты на Linux-контейнерах в простое
(`docker stats` без page cache и `process_resident_memory_bytes`); расчётные величины
помечены как «расчёт».

| Компонент                     | Память в простое   | CPU    | Обязателен |
|-------------------------------|--------------------|--------|------------|
| `receiver`                    | 8 МиБ / 30 МБ RSS  | ~0     | да         |
| `sender`                      | 13 МиБ / 36 МБ RSS | ~0     | да         |
| `web`                         | 19 МиБ / 53 МБ RSS | ~0     | да         |
| `postgres:16.16-alpine`       | ~145 МиБ           | ~0     | да         |
| `redis:7-alpine`              | ~20 МиБ            | ~0.3 % | да         |
| `kafka` (heap по умолчанию)   | ~1.2 ГБ (расчёт)   | 2–5 %  | да         |
| `kafka` (`-Xmx512m -Xms256m`) | ~515 МиБ           | ~0.6 % | да         |
| `prom/prometheus:v2.55`       | ~76 МиБ            | ~0.1 % | нет        |

Первое число для Go-сервисов — то, что показывает `docker stats` (без page cache), второе —
`process_resident_memory_bytes` вместе со страницами самого бинаря. У PostgreSQL в ~145 МиБ
входят `shared_buffers` (128 МБ по умолчанию). По Kafka замерено два состояния: свежий брокер
с дефолтным heap занимает 325 МиБ и растёт (`-Xmx1G -Xms1G` — это и дефолт
`kafka-server-start.sh`, и значение `KAFKA_HEAP_OPTS` в наших compose-файлах, переопределяемое
из `.env`), а брокер с `-Xmx512m -Xms256m` на аптайме в две недели — 515 МиБ. Отсюда ~1.2 ГБ для
дефолта: heap дорастает до потолка 1 ГБ плюс служебная память JVM.

**Healthcheck брокера тоже стоит денег, но немного.** Проверка `kafka-topics.sh --list` каждые
10 секунд поднимает отдельную JVM, и без сброса `KAFKA_HEAP_OPTS=` она наследует бюджет брокера.
Замер на стенде: пик 122 МиБ RSS с `-Xmx1G -Xms1G` против 91 МиБ с дефолтом для утилит
(`-Xmx256M`), длительность 1.27 с против 1.21 с. Гигабайт виден только в виртуальной памяти
(VSZ 2.6 против 2.1 ГБ): `-Xms` коммитит адресное пространство, но за секунду жизни процесса
физические страницы не трогаются. На сервере 2 ГБ эти ~30 МиБ идут поверх брокера каждые
10 секунд, а при `vm.overcommit_memory=2` (строгий учёт коммита, а не RSS) гигабайтный `-Xms`
может вообще не дать утилите стартовать — поэтому переменная в healthcheck сбрасывается.

**Kafka обязательна даже при чисто синхронном трафике.** `receiver` и `sender` на старте
вызывают `bootstrap.MustEnsureKafkaTopics` и завершаются с кодом 1, если брокер недоступен —
рубильника «async выключен» нет. Это и делает JVM-брокер самым крупным потребителем памяти
в минимальной установке. Prometheus, наоборот, необязателен: без него KPI, графики и экран
очереди Kafka в панели показывают нули (`prometheus_available=false`, §31), Telegram-алерты
не работают (§22), но сам трафик и `/metrics` сервисов не затрагиваются. Чтобы отключить —
оставьте `prometheus.url` пустым и поднимайте стек перечислением сервисов:
`docker compose up -d postgres redis kafka receiver sender web`.

**Итог по железу (вариант C, внешний CH):**

| Ресурс | Минимум | Рекомендуется |
|--------|---------|---------------|
| vCPU   | 2       | 2–4           |
| RAM    | 2 ГБ    | 4 ГБ          |
| Диск   | 10 ГБ   | 20 ГБ         |

В простое весь стек потребляет меньше 0.1 ядра — второе ядро нужно под сборку образов и GC
Kafka. 2 ГБ памяти реальны **только** с урезанным heap Kafka: ядро стека ≈ 0.9 ГБ, Prometheus
≈ 0.1 ГБ, Docker и ОС ≈ 0.4 ГБ. Диск: образы и build cache 4–6 ГБ, данные PostgreSQL/Kafka/
Prometheus 1–2 ГБ, остальное — логи Docker и запас.

**Минимальный профиль конфигурации.** Дефолты в `config.example.yml` рассчитаны на 500 rps
(§9.1 ТЗ). Для низкой нагрузки имеет смысл ужать:

| Где                  | Параметр                      | Дефолт                      | Минимум             |
|----------------------|-------------------------------|-----------------------------|---------------------|
| `.env`               | `KAFKA_HEAP_OPTS`             | `-Xmx1G -Xms1G`             | `-Xmx512m -Xms256m` |
| `.env`               | `PROMETHEUS_RETENTION`        | `90d`                       | `15d`               |
| `config.yml`         | `postgres.max_open_conns`     | 25                          | 10                  |
| `config.yml`         | `redis.pool_size`             | 50                          | 10                  |
| `config.yml`         | `redis.min_idle_conns`        | 10                          | 2                   |
| `config.yml`         | `clickhouse.workers`          | 2                           | 1                   |
| `config.yml`         | `clickhouse.buffer_max_size`  | 100000                      | 10000               |
| `config.yml`         | `sender.workers`              | 50                          | 10                  |
| `config.yml`         | `kafka.consumer.instances`    | 8                           | 1–2                 |
| `config.yml`         | `kafka.topic.partitions`      | 8                           | 1–2                 |
| `config.yml`         | `kafka.topic.retention_ms`    | 7 дней                      | 3 дня               |
| `config.yml`         | `kafka.topic.retention_bytes` | 40 ГиБ/партиция             | 2 ГиБ               |

- `KAFKA_HEAP_OPTS` — самая крупная экономия, ~600 МБ. Переменная объявлена в compose-файлах
  со значением по умолчанию `-Xmx1G -Xms1G` (столько же подставляет сам `kafka-server-start.sh`),
  поэтому меняется через `.env` или `docker-compose.override.yml` — править compose не нужно.
- `PROMETHEUS_RETENTION`: панели смотрят максимум 7 дней (§21). Каждый сервис отдаёт ~60 серий
  в простое плюс серии на узел, так что при ~500 сериях и scrape-интервале 15 с 90 дней хранения
  дают оценочно ~0.4 ГБ TSDB против ~0.07 ГБ на 15 днях.
- `clickhouse.buffer_max_size` — потолок строк, которые Sender копит в памяти при недоступном
  ClickHouse; со 100 000 строк и телами это гигабайты.
- `kafka.topic.partitions` на живой топик не влияет (применяется при `CreateTopics`): число
  партиций потом увеличивается через `kafka-topics --alter`, а уменьшить его нельзя.
  **`kafka.consumer.instances` держите равным числу партиций** при одной реплике Sender: активны
  `min(instances, partitions)`, поэтому 8 партиций при `instances: 4` дают половину простаивающих
  партиций (боевой случай 2026-08-07).

**Готовый профиль — [deploy/docker-compose.override.yml](./deploy/docker-compose.override.yml).**
Шаблон лежит в репозитории и приезжает на сервер вместе с кодом. Применить — скопировать его
в корень, где Compose подхватывает такой файл автоматически поверх `docker-compose.yml`
(команда запуска при этом не меняется):

```bash
cp deploy/docker-compose.override.yml docker-compose.override.yml
docker compose up -d --build
```

Корневой `docker-compose.override.yml` — в `.gitignore`: правки конкретного сервера (свои
лимиты, внешний PostgreSQL вместо bundled и т.п.) остаются локальными и не мешают `git pull`
при обновлении. Второй способ — не копировать, а подключать шаблон вторым `-f`
(`docker compose -f docker-compose.yml -f deploy/docker-compose.override.yml up -d --build`),
но тогда этот `-f` придётся повторять в каждой команде compose: `ps`, `logs`, `build`, `run`.

Содержимое профиля под 2 ГБ / 2 ядра:

```yaml
services:
  postgres:
    command: [postgres, -c, shared_buffers=64MB]
    mem_limit: 256m
  redis:
    mem_limit: 96m
  kafka:
    environment:
      KAFKA_HEAP_OPTS: "-Xmx512m -Xms256m"
    mem_limit: 768m
  prometheus:
    command:
      - --config.file=/etc/prometheus/prometheus.yml
      - --storage.tsdb.path=/prometheus
      - --storage.tsdb.retention.time=${PROMETHEUS_RETENTION:-15d}
    mem_limit: 192m
  kafka:
    environment: { KAFKA_HEAP_OPTS: "-Xmx1792m -Xms512m" }
    mem_limit: 2560m
  receiver:
    environment: { GOMEMLIMIT: 2400MiB }
    mem_limit: 3072m
  sender:
    environment: { GOMEMLIMIT: 2600MiB }
    mem_limit: 3072m
  web:
    environment: { GOMEMLIMIT: 150MiB }
    mem_limit: 192m
```

> **Почему у receiver и sender лимиты в разы больше остальных.** Тело sync-запроса живёт в памяти
> целиком, и не в одном экземпляре: Receiver держит его при чтении и ещё раз при сериализации в
> gRPC, Sender — тело запроса и тело ответа апстрима одновременно. При `max_body_bytes` 300 МиБ (1.34.0)
> замер на стенде дал 690 МиБ RSS у Receiver на одном запросе и 1.36 ГиБ у Sender на трёх
> параллельных. Прежние 192m/256m в этой таблице остались от лимита тела 10 МиБ и приводили к
> OOM-kill без внятной ошибки клиенту. Если через шину ходят только мелкие тела — можно вернуть
> прежние значения, но осознанно.

`mem_limit` — потолки, а не резервирование: в простое весь стек занимает ~1 ГБ, а лимиты нужны,
чтобы при всплеске ядро убило один контейнер, а не выбирало жертву само. Если через шину ходят
крупные тела (`receiver.max_body_bytes` — 300 МиБ), поднимите лимиты `receiver`
и `sender`. `GOMEMLIMIT` — мягкий потолок для сборщика мусора Go: он начинает собирать активнее,
не дожидаясь удвоения heap. Проверить, что получилось после наложения: `docker compose config`.

**Пиковый потребитель — не работа, а сборка.** Деплой идёт `docker compose up -d --build`, то есть
на сервере компилируется Go (образ `golang:1.27.4-alpine`, три бинаря, самый крупный — `web`
с вшитым SPA, ~65 МБ). Если сервер на 2 ГБ, собирайте по одному сервису
(`docker compose build web`, затем `receiver`, `sender`) — параллельная сборка трёх образов может
упереться в память линкера (см. также §6 про `-ldflags="-s -w"` при OOM). Базовый образ закреплён точной
версией (`golang:1.27.4-alpine`, с 1.42.0): отсутствующий в кеше тег Docker скачивает сам при
первой сборке, поэтому отдельный `docker pull` не нужен. До 1.42.0 стоял плавающий
`golang:1.26-alpine` — сборка брала устаревшую копию из кеша и падала с `go.mod requires go >= …` (§13).

**Внешний ClickHouse.** Сам сервер CH в этот бюджет не входит: в простое контейнер
`clickhouse-server:24-alpine` занимает ~525 МиБ, рабочий минимум — 2 vCPU / 2–4 ГБ.
Объём логов считайте от трафика: на стенде 40 091 записи заняли 3.08 МиБ на диске
(33.4 МиБ до сжатия) — это ~80 байт на запись при однотипных телах; на разнородном
боевом трафике закладывайте 100–500 байт на запись после сжатия, то есть при 1 rps
это ~10–45 МБ в сутки на одну таблицу логов.

---

### 5.4.1. Шаг к §93: nginx перед одиночным стеком (с 1.31.1)

Промежуточный профиль между обычным стеком и полным §93. Ставит балансировщик перед **прежними
одиночными** `web` и `receiver`: пар реплик нет, память растёт на 64 МБ (сам nginx), а схема входа
становится такой же, как в §93. Когда сервер будет готов к двум репликам — меняется только
подключаемый профиль, клиенты и адреса не трогаются.

**Что даёт уже сейчас**

- боевой `/api/v1/*` идёт **сразу в Receiver, минуя Web**: панель перестаёт быть частью горячего
  пути, её перезапуск не рвёт трафик;
- заголовки не теряются молча — `underscores_in_headers on` (иначе `X_Api_Key` исчезает бесшумно),
  `large_client_header_buffers 8 32k` (дефолт отвечает 400 на крупный JWT), `merge_slashes off`
  (§39 отдаёт хвост пути как есть);
- единая точка входа: наружу смотрит только nginx.

**Чего не даёт** — избыточности. Экземпляр каждого сервиса по-прежнему один, обновление
по-прежнему означает простой. Это подготовка, а не §93.

#### Включение состоит из ДВУХ частей

Сервис `nginx` лежит в корневом `docker-compose.yml` под `profiles: ["nginx"]` — по умолчанию он
не поднимается. Снятие публикации портов у `web`/`receiver` живёт в
`deploy/docker-compose.nginx.yml`: профиль решает, поднимать ли сервис, но **не меняет поля
соседних сервисов**, а пока nginx активен, порты 8000 и 8080 должны быть свободны.

> ⚠️ Активировать профиль и **забыть оверлей** — самая вероятная ошибка. Стек не поднимется:
> порт 8000 уже занят контейнером `web` («port is already allocated»).

**Порядок файлов значим: `deploy/docker-compose.nginx.yml` идёт ПОСЛЕДНИМ, после локального
override.** Его задача — СНЯТЬ публикацию портов, а побеждает всегда последний файл. Оба готовых
шаблона (`deploy/docker-compose.override.yml` и `standalone`) сами задают `ports` у `web`, поэтому
поставленный после них локальный override вернёт 8000 обратно, и балансировщик не поднимется:
«port is already allocated». Найдено на бою 23.08.2026.

Проще всего закрепить обе части в `.env` — тогда обычные команды работают без флагов:

```bash
COMPOSE_PROFILES=nginx
COMPOSE_FILE=docker-compose.yml:docker-compose.override.yml:deploy/docker-compose.nginx.yml
```

```bash
# После этого обновление — обычное, БЕЗ rolling.sh:
docker compose up -d --build

# ВКЛЮЧЕНИЕ НА УЖЕ РАБОТАЮЩЕМ СТЕКЕ — на шаг больше. Контейнеры web/receiver
# созданы со СТАРОЙ спецификацией и держат 8000/8080, пока их не пересоздать;
# `up -d` до них не доходит — падает раньше, на nginx. Поэтому сначала они:
docker compose up -d --no-deps --force-recreate web receiver
docker ps --format '{{.Names}}	{{.Ports}}' | grep -E 'web|receiver'   # маппингов быть не должно
docker compose up -d nginx

# Проверить:
curl -s http://localhost:8000/nginx-health     # ok
curl -s http://localhost:8000/api/version
docker compose ps                               # web, receiver, sender, nginx — healthy
```

> ⚠️ **Однократно: nginx нужно пересоздать при переходе на 1.32.1+.**
> Пересоздание `web`/`receiver` (`docker compose up -d --build …`) даёт контейнерам
> НОВЫЕ IP. Апстримы nginx объявлены с `server … resolve`, поэтому nginx
> перерезолвивает адреса в рантайме (`resolver 127.0.0.11 valid=10s`) — но только
> контейнер, ПОДНЯТЫЙ на образе с этой правкой. Старый работающий nginx этого не
> умеет: пока его не пересоздать (или не сделать `nginx -s reload`), он шлёт на
> исчезнувший IP → **502 на весь `/api/v1/*`** (инцидент kz 24.08.2026: выкат
> командой `up -d --build web receiver sender` оставил nginx нетронутым, и боевой
> вход лёг).
>
> **Дальше пересоздавать его при каждом выкате НЕ нужно** — nginx с `resolve` сам
> подхватывает новые адреса. Проверить, что работающий контейнер уже такой:
>
> ```bash
> docker compose exec nginx grep -h resolve /etc/nginx/dyn/web.conf
> ```
>
> Строка `server … resolve` есть → пересоздание nginx в выкате не требуется (нужно
> только когда меняется его собственный конфиг или образ — тогда это сказано в
> описании релиза). Пусто → пересоздайте один раз: `docker compose up -d --build nginx`.
> HA-стек (§5.5) обновляется через `rolling.sh`, который делает reload сам.

То же самое флагами, если не хочется править `.env` (локальный override — **последним** `-f`):

```bash
docker compose --profile nginx \r
               -f docker-compose.yml \r
               -f docker-compose.override.yml \r
               -f deploy/docker-compose.nginx.yml up -d --build
```

**Локальный `docker-compose.override.yml` менять не нужно.** Имена сервисов те же (`web`,
`receiver`, `sender`), поэтому все его секции — внешний PostgreSQL, ClickHouse в стеке, лимиты
памяти, `depends_on` — продолжают действовать; nginx-оверлей трогает ТОЛЬКО `ports` у `web` и
`receiver`. Два требования: при явных `-f` корневой override **не подхватывается сам**, и стоять он
должен ПЕРЕД nginx-оверлеем (см. выше про порядок).

> ⚠️ **Порт 8080 меняет привязку.** В корневом файле `receiver` публикует 8080 на `0.0.0.0`, а
> nginx слушает 8080 только на `127.0.0.1`. Клиенты, ходящие прямо в Receiver по `:8080`,
> перестанут достукиваться. Проверьте ДО выката: `ss -tnp 'sport = :8080' | head`. Если такие есть —
> `RECEIVER_BIND=0.0.0.0` в `.env`, но правильный путь раздать им адрес вида
> `https://<хост>/api/v1/<команда>/<путь>`.

> ⚠️ **Healthcheck внешнего прокси (HAProxy/nginx/ELB) обязан нести Host — иначе фронт молча
> метится DOWN.** Пока перед Nexus стоял только `web`, проверка вида `option httpchk GET /` (без
> заголовка Host) возвращала 200. С nginx впереди тот же запрос проксируется в `web` по HTTP/1.1,
> где Host обязателен, и Go отвечает `400 missing required Host header` — внешний балансировщик
> видит не-200, метит бэкенд недоступным и отдаёт 503 на весь домен. Nexus при этом полностью
> исправен. Найдено на бою `nexus-kz` 23.08.2026.
>
> Правьте проверку **внешнего** прокси одним из двух способов:
>
> - нацелить на `/nginx-health` — nginx отвечает 200 сам, без Host и без похода в web (это liveness
>   фронта; если web ляжет, клиент получит честный 502, а не 503 от балансировщика);
> - либо оставить `GET /`, но добавить Host (HAProxy 2.2+):
>   `option httpchk` + `http-check send meth GET uri / hdr Host <ваш-домен>` — так проверяется весь
>   путь до web, как было раньше.
>
> Пример для HAProxy на `nexus-kz` (host-конфиг, вне этого репозитория):
> `sudo sed -i 's|option httpchk GET /|option httpchk GET /nginx-health|' /etc/haproxy/haproxy.cfg`,
> затем `sudo haproxy -c -f …` и `sudo systemctl reload haproxy`.

#### Откат

Убрать `COMPOSE_PROFILES=nginx` и оверлей из `COMPOSE_FILE`, затем `docker compose up -d` —
публикация портов вернётся к `web`/`receiver`. Остановленный контейнер балансировщика удаляется
`docker compose rm -f nginx`.

### 5.4.2. ClickHouse: «уплывший» учёт памяти и смена версии (§109.7)

**Симптом.** Вставки логов периодически падают с
`code: 241, Memory limit (total) exceeded: would use 1.0x GiB … current RSS 150–250 MiB, maximum: 1.00 GiB`
(в Sentry — «clickhouse batch insert failed»), в `system.part_log` копятся упавшие слияния с
`error = 241`, а сам процесс ClickHouse занимает в разы меньше лимита. Потерь нет: отказ вставки
уходит в `nexus.logs.retry` (§38) и дозаписывается, но при длинной серии отстают слияния.

**Причина.** Внутренний счётчик памяти сервера (`MemoryTracking`) расходится с реальной памятью
процесса и растёт с аптаймом. Замер на ноде с `24.10.2.80` (плавающий тег `24-alpine`, аптайм 31
сутки): `MemoryTracking` 4.71 ТиБ при RSS 250 МиБ, 1.15 млн `MEMORY_LIMIT_EXCEEDED`. Коррекции
счётчика по данным jemalloc/cgroup в 24.10 нет — конфигом не лечится.

**Проверка** (`docker compose exec clickhouse clickhouse-client --query "…"`):

```sql
SELECT formatReadableSize(value) FROM system.metrics WHERE metric = 'MemoryTracking';
SELECT formatReadableSize(value) FROM system.asynchronous_metrics WHERE metric = 'MemoryResident';
SELECT value, last_error_time FROM system.errors WHERE name = 'MEMORY_LIMIT_EXCEEDED';
SELECT event_date, count() FROM system.part_log WHERE error = 241 GROUP BY event_date ORDER BY event_date;
```

`MemoryTracking` больше `MemoryResident` в разы, а не на проценты, — это оно.

**Лечение.**

1. Быстро: `docker compose restart clickhouse` (10–20 с; вставки на это время уходят в
   retry-топик и дозаписываются, логи в UI кратко недоступны). После рестарта `MemoryTracking`
   ≈ `MemoryResident`, но дрейф со временем возвращается.
2. Надёжно: смена версии на `clickhouse/clickhouse-server:26.3.33.24-alpine` (LTS; прогнана всем
   набором integration-тестов Nexus) **с включённой коррекцией счётчика** — в 26.3 она есть, но по
   умолчанию выключена. Все compose-файлы репозитория с контейнером ClickHouse —
   `deploy/docker-compose.yml` (Вариант A), шаблоны `deploy/docker-compose.standalone.override.yml`
   и `deploy/docker-compose.ha.standalone.override.yml`, `deploy/docker-compose.deps.yml`
   (разработка) — задают обе строки:

   ```yaml
   clickhouse:
     image: clickhouse/clickhouse-server:26.3.33.24-alpine
     command: ["--", "--memory_worker_correct_memory_tracker=1"]
   ```

**Смена версии ClickHouse на работающем сервере** (самодостаточный стек, CH в Docker):

1. **Бэкап тома — обязателен**: вернуться на 24.x после записи данных новой версией может не
   получиться. Имя тома — `docker volume ls | grep clickhouse` (обычно `nexus_clickhouse_data`).

   ```bash
   cd /opt/nexus
   docker compose stop clickhouse
   mkdir -p /opt/backup
   docker run --rm -v nexus_clickhouse_data:/data:ro -v /opt/backup:/backup alpine \
     tar czf /backup/ch-$(date +%F).tgz -C /data .
   docker compose start clickhouse
   ```

   Пока ClickHouse остановлен, вставки уходят в retry-топик — это штатно.
2. В локальном `docker-compose.override.yml` сервиса `clickhouse` заменить `image:` и добавить
   `command:` (как в шаблоне выше). Локальный файл мог отстать от шаблона — сверьте `diff`, но
   переносите только эти две строки.
3. Двумя шагами, чтобы не упереться в память малого сервера:
   `docker compose pull clickhouse`, затем `docker compose up -d clickhouse`.

   **Стек, где версия приходит из репозитория** — Вариант A (`deploy/docker-compose.yml`) или
   шаблон через `-f` (способ 2 §5.3.1, HA-шаблон): шаг 2 не нужен — строки уже пришли с тегом.
   Бэкап (шаг 1) делается ДО первого `up -d` после обновления репозитория. Чтобы
   пока остаться на прежней версии, положите рядом файл `docker-compose.clickhouse-pin.yml`

   ```yaml
   services:
     clickhouse:
       image: clickhouse/clickhouse-server:24-alpine
   ```

   и добавляйте его последним `-f` в каждую команду compose (аргумент `command:` из шаблона 24.x
   игнорирует). Тот же файл с `26.3.33.24-alpine` держит новую версию при откате релиза.
4. Проверка: `docker compose ps clickhouse` — `healthy`; `SELECT version()` — 26.3;
   `SELECT value FROM system.server_settings WHERE name = 'memory_worker_correct_memory_tracker'`
   — `1`; в логах Sender'а и Web нет ошибок ClickHouse; `nexus_kafka_lag{topic="nexus.logs.retry"}`
   возвращается к нулю; логи узлов открываются в UI; через сутки `MemoryTracking` ≈
   `MemoryResident`.
5. Откат: вернуть прежние `image:`/`command:` и восстановить том из архива шага 1. **Логи узлов,
   записанные после бэкапа, при этом пропадут**: 24.x их читать не обязан, а взять их повторно
   неоткуда.

   ```bash
   cd /opt/nexus
   docker compose stop clickhouse
   docker run --rm -v nexus_clickhouse_data:/data -v /opt/backup:/backup alpine \
     sh -c 'find /data -mindepth 1 -delete && tar xzf /backup/ch-<дата>.tgz -C /data'
   docker compose up -d clickhouse
   ```

Интроспекция схемы логов (§56: TTL, кодеки, индексы) на 26.3 видит таблицы так же, как на 24.x —
цикла `MODIFY TTL` после смены версии нет (сверено `SHOW CREATE TABLE`/`system.columns` на обеих).

### 5.4.3. Ротация логов контейнеров (§112)

Все compose-файлы задают сервисам драйвер `json-file` с потолком: `DOCKER_LOG_MAX_SIZE` (дефолт
`50m`) × `DOCKER_LOG_MAX_FILE` (дефолт `5`) = **250 МБ на контейнер**. Одиночный стек — до 2 ГБ,
пары реплик §93 — до 2.75 ГБ. До §112 потолка не было: лог nginx на бою дорос до 1.2 ГБ за 4 недели
и обнулялся только пересозданием контейнера.

- **Поменять потолок** — строки в `.env`, затем пересоздать контейнеры (`docker compose up -d`,
  порядок и оговорки — §9.1.7). `docker compose restart` настройку логов **не** применяет.
- **Глубина `docker logs`** у nginx при ~43 МБ в сутки — около 6 суток; у сервисов приложения
  больше. Журнал запросов шины хранится в ClickHouse и от этого не зависит.
- **Проверить действующие настройки:**

  ```bash
  docker inspect --format '{{.Name}} {{.HostConfig.LogConfig.Type}} {{.HostConfig.LogConfig.Config}}' $(docker ps -q)
  ```

  У контейнеров Nexus ожидается `json-file map[max-file:5 max-size:50m]`. `map[]` — контейнер
  создан до §112 и ещё не пересоздан.
- **Сколько логи занимают сейчас** (нужен root):

  ```bash
  sudo sh -c 'du -ch /var/lib/docker/containers/*/*-json.log*' | sort -h | tail -5
  ```

- **`/etc/docker/daemon.json` (`log-opts`) для Nexus не нужен**: явный `logging:` сервиса его
  перекрывает. Это способ ограничить ЧУЖИЕ контейнеры хоста, и правка требует рестарта dockerd, то
  есть всех контейнеров хоста.
- **Чего §112 не ограничивает:** тома данных (Prometheus — `PROMETHEUS_RETENTION`, Kafka —
  retention топиков, PostgreSQL, ClickHouse), файлы внутри контейнеров (Kafka пишет log4j-файлы
  в `/opt/kafka/logs` с почасовой ротацией без удаления — на бою ~2 МБ в неделю, очищаются
  пересозданием контейнера; GC-лог ограничен самим JVM: 10 × 100 МБ), file-fallback Sender'а,
  чужие контейнеры и процессы хоста, а также контейнеры из локальных копий шаблонов (§9.1.7).

### 5.4.4. Перенос нативного PostgreSQL в контейнер стека (§116)

С 1.42.0 минимальная поддерживаемая версия PostgreSQL — **16**, образ стека закреплён:
`postgres:16.16-alpine`. Сервер, где база работает нативно (служба ОС, контейнеры ходят к ней
через `host.docker.internal`, вариант B), переводится на bundled-контейнер варианта C. Переносится
**кластер целиком**: все базы и все роли с паролями, атрибутами и членством, свойства баз
`postgres`/`template1` и сеансовые настройки сервера (часовой пояс, форматы дат и чисел), а не только
база `nexus`. Инструмент — [scripts/deploy/pg_migrate_native.sh](scripts/deploy/pg_migrate_native.sh),
замысел и неочевидности — ТЗ [§116.5](specs/sections/116-go127-deps-pg16.md).

| Подкоманда | Что делает | Что меняет |
|---|---|---|
| `check` | осмотр источника (версия, базы, локали и кодировки, роли и вид хешей, расширения, табличные пространства, слоты и публикации, настройки — что перенесётся сам, что решать вам, что не переносить, `pg_hba`, кто подключён) и цели (расширения, кодировки и настройки в пробном контейнере образа, том пуст, порт не открыт наружу, диск); пробный снимок для сверки с замером времени | ничего |
| `dump [файл]` | отказывает, пока к источнику кто-то подключён; `pg_dumpall` клиентом 16.16 из образа по unix-сокету хоста от UID `postgres`; свойства `postgres`/`template1` и настройки сервера — в `.post.sql`; снимок для сверки; счётчики записи до и после дампа (писали во время дампа — дамп негоден) | файлы в `deploy/arc`, права 600 |
| `restore <дамп>` | инициализирует ПУСТОЙ том сервиса `postgres` временным контейнером без публикации порта, ограничивает `pg_hba` частными сетями, восстанавливает дамп с остановкой на первой ошибке, применяет `.post.sql`, собирает статистику, проверяет вход приложения (`PG_USER`/`PG_PASSWORD` из `.env`) по паролю, сверяет, проверяет ограждение | том `postgres_data` |
| `fence <дамп>` | после дампа в источник не писали (счётчики записи те же) — можно останавливать нативный сервер | ничего |
| `verify <дамп>` | сверяет цель со снимком: базы (кодировка, локаль, владелец, права, лимит, комментарий), роли (атрибуты, хеши паролей, срок), членство, настройки баз и ролей, настройки сервера, точные счётчики строк, схема числом объектов, значения последовательностей | ничего |

**Заранее, вне окна** (нативный сервер работает, Nexus обслуживает трафик):

```bash
cd /opt/nexus                        # каталог проекта

# 1. Закрыть порт будущего контейнера от внешней сети — в ЛОКАЛЬНОМ override (это
#    файл, который сейчас отключает bundled-postgres профилем disabled; для пар §93 —
#    третий -f из COMPOSE_FILE). Приём тот же, что в §5.3.1:
#      services:
#        postgres:
#          ports: !override
#            - "127.0.0.1:5432:5432"
#            - "10.1.2.3:5432:5432"      # LAN-адрес сервера — если к базе ходят с других
#                                        # серверов (адреса нативного: ss -ltn | grep ':5432 ')
#            - "172.17.0.1:5432:5432"    # если ходят контейнеры других стеков хоста
#    Корневой compose публикует 5432 на всех интерфейсах, и Docker делает это в обход
#    ufw: при правиле pg_hba для всей сети роли всех баз кластера открылись бы для
#    перебора паролей. Публикация на явных адресах проходит проверку; на всех
#    интерфейсах ("5432:5432") — только с NEXUS_PG_ALLOW_PUBLIC=1. Иначе check и
#    restore отказывают. Контейнер займёт эти адреса после остановки нативного сервера.

# 2. Осмотр — ничего не меняет.
./scripts/deploy/pg_migrate_native.sh check
```

Разберите вывод `check` до окна:

- **ПРОВАЛ** — переносить нельзя: нестандартное табличное пространство, расширение, кодировка с
  локалью или значение настройки, которых нет в образе, источник новее 16, непустой том цели, порт
  открыт наружу.
- **Кто подключён.** На время дампа запись в источник должна стоять: `dump` с подключёнными
  клиентами откажет. Чужие системы на этом кластере останавливают их владельцы; клиент, который
  только читает (мониторинг), можно оставить: `NEXUS_PG_ALLOW_CLIENTS=1`. Запись после дампа
  ловит `fence`.
- **Сеть.** Контейнеры ДРУГИХ стеков хоста, ходившие к нативному серверу через
  `host.docker.internal`, на `127.0.0.1` не попадут. Им нужна публикация и на адресе шлюза
  docker-сети: добавьте в override `- "172.17.0.1:5432:5432"`. Доступ с других серверов —
  публикация на LAN-адресе сервера (`- "<IP>:5432:5432"`, те же адреса, что слушал нативный
  сервер); на всех интерфейсах — только с `NEXUS_PG_ALLOW_PUBLIC=1`. `pg_hba` тома пускает по паролю
  (`md5`) только частные сети (10/8, 172.16/12, 192.168/16, fc00::/7); тонкие правила нативного
  сервера по базам и подсетям при необходимости добавьте в `pg_hba.conf` тома после переноса. Клиенты
  на хосте, ходившие через unix-сокет (`psql` без `-h`, cron), сокета больше не найдут — им
  `-h 127.0.0.1`.
- **Настройки.** «перенесётся (ALTER SYSTEM)» — часовой пояс, `DateStyle`, `lc_*` и подобные:
  от них зависит поведение чужих баз (`now()` без пояса, форматы), они переносятся сами. «решите
  сами» — ресурсы (`shared_buffers`, `max_connections`, …): перенесите в `command:` сервиса
  `postgres` локального override, если нужны. «не переносить» — адреса, порты, SSL, пути,
  логирование: это хост. **Память:** шаблон малого сервера (`deploy/docker-compose.override.yml`)
  ставит контейнеру `mem_limit: 256m` и `shared_buffers=64MB` — кластер с чужими базами может в них
  не поместиться; сверьте с потреблением нативного сервера (`ps -o rss= -C postgres | awk '{s+=$1} END {print s/1024 " МБ"}'`).
- **Локали баз.** Нативный кластер на glibc сортирует текст по правилам локали, образ на musl —
  побайтно (заглавные раньше строчных, кириллица после латиницы). Nexus к этому готов; владельцев
  других баз предупредите.
- **Время окна.** `check` печатает, за сколько снят пробный снимок для сверки: в окне он снимается
  трижды (dump, restore, verify) — на больших кластерах это главная часть окна.

**Окно обновления:**

```bash
# 1. Остановить запись: сервисы Nexus (одиночный стек и пары §93) и пишущих клиентов
#    чужих баз (их владельцы; список — в выводе check). Пустой список не должен
#    превратиться в «остановить весь стек» — отсюда проверка.
APP=$(docker compose config --services | grep -E '^(web|receiver|sender|nginx)(-[0-9]+)?$')
[ -n "$APP" ] && docker compose stop $APP

# 2. Дамп кластера и снимок для сверки (отказывает, пока кто-то подключён).
./scripts/deploy/pg_migrate_native.sh dump
#    Путь дампа dump печатает последней строкой («дальше: … restore <файл>»). Рядом лежит
#    <файл>.post.sql — он записан ПОЗЖЕ и тоже подходит под pg_cluster_*.sql, поэтому
#    исключается явно (иначе restore получил бы его вместо дампа).
DUMP=$(ls -t deploy/arc/pg_cluster_*.sql | grep -v '\.post\.sql$' | head -n 1); echo "$DUMP"

# 3. Включить bundled-postgres в конфигурации стека (сам контейнер ещё не запускается):
#    - одиночный стек: из docker-compose.override.yml убрать `postgres: profiles: ["disabled"]`
#      и блоки `depends_on: !override` у web/receiver/sender (ports из подготовки — оставить);
#    - пары §93: убрать deploy/docker-compose.ha.external-pg.override.yml из COMPOSE_FILE в .env
#      (ports из подготовки — перенести в локальный override третьим -f);
#    - при нужде добавить command / mem_limit сервиса postgres (см. выше).
docker compose config postgres | grep -A1 profiles    # ДОЛЖНО быть пусто

# 4. Восстановление в том сервиса: временный контейнер без порта, нативный сервер работает.
#    В конце — вход приложения по паролю, сверка и ограждение.
./scripts/deploy/pg_migrate_native.sh restore "$DUMP"      # «verify: цель совпадает с источником»

# 5. Переключение. Сначала — что после дампа никто не писал, затем нативный сервер выключить,
#    но НЕ удалять: его каталог данных — путь отката.
./scripts/deploy/pg_migrate_native.sh fence "$DUMP"        # «можно останавливать нативный сервер»
sudo systemctl disable --now postgresql
#    Debian/Ubuntu: запретить автозапуск кластера и пакетным скриптам (apt upgrade поднял бы его):
echo manual | sudo tee /etc/postgresql/*/main/start.conf
ss -ltn | grep ':5432 ' || echo "5432 свободен"            # нативный сервер действительно остановлен
#    В .env: PG_HOST=postgres (было host.docker.internal), PG_PORT=5432 — правкой руками.

# 6. Поднять базу и сверить ещё раз — уже на рабочем контейнере.
docker compose up -d postgres
docker compose ps postgres                                   # healthy
docker compose exec postgres postgres --version              # 16.16
./scripts/deploy/pg_migrate_native.sh verify "$DUMP"

# 7. Поднять стек (контейнеры пересоздаются: изменился PG_HOST).
docker compose up -d
#    Пары §93: после ручного up -d реплики получили новые адреса — перечитать апстримы (§5.5).
docker compose exec nginx nginx -s reload      # только для стека с nginx
```

`fence` упал (после дампа писали) или `restore` упал на середине — перенос повторяется с начала:
удалить том (`docker volume rm <проект>_postgres_data`, точное имя скрипт печатает), остановить
писателей, `dump` → `restore`. Нативный сервер к этому моменту ещё работает и ничего не потерял.

**Откат базы** — в окне, до открытия трафика: всё, что успело записаться в контейнер после шага 6,
при откате теряется (обратного переноса 16 → 12 нет).

```bash
docker compose stop postgres
echo auto | sudo tee /etc/postgresql/*/main/start.conf       # Debian/Ubuntu
sudo systemctl enable --now postgresql
#    .env: PG_HOST=host.docker.internal; вернуть в override блоки шага 3 (или external-pg в COMPOSE_FILE)
docker compose up -d
docker compose exec nginx nginx -s reload      # только для стека с nginx
```

После переноса `./scripts/deploy/pg_dump.sh` сам переходит в режим `docker` (§12). Пакеты и
каталог данных нативного PostgreSQL 12 удаляйте не раньше, чем перенесённая база отработает
несколько дней и снят хотя бы один дамп из контейнера. Тогда же удалите и файлы переноса
`deploy/arc/pg_cluster_*` (дамп всех баз с хешами паролей, снимки, логи восстановления) — либо
храните их как резервную копию, с теми же правами 600.

**Не переносится** (`check` показывает или отказывает): репликация, слоты, публикации и подписки;
нестандартные табличные пространства; расширения вне образа (версия расширения в образе может
быть новее — сверка её не сравнивает); базы с запретом подключения (`datallowconn = false`);
тонкие правила `pg_hba`; настройки хоста. `pg_dumpall` снимает каждую базу согласованно, но не все
базы одним снимком — поэтому запись стоит с шага 1, а `dump` и `fence` это проверяют счётчиками
записи в таблицы (DDL без изменения строк они не видят).

**Репетиция на ПК** — [scripts/stand/pg_migrate_rehearsal.sh](scripts/stand/pg_migrate_rehearsal.sh)
(DEVELOPMENT, «Репетиция переноса PostgreSQL»): источник `postgres:12` на glibc с peer-сокетом,
md5-ролями и часовым поясом в конфигурации, цель — сервис корневого compose в отдельном проекте.

---

### 5.5. Развёртывание без простоя: две реплики каждого сервиса (§93)

Профиль, при котором обновление приложения и падение процесса перестают быть простоем: по две
реплики Web, Receiver и Sender за nginx внутри стека. Зависимости (PostgreSQL, Redis, Kafka,
ClickHouse) остаются одиночными — что этим НЕ закрывается, перечислено в конце раздела.

Полный разбор с оценками — [docs/HA_ZERO_DOWNTIME.md](./docs/HA_ZERO_DOWNTIME.md), ТЗ —
[specs/sections/93-ha-replicas.md](./specs/sections/93-ha-replicas.md).

#### 5.5.1. Что меняется в стеке

| Было | Стало |
|------|-------|
| `receiver`, `sender`, `web` — по одному контейнеру | пары `receiver-1`/`receiver-2`, `sender-1`/`sender-2`, `web-1`/`web-2` |
| наружу смотрит `web:8000` (и `receiver:8080` на loopback) | наружу смотрит только `nginx`, на тех же портах 8000 и 8080 |
| обновление — `docker compose up -d --build` | обновление — `./scripts/deploy/rolling.sh` |
| Prometheus скрейпит три таргета | шесть таргетов, обе реплики поимённо |

`config.yml` при переходе **не меняется**: у пары реплик общий сетевой алиас, поэтому
`web.receiver_url: http://receiver:8080` и `receiver.sender_grpc.addr: sender:9190` резолвятся как
прежде — теперь в два адреса.

#### 5.5.2. Первый запуск

```bash
# 1. Профиль подключается вторым -f. Чтобы не повторять его в каждой команде,
#    пропишите в .env:
#      COMPOSE_FILE=docker-compose.yml:deploy/docker-compose.ha.yml
#    Тогда обычные docker compose ps|logs|exec работают как раньше.

# 2. Поднять стек (первый раз — со сборкой всех образов).
docker compose -f docker-compose.yml -f deploy/docker-compose.ha.yml up -d --build

# 3. Проверить, что реплик действительно по две и все healthy.
docker compose -f docker-compose.yml -f deploy/docker-compose.ha.yml ps

# 4. Проверить вход через балансировщик.
curl -s http://localhost:8000/api/version
curl -s http://localhost:8000/nginx-health
```

На сервере 2 ГБ собирайте по одному образу (`docker compose build web-1`, затем `receiver-1`,
`sender-1`) — параллельная сборка трёх Go-образов упирается в память линкера. Скрипт обновления
делает это сам.

#### 5.5.2-a. Переход с одиночного стека на пары реплик (разовая процедура)

Если сейчас работает обычный стек (`web`, `receiver`, `sender` по одному контейнеру, без nginx),
переход выглядит так. **Порт 8000 занимает работающий `web`, а в новой схеме его слушает `nginx`** —
поэтому старые контейнеры обязаны быть остановлены ДО подъёма балансировщика, иначе docker ответит
`port is already allocated` и стек не поднимется наполовину.

Профиль `disabled` в оверлее исключает одиночные сервисы из НОВОГО запуска, но **не останавливает
уже запущенные контейнеры** — это делается вручную.

```bash
cd /opt/nexus && git fetch --tags && git checkout v<версия>

# 1. Сохранить текущие образы под версионным тегом — путь отката (§74.5).
./scripts/deploy/images.sh tag

# 2. Снять дамп PostgreSQL ДО миграций.
./scripts/deploy/pg_dump.sh

# 3. Собрать образы ЗАРАНЕЕ, пока старый стек ещё обслуживает трафик
#    (на сервере 2 ГБ — строго по одному: линкер Go не влезает в память).
docker compose -f docker-compose.yml -f deploy/docker-compose.ha.yml build web-1
docker compose -f docker-compose.yml -f deploy/docker-compose.ha.yml build receiver-1
docker compose -f docker-compose.yml -f deploy/docker-compose.ha.yml build sender-1

# 4. Применить миграции (аддитивные — старый код с новой схемой работает).
docker compose exec web /app/web --migrate-only   # либо как в §4.2

# 5. ОКНО НЕДОСТУПНОСТИ (десятки секунд): гасим одиночные, поднимаем пары + nginx.
#    ВНИМАНИЕ: локальный override подключается ТРЕТЬИМ -f (см. врезку ниже) —
#    при явных -f корневой docker-compose.override.yml НЕ подхватывается.
docker compose stop web receiver sender
docker compose -f docker-compose.yml -f deploy/docker-compose.ha.yml \r
               -f deploy/docker-compose.ha.standalone.override.yml up -d

# 6. Проверить, что наружу отвечает балансировщик, а реплик по две.
curl -s http://localhost:8000/nginx-health          # ok
curl -s http://localhost:8000/api/version
docker compose -f docker-compose.yml -f deploy/docker-compose.ha.yml ps

# 7. Убрать старые контейнеры, чтобы они не поднялись при следующем `up`.
docker compose rm -f web receiver sender

# 8. Закрепить профиль, чтобы обычные docker compose команды знали про оверлей.
echo 'COMPOSE_FILE=docker-compose.yml:deploy/docker-compose.ha.yml' >> .env
```

**Локальный `docker-compose.override.yml` при переходе ЛОМАЕТСЯ — это главная грабля.**

Файл на сервере переопределяет сервисы `web`, `receiver`, `sender`. В HA-схеме таких сервисов нет:
они помечены `profiles: ["disabled"]`, а работают пары `web-1`/`web-2` и так далее. Compose при
этом НЕ ругается — секции применяются к отключённым сервисам, и лимиты памяти, привязки портов,
`depends_on` уходят в никуда молча. Хуже: **при явных `-f` корневой `docker-compose.override.yml`
не подхватывается вовсе** (проверено `docker compose config` — из проекта пропадает ClickHouse
вместе с loopback-привязками), а `COMPOSE_FILE` задаёт список файлов целиком.

Два готовых шаблона под HA лежат рядом с оверлеем — их надо подключать **третьим** `-f`:

| Профиль сервера | Файл | Что чинит |
|---|---|---|
| самодостаточный (ClickHouse в стеке) | `deploy/docker-compose.ha.standalone.override.yml` | возвращает ClickHouse, loopback-порты, `WEB_BIND`/`RECEIVER_BIND` (теперь у nginx), урезает потолки памяти реплик под небольшой сервер, возвращает `sender → clickhouse` |
| внешний PostgreSQL на хосте | `deploy/docker-compose.ha.external-pg.override.yml` | снимает зависимость от bundled-postgres у ВСЕХ шести реплик |

Без второго файла стек с внешним PostgreSQL **не собирается вообще**:

```
service "sender-2" depends on undefined service "postgres": invalid compose project
```

Падает не контейнер, а разбор проекта: `depends_on` реплик приходит из якорей `ha.yml` и требует
`postgres`, отключённого профилем.

```bash
# .env — список файлов целиком, порядок значим (локальный override последним):
COMPOSE_FILE=docker-compose.yml:deploy/docker-compose.ha.yml:deploy/docker-compose.ha.standalone.override.yml
```

**Память — считайте ДО перехода.** Потолки `ha.yml` рассчитаны на сервер, обрабатывающий тела до
300 МиБ (и sync, и async): `sender` 3072 МБ × 2 + `receiver` 3072 МБ × 2 + `web` 192 МБ × 2 =
**12.4 ГиБ только приложения**, плюс инфраструктура (PostgreSQL 320 + Redis 96 + **Kafka 2560** +
Prometheus 192 + ClickHouse 1280 ≈ 4.3 ГиБ), итого ≈ 16.7 ГиБ потолков. Это потолки, а не постоянное потребление
(в простое стек занимает ~1.5 ГБ), но если физической RAM меньше суммы потолков, одновременный
пик на двух репликах убьёт не контейнер, а хост. На машине 4 ГБ это не работает — берите
`ha.standalone.override.yml` с урезанными потолками и учитывайте его цену: крупные тела на такой
машине обработать нечем.

**Единственный простой во всей процедуре — шаг 5.** Всё остальное (сборка, миграции, сохранение
образов) идёт при работающем старом стеке. Дальнейшие обновления простоя уже не требуют — они
делаются `rolling.sh` (§5.5.3).

**Откат к одиночному стеку** — обратная операция того же размера: `docker compose -f
docker-compose.yml -f deploy/docker-compose.ha.yml down`, затем `docker compose up -d` без оверлея
(секции одиночных сервисов в корневом файле не менялись) и `COMPOSE_FILE` из `.env` убрать.

**После перехода проверьте логи Sender на `Message Size Too Large`.** Async-сообщения, принятые
версиями 1.30.0/1.30.1 с лимитом тела 32 МиБ, физически не влезают в топик 16 МиБ при
перекладывании в DLQ или delay-топик. Начиная с 1.31.0 такое сообщение отбрасывается с ERROR
`dropped: message exceeds topic limit` и доставку не блокирует, но сам факт стоит увидеть: до этой
версии оно останавливало партицию целиком.

#### 5.5.3. Обновление

```bash
./scripts/deploy/rolling.sh              # полный цикл
./scripts/deploy/rolling.sh --dry-run    # посмотреть план, ничего не делая
./scripts/deploy/rolling.sh --services web   # обновить только Web
```

Что скрипт делает по шагам и почему в таком порядке — в его шапке и в §93.10. Коротко: сохраняет
образы под версионным тегом (§74.5) **до** сборки, снимает дамп PostgreSQL **до** миграций,
собирает образы **по одному**, применяет миграции, пока старые реплики ещё работают, затем
обновляет реплики по одной (вывод из ротации → пересоздание → ожидание healthy → возврат) и в конце
чистит кэш сборки.

Два гейта: скрипт откажется помечать `down` последнюю живую реплику и откажется обновляться, если
избыточность уже нарушена (тогда выкат = простой; продолжить можно с `--force`).

> **Уборка мусора после выката — только кэш сборки и dangling-слои.** Скрипт выполняет
> `docker builder prune -f --filter until=72h` и `docker image prune -f`. Команду
> `docker image prune -a` использовать **нельзя**: она удаляет образы, на которые не ссылается ни
> один контейнер, — то есть сохранённые на первом шаге `nexus-*:<версия>`, и быстрый откат (§10.1,
> секунды) превратится в пересборку трёх образов под нагрузкой.

#### 5.5.4. Откат

Как в §10.1, но перезапускать надо реплики, а не сервисы: у пары общий образ `nexus-<svc>:latest`,
а имена сервисов другие.

```bash
NEXUS_RESTART_SERVICES="web-1 web-2 receiver-1 receiver-2 sender-1 sender-2"   ./scripts/deploy/images.sh rollback 1.30.0 --apply
```

Без этой переменной скрипт напечатает команду перезапуска несуществующих сервисов. `rolling.sh`
выставляет её сам, вручную она нужна только при откате.

#### 5.5.5. Настройки, которые надо пересчитать на шесть процессов

| Параметр | Одиночная | Две реплики | Почему |
|----------|-----------|-------------|--------|
| `postgres.max_open_conns` | 25 (×3 = 75) | 12–15 | 25 × 6 = 150 против дефолтных `max_connections = 100` у PostgreSQL — сервисы начнут получать «too many connections» |
| `kafka.consumer.instances` | 8 (= партициям) | 4 на реплику | 16 читателей на 8 партиций: половина простаивает вхолостую |
| `sender.workers` | 50 | 25 на реплику | суммарный параллелизм исходящих иначе удваивается — внешние узлы этого не ждут |
| `shutdown.drain_sec` | 5 | 5 | пауза, за которую балансировщик выводит реплику из ротации |
| `shutdown.timeout_sec` | 30 | по самому долгому узлу | потолок доигрывания принятых запросов; при sync-таймаутах до 600 с ставьте больше 30 |

Память: каждая реплика держит тот же предельный запрос, что и одиночный сервис, поэтому потолки
`mem_limit` не делятся, а удваиваются вместе с репликами. При работе с телами до 300 МиБ это
12.4 ГиБ потолков приложения вместо 6.2 — планируйте 24 ГБ RAM либо снижайте лимиты в
`deploy/docker-compose.ha.yml` и ограничивайте поток крупных тел через
`receiver.rate_limit_per_node`. В простое вторая копия каждого сервиса плюс nginx стоят
≈ +130 МБ RSS.

#### 5.5.6. Что этим НЕ закрывается

- **PostgreSQL, Redis, Kafka, ClickHouse** — по одному экземпляру. Их обновление или падение
  остаётся простоем, полным либо частичным (§9.4 ТЗ: без Redis панель отдаёт 503 на авторизованные
  эндпоинты, без Kafka `requestAsync` отвечает 503, а sync продолжает работать).
- **Сам сервер, ядро, Docker daemon, диск.** Один хост — это один хост.
- **Контейнер nginx** — сам единая точка отказа. Смена конфига идёт `nginx -s reload` без разрыва
  соединений, но падение самого контейнера останавливает приём.
- **Долгие синхронные запросы** на выводимой реплике: выкат либо ждёт их до `shutdown.timeout_sec`,
  либо обрывает.
- **Неаддитивные миграции.** Во время выката две версии кода работают на одной схеме, поэтому
  контракт §74.2 из рекомендации становится обязательным: неаддитивная миграция ломает не откат, а
  сам выкат.

#### 5.5.7. Диагностика

```bash
# какие реплики живы
docker compose ps

# кто именно ответил: в консоли «Логи» (§51) появляется колонка с именем реплики,
# в Sentry — тег replica. Поиск по консоли принимает имя реплики как запрос.

# состав ротации балансировщика прямо сейчас
docker compose exec nginx cat /etc/nginx/dyn/web.conf /etc/nginx/dyn/receiver.conf

# вернуть обе реплики в ротацию после оборванного выката
docker compose restart nginx

# ОБЯЗАТЕЛЬНО после ЛЮБОГО ручного пересоздания реплик (docker compose up -d):
# имена в upstream резолвятся в момент reload, а новый контейнер получил другой
# адрес. Без этого балансировщик шлёт на адрес, которого больше нет.
docker compose exec nginx nginx -s reload
```

**Сколько стоит выкат.** Стендовый прогон (§93.10.1): полное обновление всех шести реплик под
нагрузкой 120 rps — 43 198 запросов, из них балансировщик и реплики отработали 43 194 успешно и
ни одной ошибкой; 4 запроса оборвались на закрытии keep-alive при `nginx -s reload`.

Повторный прогон (21.08.2026, 1.31.0) дал РОВНО ТЕ ЖЕ 4 обрыва при 2730 запросах — то есть их
число определяется количеством переключений реплик, а не объёмом трафика. Доля поэтому обманчива
(0.009 % при 120 rps против 0.15 % при 5 rps); правильная формулировка — «единичные обрывы
keep-alive на каждое переключение», и клиенты, не повторяющие POST, могут их увидеть.
Нагрузка без выката на том же стенде даёт ровно ноль ошибок. То есть выкат не приводит к отказу
обслуживания, но клиенты, не повторяющие POST, могут увидеть единичные обрывы соединения.

Алерт `NexusReplicasDegraded` («живых реплик меньше двух») приходит через 3 минуты после того, как
одна из реплик перестала отвечать. Без него сценарий «одна реплика в crash-loop» выглядит снаружи
как «всё работает, но иногда 502».

---

## 5А. Вторая нода Nexus на том же ClickHouse (§70)

**Нода** — самостоятельное развёртывание шины со своими PostgreSQL, Redis и Kafka, которое пишет
логи в **общий** с другими нодами ClickHouse. Действующая нода при этом не меняется: у неё пустой
`instance.id`, её базы остаются `nexus_<slug>`, поведение прежнее.

### 5А.1. Что задать в конфиге новой ноды

```yaml
instance:
  id: kz                # 1..8 символов ^[a-z][a-z0-9]{0,7}$; БД станут nexus_kz_<slug>
  adopt_unowned: false  # аварийный флаг, см. 5А.5
```

или через `.env`: `NEXUS_INSTANCE_ID=kz`.

**Идентификатор неизменяем после первого запуска.** Он фиксируется в PostgreSQL этой ноды
(`instance_identity`), и при расхождении с конфигом сервис не стартует: переименование
идентификатора не переименовывает уже созданные базы ClickHouse.

### 5А.2. Обязательные требования

| Ресурс | Требование | Почему |
|---|---|---|
| PostgreSQL | свой | вся конфигурация ноды, включая имена её БД ClickHouse |
| Redis | **свой сервер**, не другая база того же | pub/sub (`nexus:config:reload`, `nexus:nodes:invalidate`) не изолируется номером базы: перезагрузка настроек одной ноды применилась бы к другой |
| Kafka | свой кластер (либо переопределить ВСЕ имена топиков и `consumer_group`) | имена по умолчанию совпадают, и Sender одной ноды читал бы сообщения другой |
| Prometheus | свой | запросы панели метрик агрегируют без селектора ноды — на общем Prometheus дашборд покажет суммарный трафик обеих |
| ClickHouse | общий (в этом весь смысл) | разведение — суффиксом в именах БД + маркер владения |

Рекомендуется (не обязательно) отдельный пользователь ClickHouse на ноду:

```sql
CREATE USER nexus_kz IDENTIFIED BY '<пароль>';
GRANT ALL ON nexus_kz_%.* TO nexus_kz;
GRANT SELECT ON system.tables  TO nexus_kz;
GRANT SELECT ON system.parts   TO nexus_kz;
GRANT SELECT ON system.columns TO nexus_kz;
GRANT SELECT ON system.databases TO nexus_kz;
GRANT SELECT ON system.data_skipping_indices TO nexus_kz;
```

Это физическая страховка поверх программного гейта: даже при ошибке в конфигурации нода не сможет
изменить чужие базы.

### 5А.3. Что происходит при первом запуске

1. Миграции создают `instance_identity`; первый стартовавший сервис записывает туда `instance.id`.
2. Web переименовывает базу сидированной команды `default` на `nexus_kz_default` — пока нода
   пустая: в её PostgreSQL нет узлов и созданных команд, а базы в ClickHouse она ещё не
   захватывала. Условие проверяется на каждом старте Web, и ClickHouse для этого шага не нужен.
3. Web захватывает свои базы: в каждой создаётся служебная таблица-маркер `__nexus_owner` с кодом
   ноды. Она невидима в разделе «Бесхозные таблицы» и **удалять её нельзя**.
4. Дальше все разрушающие операции (очистка по retention, удаление бесхозных таблиц, ALTER'ы
   синхронизации схемы, переименование и создание таблиц, очистка неудачных доставок) выполняются
   только над базами со своим маркером.

**Если новую ноду запустить с пустым `instance.id`, а в ClickHouse уже есть `nexus_default`,
Web не стартует** (процесс завершается с кодом 1) и сообщит, что нужно задать `instance.id`. Это
защита от сценария, в котором вторая нода начинает писать в базы первой.

Гейт срабатывает только на действительно новой ноде — когда выполняются **оба** условия: нода ещё
ни разу не захватывала базы (`instance_identity.ch_claimed = false`) и в её PostgreSQL нет ни узлов,
ни созданных команд. Поэтому:

- обновление **действующей** ноды до этой версии проходит штатно: она усыновляет свои базы;
- перезапуск новой ноды сразу после развёртывания (узлов ещё нет) тоже проходит: база уже помечена
  её маркером;
- **пустая база без маркера гейт не запускает** (с 1.21.1): такую базу создаёт образ ClickHouse —
  в `deploy/docker-compose.yml` сервису задан `CLICKHOUSE_DB: nexus_default` — или оператор руками,
  и Web её просто усыновляет. В 1.21.0 этот случай валил Web в цикл перезапуска с
  `clickhouse ownership check failed … (verdict=unclaimed)` на **любой чистой** установке через
  compose; обход на 1.21.0 — разово поднять Web с `instance.adopt_unowned: true` либо убрать
  `CLICKHOUSE_DB` из compose-файла. Гейт остаётся строгим к базе, в которой **есть таблицы**.

**Порядок первого запуска сервисов не важен.** В версиях 1.21.0–1.39.x базу `default`
переименовывал только тот старт Web, который сам первым записал идентификатор в PostgreSQL. Если
его опережали Receiver, Sender или собственный оборванный старт (не дождался Redis, стартовал без
ClickHouse, был убит), Web больше не поднимался: `team "default" is already bound to
"nexus_default" on a used database` — на пустой ноде. Теперь право на переименование даёт
состояние ноды, а не то, кто записал идентификатор; нода, застрявшая с этим сообщением на прежней
версии, после обновления поднимается сама — пересоздавать базу PostgreSQL не нужно.

Отказ `… is already bound to "nexus_default": …` на ноде, где **уже есть узлы или команды** либо
которая уже захватила базы под прежним именем, остался и означает другое — смену `instance.id` на
работающей ноде; причина названа в хвосте сообщения, порядок действий — в 5А.5.

Одновременный старт двух реплик Web (§5.5) на новой ноде с идентификатором тоже больше не требует
перезапуска. Раньше вторая реплика могла завершиться с `database already exists on first run of
this instance … (verdict=unknown)`, застав базу, которую первая ещё захватывает; теперь она ждёт
запись маркера (до секунды). То же сообщение с `verdict=unclaimed` либо на ноде **без**
идентификатора означает прежнее: базу с таким именем уже использует другая нода.

### 5А.4. Проверка после запуска

```bash
# 1. Базы разведены
clickhouse-client -q "SHOW DATABASES LIKE 'nexus%'"

# 2. Маркеры владения проставлены
clickhouse-client -q "SELECT * FROM nexus_kz_default.__nexus_owner"

# 3. В интерфейсе новой ноды в шапке виден чип KZ, а в диалоге создания команды
#    предпросмотр имени базы показывает nexus_kz_<slug>.
```

### 5А.5. Аварийные флаги

| Флаг | Что разрешает | Когда нужен |
|---|---|---|
| `--ch-adopt` (или `instance.adopt_unowned: true`) | присвоить существующие базы **без** маркера, включая случай «свежая PostgreSQL + база уже есть» | PostgreSQL пересоздали или восстановили из бэкапа, а ClickHouse остался |
| `--instance-id-force` | однократно переписать сохранённый `instance.id` | осознанная смена кода ноды; **базы в ClickHouse при этом не переименовываются** — это делается вручную |

Чужой маркер не перебивается ни одним флагом: базу с идентификатором другой ноды нода не тронет
никогда.

**Смена `instance.id` на работающей ноде — полная процедура.** Одного `--instance-id-force`
недостаточно: маркер внутри уже созданных баз хранит ПРЕЖНИЙ идентификатор, и после смены нода
увидит собственные базы как чужие и не поднимется. Порядок такой:

```sql
-- 1. Остановить сервисы ноды. Переименовать базы в ClickHouse:
RENAME DATABASE nexus_default TO nexus_kz_default;   -- и так для каждой команды

-- 2. Удалить маркеры владения — их перезапишет нода при следующем старте:
DROP TABLE nexus_kz_default.__nexus_owner;
```

```sql
-- 3. В PostgreSQL ноды поправить имена баз команд:
UPDATE teams SET ch_database = 'nexus_kz_' || slug WHERE ch_database = 'nexus_' || slug;
UPDATE nodes SET clickhouse_table = 'nexus_kz_' || substring(clickhouse_table from 'nexus_(.*)')
WHERE clickhouse_table LIKE 'nexus_%' AND NOT external_table;
```

4. Запустить Web один раз с `--instance-id-force` (и с `--ch-adopt`, если в PostgreSQL ещё нет
   узлов) — нода перезапишет маркеры под новый идентификатор.

Проверьте результат до запуска остальных сервисов: `SELECT * FROM <db>.__nexus_owner` должен
показать новый идентификатор.

> **Важно.** Гейт защищает начиная с версии, в которой появился §70. Вторая нода, поднятая на более
> старой сборке с пустым `instance.id`, по-прежнему затрёт данные первой.

---

## 6. Вариант D — нативные бинари + systemd (без Docker)

Альтернатива для серверов без Docker. Бинари stateless, хранилища — внешние.

```bash
# Сборка под Linux (на любой машине с Go 1.27.4; старее — скачает тулчейн сам):
make build-linux            # → bin/receiver, bin/sender, bin/web

# или поштучно при нехватке памяти линкера:
go build -ldflags="-s -w" -o bin/web ./cmd/web
```

Скопируйте на сервер `bin/*`, каталог `migrations/`, `config/config.yml` (на основе
`config.example.yml`, с реальными адресами или плейсхолдерами из окружения).

Пример unit'а systemd (`/etc/systemd/system/nexus-web.service`):

```ini
[Unit]
Description=Nexus Web Service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=nexus
WorkingDirectory=/opt/nexus
EnvironmentFile=/opt/nexus/.env
ExecStart=/opt/nexus/bin/web --config /opt/nexus/config/config.yml
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
```

Аналогичные unit'ы для `nexus-receiver` и `nexus-sender` (поменяйте `Description` и путь
к бинарю). Затем:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now nexus-web nexus-receiver nexus-sender
```

`migrations/` должен лежать рядом с рабочим каталогом (`WorkingDirectory`), чтобы автомиграция
их нашла. Bootstrap пароля: `/opt/nexus/bin/web --config /opt/nexus/config/config.yml --set-admin-password '...'`.

---

## 7. Переопределение `config.yml` в Docker

Параметры приложения (пулы, таймауты, лимиты) можно менять без пересборки образа — монтированием
своего `config/config.yml` поверх зашитого в образ `/app/config/config.yml`.

**Корневой прод-`docker-compose.yml` (Вариант C, §5) делает это уже из коробки** — у `web`,
`receiver` и `sender` прописан `- ./config/config.yml:/app/config/config.yml:ro`. Достаточно
держать актуальный `config/config.yml` в корне проекта и перезапустить сервисы. Плейсхолдеры
`${VAR}` в смонтированном файле по-прежнему подставляются из `.env`.

Для прочих вариантов установки (`deploy/docker-compose.yml` — Вариант A, `deploy/docker-compose.app.yml`
— Вариант B), где монтирования нет, создайте `deploy/docker-compose.override.yml`:

```yaml
services:
  web:
    volumes:
      - ../config/config.yml:/app/config/config.yml:ro
  receiver:
    volumes:
      - ../config/config.yml:/app/config/config.yml:ro
  sender:
    volumes:
      - ../config/config.yml:/app/config/config.yml:ro
```

Compose автоматически подхватывает `docker-compose.override.yml`, лежащий рядом с базовым файлом,
либо укажите его явно через `-f`.

### 7.1. `web.dev_mode` — тестовая установка (§85.8)

```yaml
web:
  dev_mode: false   # боевая установка (значение по умолчанию)
```

Отличает **стенд** от боевой установки. Сейчас влияет на одно: форма входа подставляет логин
`admin` только при `dev_mode: true`. На бою подсказки нет — страница входа не должна называть имя
существующего привилегированного аккаунта каждому, кто её открыл.

- **Ключ можно не добавлять в боевой `config.yml`:** значение по умолчанию `false`, и отсутствие
  ключа даёт боевое поведение. Это осознанно — `config.yml` выкатывается вручную, и забытый ключ
  обязан ошибаться в безопасную сторону.
- **Не путать с `web.allow_version_override` (§34.3).** Тот — разрешение на конкретную настройку,
  а не маркер среды. Ключи намеренно разные: связав их, мы получили бы, что выключенный на стенде
  override версии молча уносит подсказку логина, а включённый на боевой установке возвращает
  `admin` на страницу входа.
- Значение видно в публичном `GET /api/version` (`dev_mode`). Отдавать наружу `false` безопасно;
  `true` бывает только на стенде.

### 7.2. `web.replay_period_rate_limit_per_user_per_min` — темп массового повтора (§85.9)

```yaml
web:
  replay_period_rate_limit_per_user_per_min: 60   # батчей в минуту на пользователя (значение по умолчанию)
```

Лимит **батчей** операции «Отправить повторно из логов» (§85). Счёт отдельный от одиночного
`replay_rate_limit_per_user_per_min` (10/мин) намеренно: цикл батчей крутит браузер, и общий лимит
остановил бы прогон после десятого батча. Ключ можно не задавать — дефолт 60.

### 7.3. `web.logs_export` — выгрузка журнала узла в Excel (§115.6)

```yaml
web:
  logs_export:
    max_rows: ${LOGS_EXPORT_MAX_ROWS:50000}        # записей в файле (1..1048575)
    max_bytes: ${LOGS_EXPORT_MAX_BYTES:104857600}  # бюджет текста ячеек, байт (1 МиБ..1 ГиБ)
    max_body_chars: 32767                          # символов тела в ячейке (1..32767)
    max_concurrent: 2                              # одновременных выгрузок на реплику Web (1..32)
    rate_limit_per_user_per_min: 5                 # запусков на пользователя в минуту (1..600)
    query_timeout_sec: 60                          # таймаут шага в ClickHouse: отбор записей, порция строк (1..300)
```

Кнопка «Выгрузить» на вкладке «Логи» узла (все роли, только браузерная сессия). Секцию можно не
задавать — дефолты те же. «Сколько выгружать» (`max_rows`, `max_bytes`) на бою меняется через
`.env` (`LOGS_EXPORT_MAX_ROWS`, `LOGS_EXPORT_MAX_BYTES`), затем `docker compose up -d web`
(`restart` `.env` не перечитывает). Остальные ключи — правкой `config.yml`.

- **Чем грозит увеличение.** `max_rows`/`max_bytes` — файл собирается в памяти браузера
  пользователя; память Web держит один батч (≤ 50 записей с телами), а не файл. `max_concurrent`
  умножается на число реплик Web: при двух репликах одновременно идёт до 4 выгрузок, каждая —
  последовательные запросы к ClickHouse. Занятая реплика отвечает 503 + `Retry-After`, и nginx
  (`proxy_next_upstream http_503`) повторяет GET на соседней. Отказ или таймаут ClickHouse до
  начала файла — 500, его nginx НЕ повторяет: ClickHouse у реплик общий, повтор только удвоил бы
  тяжёлый запрос.
- **`query_timeout_sec` держите заметно меньше `proxy_read_timeout` nginx (600 с).** Пока идёт
  запрос, клиенту ничего не пишется; запрос, переживший nginx, оборвёт ответ, и вместо статуса
  «НЕПОЛНАЯ» на листе «Параметры» пользователь получит ошибку сети.
- **Тела не маскируются** (§95.8): выгрузка отдаёт их так же, как раскрытие записи в журнале.
  Каждая выгрузка пишется в аудит действием `node.logs_export` (фильтры, число строк и байт, исход).
- Лимит частоты при недоступном Redis не действует (fail-open, как у повтора).

---

## 8. Миграции схемы

Миграции PostgreSQL — в каталоге [migrations/](./migrations/) (`NNNN_*.up.sql` / `.down.sql`,
инструмент — `golang-migrate`). Применение защищено advisory-lock'ом, поэтому одновременный
старт нескольких сервисов безопасен.

- **Автоматически на старте** применяют `web` и `receiver` (`sender` — нет). Во всех
  Docker-вариантах (§3, §4, §5) отдельный шаг миграций не нужен.
- **Схема новее сервиса — не ошибка старта (§74.3).** Если версия в `schema_migrations` больше
  максимальной версии в каталоге миграций образа (обычный случай после отката кода), сервис
  **стартует**, миграции не применяются, а состояние объявляется: запись уровня `error` в логе
  старта (`postgres schema is newer than this build`, уходит в Sentry), метрики
  `nexus_pg_schema_version` / `nexus_pg_schema_ahead` и алерт `NexusSchemaAheadOfBinary` при
  удержании дольше 15 минут. Так и задумано: схема проекта обратно совместима по контракту §74.2,
  и откат кода не должен требовать остановки трафика ради отката схемы. Порядок доведения отката
  до конца — §10.
- **Оборванная миграция (`dirty`) старт прекращает.** В логе — `Dirty database version N`.
  Состояние схемы в этот момент неизвестно, поэтому ни `up`, ни `down` не работают: посмотрите,
  что успела сделать упавшая миграция, доведите схему руками до состояния «до» или «после» и
  объявите соответствующую версию флагом `--migrate-force <N>` (§74.4, SQL он не выполняет).
- **§22:** миграция `0010_node_logging_controls` добавляет в `nodes` колонки `logging_enabled`
  (DEFAULT true), `max_body_size_enabled` (DEFAULT false), `max_body_size` (DEFAULT 0). Применяется
  тем же автомиграционным путём; для существующих узлов логирование остаётся включённым, лимита
  тела нет (поведение не меняется).
- **§23:** миграция `0011_host_allowlist` добавляет каталог разрешённых хостов (`host_allowlist`),
  связь `node_allowed_hosts` (M2M) и trigger денормализации `usage_count`. Существующее поле
  `nodes.url_allowed_hosts TEXT[]` сохраняется как денормализованный снимок — Receiver не трогается,
  поведение существующих узлов не меняется. Каталог изначально пуст.
- **§24:** миграция `0012_headers_catalog` добавляет справочник HTTP-заголовков (`headers_catalog`,
  UNIQUE по `lower(name)`). Привязка к узлу остаётся в `nodes.forward_headers TEXT[]` — Receiver не
  трогается; usage_count считается on-read. Каталог изначально пуст.
- **§26:** миграция `0013_user_role_manager` расширяет CHECK-constraint `users_role_check` до
  `('admin','manager','viewer')` — добавляет роль `manager`. Новых колонок/таблиц нет, существующие
  пользователи не затрагиваются. Откат (`down`) переводит существующих менеджеров в `viewer` перед
  возвратом старого constraint.
- **§27:** миграция `0014_rmq_async_node` добавляет метод `RabbitMQAsync` в справочник `methods` и
  nullable-колонки `rmq_*`/`pull_*` в `nodes` + constraint `chk_rmq_fields`. Для request/requestAsync
  колонки NULL — поведение не меняется. Откат (`down`) сперва удаляет узлы `RabbitMQAsync`, затем
  колонки и значение метода. **Зависимость:** появился клиент `github.com/rabbitmq/amqp091-go`
  (vendored в go.mod) — внешний RabbitMQ-брокер Nexus НЕ поднимает, он только подключается к уже
  существующей очереди, указанной в узле. **Конфиг:** новая секция `receiver.puller`
  (`disabled` — по умолчанию false, `reconcile_sec` — 15) — Puller-воркеры живут в Receiver; при
  отсутствии узлов RabbitMQAsync это no-op. Health-снимки воркеров пишутся в Redis-hash `rmq:health`
  (Web читает для UI) — дополнительной инфраструктуры не требуют.
- **§36 — авто-репроцессор DLQ.** Миграции `0017_node_dlq_ttl` и `0018_node_dlq_retry_delay` добавляют в
  `nodes` колонки `dlq_ttl_seconds` (`NOT NULL DEFAULT 86400` = 24 ч) и `dlq_retry_delay_seconds`
  (`NOT NULL DEFAULT 300` = 5 мин). Аддитивные: `NOT NULL DEFAULT` атомарно заполняет существующие узлы
  дефолтами — отдельный backfill не нужен, поведение существующих узлов не меняется. Откат (`down`) просто
  удаляет колонки. **Новый конфиг:** опциональная секция `sender.reprocessor` (`disabled` false→включён,
  `interval_sec` 300, `max_scan` 1000) — есть дефолты, при отсутствии секции репроцессор работает с ними.
  Отдельной инфраструктуры/ENV не требует: sweeper читает существующий `nexus.async.dlq` отдельной
  consumer-группой `<consumer_group>-dlq-reprocess`.
- **§39 — path-passthrough + лог-колонки.** Миграция `0019_node_path_passthrough` добавляет в `nodes`
  колонку `path_passthrough` (`BOOLEAN NOT NULL DEFAULT false`) — аддитивно, поведение существующих узлов
  не меняется (passthrough по умолчанию выключен), откат удаляет колонку. **ClickHouse:** в лог-таблицы
  узлов добавляется колонка `http_method` — на старте `web` и `receiver` автоматически выполняется
  идемпотентный `ALTER TABLE … ADD COLUMN IF NOT EXISTS http_method String DEFAULT '' AFTER type`
  (`EnsureHTTPMethodColumn`, по образцу §37 `node_id`); отдельного шага не требуется, новые таблицы
  получают колонку из шаблона. Колонка `method` существующих таблиц переосмыслена (теперь подпуть
  passthrough вместо HTTP-глагола) **без миграции данных** — старые записи остаются как есть, новый
  трафик пишет по новой семантике (глагол ушёл в `http_method`). Новой ENV/инфраструктуры нет.
- **§42.10 — истинные размеры тел в логах.** Postgres-миграций нет. **ClickHouse:** в лог-таблицы
  узлов добавляются колонки `request_size Int64 DEFAULT 0` и `response_size Int64 DEFAULT 0` — на
  старте `web` и `sender` автоматически выполняется идемпотентный `ALTER … ADD COLUMN IF NOT EXISTS`
  (`EnsureBodySizeColumns`, по образцу §37/§39), затем **разовый backfill исторических строк**
  (`BackfillBodySizes`): мутации `ALTER … UPDATE size = length(col)` заполняют размеры байтовой
  длиной сохранённой (возможно усечённой) копии тела. Мутации асинхронные и идемпотентные;
  guard-`count()` пропускает уже заполненные таблицы, так что повторные старты мутаций не плодят;
  след миграции — Info-лог `backfill body sizes: scheduling mutations` с числом строк. **Порядок
  деплоя не важен:** старый Sender пишет явным списком колонок (новые получают DEFAULT 0, затем
  их добьёт backfill при следующем старте нового бинаря); новый Sender/Web сами выполняют Ensure до
  первых INSERT/SELECT; записи из Kafka `nexus.logs.retry`, созданные старым бинарём, десериализуются
  с нулевыми размерами. Отдельного шага/ENV/инфраструктуры не требуется.

  > **Исправлено в 1.13.2 (было в 1.12.0–1.13.1).** Утверждение «новый Web сам выполняет Ensure»
  > до 1.13.2 было верно **только для команды `default`**: Web собирал список таблиц с фильтром
  > `List(TeamID: defaultTeamID)` и БД остальных команд (`nexus_<slug>.*`) не альтерил вовсе. На
  > мультикомандной установке таблицы не-default команд мигрировал только Sender, поэтому чтение
  > логов таких узлов падало с CH `code 47 Unknown expression identifier request_size` в окне
  > «новый Web уже поднят, новый Sender ещё нет» (боевой инцидент, Sentry 158619). С 1.13.2 Web
  > берёт таблицы через беcфильтровый `ListClickHouseTables` — симметрично Sender'у, порядок
  > деплоя действительно не важен. Если разворачиваете 1.12.0–1.13.1 на несколько команд —
  > убедитесь, что Sender рестартовал после Web.
- **§67 — client_host (reverse-DNS имя клиента) в логах.** Postgres-миграций нет. **ClickHouse:**
  в лог-таблицы узлов добавляется колонка `client_host String DEFAULT ''` **AFTER IP** — на старте
  `web` и `sender` автоматически выполняется идемпотентный `ALTER … ADD COLUMN IF NOT EXISTS`
  (`EnsureClientHostColumn`, по образцу §39 `http_method`); новые таблицы получают колонку из
  шаблона. **Порядок деплоя не важен** (Ensure в обоих сервисах). Новая секция конфига
  `sender.rdns` (`disabled`/`timeout_ms`/`cache_ttl_sec`/`negative_ttl_sec`, включена по
  умолчанию, см. [config/config.example.yml](config/config.example.yml)); кеш живёт в
  существующем Redis (`nexus:rdns:*`), новой инфраструктуры нет. Резолв требует **PTR-записей в
  корпоративном DNS** для клиентских подсетей и работающего DNS из контейнера Sender'а
  (проверка: `docker exec <sender> getent hosts 192.168.86.246`) — иначе колонка молча остаётся
  пустой (fail-open, это штатно).

  > **⚠ Внешние (ручные) таблицы §64 Nexus НЕ альтерит** — их владельцы выполняют вручную
  > (SQL включается в описание релиза, см. правило в §9.5-A):
  >
  > ```sql
  > ALTER TABLE <db>.<table> ADD COLUMN IF NOT EXISTS client_host String DEFAULT '' AFTER IP
  > ```
  >
  > До ALTER: чтение логов такого узла падает, новые записи буферизуются в `nexus.logs.retry`
  > (§38) и доигрываются после ALTER (потери нет); `POST /api/ch-tables/verify` показывает
  > `Missing: client_host`.
- **§106 — имя клиента без PTR: NetBIOS-этап резолва.** Миграций (PG и CH) нет. Новый блок
  конфига `sender.rdns.netbios` (`enabled`/`port`/`timeout_ms`/`suffix`, **выключен по
  умолчанию**, см. [config/config.example.yml](config/config.example.yml)). Включается
  переменными `.env`, а **не правкой `config/config.yml`**: файл отслеживается git и приезжает с
  тегом, локальная правка на сервере дала бы версию `-dirty` и конфликт при checkout следующего
  тега.

  ```bash
  # .env
  RDNS_NETBIOS_ENABLED=true
  RDNS_NETBIOS_SUFFIX=vz78.vozovoz.ru
  ```

  Блок общий для Sender'а и Receiver'а (журнал отказов §94) и **не перечитывается на лету**.
  После правки `.env` контейнеры нужно пересоздать — `restart` `.env` не перечитывает:
  `docker compose up -d sender receiver`, на HA-оверлее §93 по одной реплике:
  `docker compose up -d sender-1`, затем `sender-2`, `receiver-1`, `receiver-2`. Когда PTR для клиента из частной сети (RFC 1918) пуст,
  резолвер спрашивает NetBIOS Node Status (UDP/137) и дописывает к короткому имени `suffix` (на
  бою `vz78.vozovoz.ru`). Публичные адреса этапом не опрашиваются: UDP/137 наружу из шины не
  уходит.

  Инфраструктура: UDP/137 из контейнеров `sender` **и** `receiver` до клиентских подсетей; на
  клиентских Windows-хостах — NetBIOS over TCP/IP и входящее правило «NB-Name-In» с областью,
  включающей адрес сервера шины. Проба до включения (на HA-оверлее сервис — `sender-1`):

  ```sh
  docker run --rm --network container:$(docker compose ps -q sender) alpine:3.20 sh -c \
    'apk add -q --no-cache samba-client && for ip in 192.168.2.5 192.168.6.167; do nmblookup -A $ip; done'
  ```

  Таблица имён (`SRV-D-SQLDEV-HQ <00> - B <ACTIVE>`) — этап для этого хоста сработает;
  `No reply from …` — хост серверу шины не отвечает (область правила NB-Name-In на хосте или ACL
  между VLAN), имя для него даст только PTR. Проба на бою 2026-09-22: ответил только
  192.168.6.167. Наблюдение после включения — Info `rdns: netbios stage enabled` на старте и
  Debug `rdns: resolved … source=netbios` в консоли «Логи» (§51).

  Дозаполнение пустых `client_host` в уже записанных логах — задача Sender'а по расписанию из
  «Настройки → Общие» (поле «Расписание дозаполнения имён клиентов», стандартный cron по времени
  контейнера Sender'а). Не задано — раз в час, в начале часа; пустое поле — задача выключена.
  Изменение применяется **без рестарта** на всех репликах. Задаче нужны Redis (лок
  `sender-client-host-backfill` между репликами и доставка расписания) и включённый
  `sender.rdns`. За цикл на таблицу ставится не больше одной асинхронной мутации
  `ALTER TABLE … UPDATE client_host = transform(…)`, только для IP с найденным именем;
  непустые имена не трогаются, внешние таблицы §64 не обрабатываются. Пока прошлая мутация на
  таблице не завершена, новая не ставится (Info `previous mutation still running`). Каждый цикл
  читает колонки `IP`, `client_host` и `date_create` управляемых таблиц целиком — на очень больших
  таблицах интервал разумно увеличить.

  **Первый прогон — волна мутаций.** У строк, записанных до §67 (до v1.18.0), `client_host` пуст у
  всех IP, поэтому первый цикл после обновления ставит мутации по всем старым партициям всех
  управляемых таблиц. На больших таблицах первый прогон стоит назначить на ночь: сразу после
  обновления, до начала следующего часа, ввести в поле расписания, например, `0 3 * * *`, а после
  первой ночи вернуть `0 * * * *`. Время — контейнера Sender'а: без `TZ` в `.env` это UTC, и
  `0 3 * * *` сработает в 06:00 МСК (проверить — `docker compose exec sender date`). Заранее, до
  обновления, это не сделать: в интерфейсе прежней версии поля нет, а прежний Web сохраняет
  настройки целиком по своей структуре и неизвестный ключ отбрасывает. Поэтому обновление не
  стоит начинать в последние минуты часа: Sender стартует уже со взведённым расписанием по
  умолчанию, и цикл в начале часа запустится раньше, чем поле успеют поменять. Если Sender
  стартует, не прочитав настройки (сбой PostgreSQL), задача остаётся выключенной и повторяет
  чтение в фоне, а не включается расписанием по умолчанию.

  Имя пишется во все строки IP за весь срок хранения: адрес из DHCP-пула рабочих станций получит
  в истории имя нынешнего владельца, и это не исправляется следующими циклами (ТЗ §106.7).

  Наблюдение — Info `client_host backfill armed cron=…` (или `client_host backfill disabled`) на
  старте и после правки расписания, `client_host backfill: mutation scheduled` в логе Sender'а, в
  ClickHouse `SELECT * FROM system.mutations WHERE is_done = 0`. Аварийно — очистить поле
  расписания в UI: без рестарта гаснет расписание и прерывается идущий цикл (Info
  `running cycle cancelled`). Уже поставленные мутации ClickHouse на этом не останавливаются —
  их снимает `KILL MUTATION WHERE mutation_id = '…'`.
- **§55 — dry-run с реальным вызовом target.** Миграций (PG и CH) нет. Появляется **новая
  зависимость `Web → Sender` по gRPC** и новая секция конфига `web.sender_grpc` (по образцу
  `receiver.sender_grpc`, см. [config/config.example.yml](config/config.example.yml)):

  ```yaml
  web:
    sender_grpc:
      addr: sender:9190   # пусто/не задано → реальный режим dry-run выключен
      pool_size: 2
      timeout_ms: 30000   # НЕ применяется (мёртвый параметр, оставлен для совместимости формата):
                          # дедлайн gRPC-вызову не ставится, потолок задаёт per-node timeout_ms узла
  ```

  Секция **опциональна**: `addr` намеренно **без дефолта** — если её не добавить, поведение не
  меняется (mock-режим работает как раньше, шаг «Response» реального режима вернёт `skipped` с
  внятной причиной). Web не падает, если Sender недоступен: ошибка создания клиента логируется как
  `warn`, а не эскалируется — инструмент отладки не должен ронять сервис. В Docker-варианте адрес
  резолвится по имени сервиса (`sender:9190`), в варианте D (нативные бинари) — `127.0.0.1:9190`.
  Порт 9190 у Sender уже слушается для Receiver'а, открывать новый не нужно — но Web должен иметь до
  него сетевой доступ (в варианте B/C проверьте firewall/сеть между контейнерами).

  > **Порядок деплоя важен: сначала `sender`, потом `web`.** Web просит Sender выполнить тестовый
  > вызов с флагом `dry_run=true` — по нему Sender гасит побочку: запись в ClickHouse, метрики §6,
  > статус узла (§41/§46/§52) и **circuit breaker** (§9.5/§50.4). **Старый Sender новое поле
  > проигнорирует**, и тестовый запрос будет учтён как боевой: неудачный тест покрасит живой узел в
  > Down и может **открыть его breaker → 503 реальному трафику**. Поэтому в окне «новый Web + старый
  > Sender» реальным режимом dry-run пользоваться нельзя. Обратный порядок (новый Sender + старый
  > Web) безопасен: старый Web поле не шлёт, Sender ведёт себя как раньше.

- **§40 — HTTP-метод «Любой» (ANY).** Миграция `0020_node_method_any` пересоздаёт CHECK-констрейнты
  `nodes_incoming_method_check`/`nodes_outgoing_method_check` с добавлением значения `'ANY'` (аддитивно;
  применяется автоматически на старте, дефолт колонок — POST). Откат (`down`) вернёт CHECK без `'ANY'` —
  упадёт, если остались узлы со значением `ANY` (привести к конкретному методу до отката). Новой
  ENV/инфраструктуры нет.
- **§41 — универсальная динамическая авторизация + каталог полей запроса.** Две миграции (применяются
  автоматически на старте): `0021_incoming_auth_dynamic` добавляет в `nodes` колонки
  `incoming_auth_dynamic_source` (CHECK `header|query`, дефолт `header`) и `incoming_auth_dynamic_field`
  (дефолт `Authorization`) — существующие узлы ведут себя как раньше; **плюс data-fix**: пинит
  существующие `basic_from_request` на `header`/`Authorization` (обязательно — иначе после выката
  source/field-aware код читал бы query `token` вместо заголовка `Authorization` и сломал бы проброс).
  `0022_request_fields_catalog` создаёт справочник `request_fields_catalog`. Новой ENV/инфраструктуры
  нет; метрика `nexus_node_last_request_error{node}` (Sender) появляется автоматически. Откат (`down`)
  удаляет колонки/таблицу (для `0021` basic_from_request-узлы остаются на `header`/`Authorization` —
  безопасно).
- **§49 — избранные команды.** Миграция `0023_user_team_favorites` создаёт таблицу
  `user_team_favorites(user_id, team_id, position)` с составным FK на `user_teams` ON DELETE CASCADE
  (применяется автоматически на старте; чисто аддитивная, существующие данные не трогает). Новой
  ENV/инфраструктуры нет. Откат (`down`) удаляет таблицу — теряется только персональное избранное.
- **Таймаут узла до 600с.** Миграция `0024_nodes_timeout_600s` пересоздаёт CHECK
  `nodes_timeout_range` (максимум `timeout_ms` 300000 → 600000 мс; применяется автоматически на
  старте, данные не трогает). Откат (`down`) ужимает значения >300000 до 300000 — при откате
  завышенные таймауты узлов теряются. **Важно при деплое:** проверить боевой
  `receiver.write_timeout_ms` — он должен превышать максимальный `timeout_ms` узла (рекомендуется
  610000), иначе долгие sync-запросы будут рваться самим Receiver'ом (клиент получит 502 от
  Web-прокси). `sender.http_client.timeout_ms` больше не капает per-node таймаут — это только
  fallback для запросов без него.
- **§66 — отображаемое имя пользователя.** Миграция `0028_user_name` (применяется автоматически на
  старте) добавляет в `users` колонку `name` (`VARCHAR(255) NOT NULL DEFAULT ''`) и **разово
  проставляет `name = login`** существующим пользователям — администратор потом правит имена руками
  (Settings → Users). UI везде показывает имя вместо логина; снапшоты автора (`nodes.created_by/
  updated_by`, `user_audit.user_login`) с этого релиза пишутся именем — старые записи остаются с
  логином (он равен имени на момент миграции). Живые Redis-сессии, созданные до выката, поля `name`
  не несут — до следующего входа подписи фолбэчат на логин (это норма, не баг). `POST/PUT /api/users`
  теперь требуют поле `name` — внешним интеграциям, дергающим эти эндпоинты, нужно его добавить.
  Откат (`down`) удаляет колонку. Порядок деплоя обычный (Web).
- **§64 — ручная (внешняя) таблица логов.** Миграция `0027_node_external_table` (применяется
  автоматически на старте) добавляет в `nodes` колонку `external_table` (`BOOLEAN NOT NULL DEFAULT
  false`) **и разово проставляет дефолтный CH-шаблон узлам с пустым `clickhouse_template_id` и
  непустым `clickhouse_table`**. Второе — не косметика: до §64 такие узлы обслуживались как обычные
  (провижининг, стартовые ALTER'ы, retention через `DROP PARTITION`), и без этого UPDATE их
  housekeeping молча прекратился бы, а таблицы росли бы бесконечно. Если дефолтного шаблона в
  `ch_templates` нет, UPDATE не выполняется и узлы сохраняют прежнее поведение. **Откат (`down`)
  удаляет только колонку** — проставленные шаблоны остаются (какие узлы были `NULL` до миграции,
  восстановить нельзя; сам шаблон безвреден — он фиксирует ровно то поведение, что было).
  Новый конфиг-ключ `web.node_default_max_body_size` (дефолт 50000) — значение «Макс. размер тела»,
  которое форма подставляет при СОЗДАНИИ узла; на существующие узлы и на API не влияет. Добавить в
  боевой `config/config.yml` (файл переносится вручную); без ключа применяется дефолт из кода.
  Порядок деплоя обычный (Web + Sender — оба читают список таблиц для стартовых ALTER'ов).
- **§63 — автор изменения узла.** Миграция `0026_node_author` добавляет в `nodes` колонки
  `created_by`/`updated_by` (`VARCHAR(255) NOT NULL DEFAULT ''`; применяется автоматически на старте,
  чисто аддитивная, существующие данные не трогает). Новой ENV/инфраструктуры нет. У узлов, созданных
  до выката, колонки пусты (в UI «Автор: —») — заполнятся при следующем сохранении/смене статуса.
  Откат (`down`) удаляет колонки. Порядок деплоя обычный (Web).
- **§71 — персональные предпочтения (дефолтный период рабочего стола per-team).** Миграция
  `0031_user_preferences` создаёт таблицу `user_preferences(user_id, team_id, key, value, updated_at)`
  с FK на `users(id)` и на `user_teams(user_id, team_id)` (оба `ON DELETE CASCADE`); применяется
  автоматически на старте, чисто аддитивная, существующие данные не трогает.
  Совместима с **PostgreSQL 12** (минимальная поддерживаемая версия до 1.42.0; с 1.42.0 —
  16, §116): уникальность «одна запись на пользователя, команду и ключ» обеспечена индексом по
  выражению `COALESCE(team_id, …)`, а не `UNIQUE NULLS NOT DISTINCT` из PostgreSQL 15.
  Новых ENV и конфиг-ключей нет; новые эндпоинты `GET/PUT /api/me/prefs` отдаёт Web Service
  (session-only), отдельного шага деплоя не требуют.
  **Что происходит с прежней настройкой:** дефолтный период жил в `localStorage` браузера
  (`nexus.overview.period`, один на браузерный профиль). При первом заходе после обновления SPA
  переносит его в глобальный преф пользователя и удаляет из браузера; у кого его не было — стартуют
  с 24ч. Действий оператора не требуется.
  **Откат (`down`) удаляет таблицу** — сохранённые дефолты периодов теряются безвозвратно
  (некритично: восстанавливаются кликом по кнопке «По умолчанию»). Порядок деплоя обычный (Web).
- **§81 — защита узла (circuit breaker): настраиваемая политика и ручной сброс.** Миграция
  `0033_node_circuit_breaker` добавляет две nullable-колонки
  (`circuit_breaker_threshold`, `circuit_breaker_cooldown_sec`); `NULL` = «брать глобальное
  значение», то есть поведение узлов после обновления не меняется. Чисто аддитивная, совместима с
  **PostgreSQL 12**.

  **Порядок выката строгий: Receiver → Sender → Web.** Причина не в совместимости протокола, а в
  миграциях: **Sender не применяет их автоматически при старте** — `AutoMigrate` вызывают только
  `receiver` и `web` (флаг `--migrate-up` есть у всех бинарей, но это отдельный ручной шаг). Новый Sender читает узел из PostgreSQL на каждое async-сообщение и запрашивает
  колонки 0033; если выкатить его до того, как миграция применена, каждое чтение узла упадёт с
  `column "circuit_breaker_threshold" does not exist`, сообщение уйдёт в повтор на месте, и
  **вся async-доставка встанет** до обновления Receiver'а. Поэтому первым идёт Receiver: он
  применяет миграцию на старте, до обслуживания трафика.

  Совместимость протокола обратный порядок не нарушает: политика узла едет к синхронному пути в
  gRPC-запросе (новые поля `circuit_breaker_threshold` / `circuit_breaker_cooldown_sec` в
  `SendRequest`), и старый Sender их просто игнорирует, работая по глобальной политике. То есть в
  промежутке между обновлением Receiver'а и Sender'а per-node переопределение на sync-узлах ещё не
  действует — это безопасная деградация.

  Если применяете миграции отдельным шагом (`nexus-web --migrate-up` или ручной прогон), порядок
  сервисов после этого произвольный.

  **Два новых конфиг-ключа секции `sender`** — добавьте их в боевой `config.yml`, иначе параметры
  молча останутся на дефолтах (они же — прежние захардкоженные значения, поведение не изменится):
  ```yaml
  sender:
    circuit_breaker:
      threshold: 5        # отказов подряд до приостановки доставки к узлу
      cooldown_sec: 30    # пауза до одного пробного запроса
  ```
  Переопределение на узле — в его карточке, блок «Таймауты и повторы»; пустое поле означает «как в
  конфигурации».

  **Что изменится в журнале.** Причины `Post "…": context canceled` и `… context deadline exceeded`
  заменяются стабильными маркерами `client_canceled: …` и `upstream_timeout: …` — прежний текст
  содержал полный адрес узла (у динамического URL — собранный из входящего запроса). Историю это не
  трогает: старые записи остаются как есть. Если у вас есть внешние дашборды или алерты, ищущие
  подстроку `context canceled` в колонке `reason`, обновите их на `client_canceled`.

  **Что изменится в поведении.** Обрыв соединения ВЫЗЫВАЮЩЕЙ стороной больше не считается отказом
  приёмника и не открывает защиту узла. Если у вас был узел, чью защиту открывали нетерпеливые
  клиенты, после обновления он начнёт доставлять — убедитесь, что приёмник к этому готов.

- **§89 — внешняя ссылка команды и локальные шрифты.** Миграция
  `0037_team_external_url` добавляет колонку `teams.external_url` (`VARCHAR(2048) NOT NULL
  DEFAULT ''`). Аддитивная (§74.2), совместима с **PostgreSQL 12**, данные справочные —
  маршрутизация от них не зависит.

  **Порядок выката: миграция → Web.** Receiver и Sender колонку не читают. Если выкатить Web
  до миграции, страница команд и `/api/me/teams` вернут 500 (в `SELECT` появилась новая
  колонка), поэтому порядок обязателен.

  **Откат — 1 миграция, с потерей заданных ссылок.** `down` удаляет колонку; восстановить
  ссылки можно только руками. Откат ТОЛЬКО кода безопасен: старый Web о колонке не знает.

  **Шрифты панели больше не грузятся из интернета** и встроены в бинарь. Отдельных действий
  при выкате не требуется, но два следствия стоит знать: панель теперь одинаково выглядит в
  изолированном контуре (раньше молча деградировала на системный стек), а CSP не разрешает
  внешние источники вовсе — если вы добавляли свои ресурсы с чужих доменов, они перестанут
  загружаться. У `/assets/*` появился `Cache-Control: immutable`: имена файлов хешированы,
  поэтому обновление доезжает без сброса кеша, но собственный reverse-proxy, если он
  переписывает заголовки кеша, лучше проверить.

- **§88 — почта (SMTP) и восстановление пароля.** Миграция `0036_one_time_tokens` создаёт
  таблицу одноразовых ссылок (`one_time_tokens`) и добавляет индекс `users_email_lower_idx` по
  `lower(email)` для резолва пользователя при восстановлении. Миграция **аддитивная** (§74.2),
  синтаксис совместим с **PostgreSQL 12** (UUID генерируется `uuid_generate_v4()` из уже
  включённого `uuid-ossp`, а не `gen_random_uuid()` — та встроена только с PG 13).

  **Порядок выката: миграция → Web.** Receiver и Sender почту не отправляют и обновления не
  требуют. Если выкатить Web до миграции, восстановление пароля будет отвечать ошибкой, а
  остальной интерфейс продолжит работать.

  **Настройки почты миграции не требуют** — они лежат в `app_settings.value` (JSONB), как
  Telegram и Sentry, и задаются администратором в `Настройки → Почта` без перезапуска. В
  `config.yml` от §88 появляется единственный ключ:

  ```yaml
  web:
    password_reset_rate_limit_per_min: 5   # -1 = выключить
  ```

  Он ограничивает три независимых счётчика: по IP запрашивающего, по введённой строке
  (независимо от того, существует такой пользователь или нет) и по IP при подтверждении.
  Ключ имеет дефолт в коде, поэтому его отсутствие в файле старт не ломает — но на боевой
  сервер `config.yml` кладётся вручную, и добавить строку туда нужно.

  **Обязательное условие работы восстановления:** заданный публичный адрес приложения
  (`Настройки → Общие`). Без него ссылка в письме соберётся без хоста; интерфейс в этом случае
  не показывает ссылку «Забыли пароль?» на форме входа и предупреждает об этом на экране почты.

  **Откат — 1 миграция, с потерей выданных ссылок.** `down` удаляет таблицу целиком: все
  неиспользованные ссылки восстановления перестают действовать, пользователи запрашивают письмо
  заново. Практического вреда нет — ссылки короткоживущие (по умолчанию 60 минут). Откат ТОЛЬКО
  кода безопасен: старый Web о таблице не знает и не обращается к ней.

- **§87 — роль доступа «Оператор».** Миграция `0035_user_role_operator` расширяет
  CHECK-constraint `users_role_check` до `('admin','manager','operator','viewer')`. Новых таблиц и
  колонок нет, тип колонки не меняется, синтаксис совместим с **PostgreSQL 12**.

  **Порядок выката: миграция → Web.** Receiver и Sender роль UI не читают и обновления не требуют.
  Если выкатить Web до миграции, создание пользователя с новой ролью упадёт на CHECK-constraint —
  остальной интерфейс продолжит работать.

  Существующие роли и живые сессии не затрагиваются: ранг роли вычисляется в коде, а в БД и в
  сессии Redis хранится строка, поэтому вставка `operator` в середину иерархии не требует ни
  конверсии данных, ни принудительного разлогина.

  **Откат — с потерей.** `down` сначала переводит всех операторов в `viewer` (иначе сужение CHECK
  упадёт на существующих строках), и роль восстановлению не подлежит: после повторного `up` права
  придётся выдать заново. Откат ТОЛЬКО кода безопасен и предпочтителен — старый Web о значении
  `operator` не знает, но и не падает на нём: неизвестная роль трактуется как минимальный ранг,
  то есть оператор временно увидит интерфейс наблюдателя. Если операторов в системе нет, откат
  0035 безвреден.

- **§83 — шаблон ответа приёма (ack).** Миграция `0034_node_async_ack_spec` добавляет одну
  nullable JSONB-колонку `nodes.async_ack_spec` (+ два CHECK: тип объекта и потолок 16 КиБ).
  `NULL` = «узел отвечает как раньше», поэтому поведение существующих узлов после обновления не
  меняется. Чисто аддитивная, синтаксис совместим с **PostgreSQL 12**.

  **Порядок выката: Receiver → Web → Sender.** Receiver применяет миграцию на старте
  (`AutoMigrate`, до обслуживания трафика) и он же читает новую колонку своим SELECT'ом. Опасен
  единственный сценарий — выкатить Receiver с ОТКЛЮЧЁННОЙ автомиграцией (или из образа без каталога
  `migrations/`): тогда каждый резолв узла упадёт на `column "async_ack_spec" does not exist`, и
  встанет ВЕСЬ приём, а не одна фича. Перед выкатом проверьте статус миграций.

  Sender обновляется последним и колонку не читает вовсе — ответ клиенту он не формирует ни в одном
  режиме. Но именно в нём живёт гейт §83.5: до его обновления узел, переведённый обратно в sync,
  ещё будет доставлять накопленную очередь.

  **Откат.** Схема новее бинаря ошибкой старта не является (§74.3), поэтому откат ТОЛЬКО кода
  безопасен: колонка остаётся, старый Receiver её не читает. Если всё же откатываете схему —
  сначала верните старый образ Receiver'а, и только потом накатывайте `down`. Обратный порядок
  оставит работающий новый Receiver без колонки и остановит приём целиком. Чаще всего откатывать
  0034 не нужно вовсе.
- **§82 — потолок длительности sync-вызова и гейт async-входа. Миграций нет.**

  **Два новых конфиг-ключа секции `sender`** — добавьте их в боевой `config.yml`. Без них применятся
  дефолты (`5` и `false`), которые и есть нужные значения, так что пропуск не сломает ничего; но
  ключи стоит внести явно, чтобы связь с `keepalive_time_sec` была видна на месте:
  ```yaml
  sender:
    grpc_keepalive:
      enforcement_min_time_sec: 5       # минимальный допустимый интервал keepalive-ping'ов клиента
      deny_ping_without_stream: false   # ОСТАВЬТЕ false, см. ниже
  ```
  **Требование согласованности проверяется на старте:** `enforcement_min_time_sec` обязан быть **не
  больше** `receiver.sender_grpc.keepalive_time_sec` и `web.sender_grpc.keepalive_time_sec` (боевое
  значение обоих — 30). Нарушение валит запуск Sender'а с внятным сообщением — это сделано
  намеренно: по симптому такую рассинхронизацию не вычислить, она выглядит уходом клиента.
  `deny_ping_without_stream: true` ставить не нужно: простаивающее соединение начнёт копить
  нарушения «в кредит», и первый же долгий запрос оборвётся почти сразу.

  **Что изменится в поведении.** До §82 любой синхронный запрос длиннее ~30 секунд мог оборваться, а
  длиннее ~121 секунды не проходил никогда — независимо от `timeout_ms` узла: gRPC-сервер Sender'а
  считал штатные keepalive-ping'и Receiver'а нарушением и закрывал соединение целиком. После
  обновления `timeout_ms` узла становится единственным пределом длительности sync-вызова. **Узлы с
  медленными приёмниками начнут доводить запросы до конца** — убедитесь, что вызывающие системы
  готовы ждать дольше, чем раньше, и что реверс-прокси перед шиной не режет раньше неё (его предел
  §82 не меняет и не измеряет).

  **ЛОМАЮЩЕЕ ИЗМЕНЕНИЕ КОНТРАКТА: `/api/v1/requestAsync/<путь>` теперь требует, чтобы узел был
  настроен как `requestAsync`.** Раньше async-эндпоинт принимал узел с любым `root_method`; теперь
  отвечает `404 {"result":false,"message":"node not found"}` — так же, как на несуществующий узел.
  Перед выкатом найдите пострадавших: узлы, у которых `root_method = request`, а в логах есть записи
  `type = requestAsync`. Их клиентов надо перевести на синхронный адрес того же узла
  (`/api/v1/<команда>/<путь>` или `/api/v1/request/<путь>`) ДО обновления Receiver'а.
  Наблюдение после выката — метрика `nexus_async_ingress_rejected_total{node}`: ненулевая означает,
  что кто-то ещё ходит по-старому и сейчас получает 404. Не затронуты: `/api/v1/callback/…` (§16) и
  приём запросов узлом на паузе (§3.6) — sync-запрос к paused-узлу по-прежнему отвечает
  `202 queued`.

  **Порядок выката произвольный, рекомендуемый — Sender → Receiver.** Жёсткой зависимости нет:
  потолок снимает Sender (keepalive-политика), гейт async-входа живёт в Receiver'е, и друг о друге
  они не знают. Sender первым — только чтобы потолок ушёл раньше; при обратном порядке до обновления
  Sender'а он просто сохраняется. Web можно обновлять когда угодно.

- **§73 — реестр инстансов (вкладка «Настройки → Инстансы»).** Миграция `0032_peer_instances`
  создаёт таблицу `peer_instances` (название, адрес, комментарий, кеш последней проверки, авторы
  правки); применяется автоматически на старте, чисто аддитивная, существующие данные не трогает,
  FK ни на что не ставит. Совместима с **PostgreSQL 12** (`uuid_generate_v4()` из расширения
  `uuid-ossp`, созданного миграцией 0001; конструкций 13+ нет).
  **Два новых конфиг-ключа секции `web`** — добавьте их в боевой `config.yml`, иначе параметры молча
  останутся на дефолтах:
  ```yaml
  web:
    instance_probe_timeout_ms: 3000          # таймаут КАЖДОГО из двух запросов проверки
    instance_probe_rate_limit_per_min: 30    # проверок на пользователя в минуту
  ```
  **Сетевое требование — единственное, что нужно проверить руками:** проверку выполняет **Web
  Service опрашивающего инстанса**, а не браузер оператора (CORS в проекте не настроен, CSP задаёт
  `connect-src 'self'`). Значит с хоста Web должен быть доступен адрес соседа по HTTP(S). Браузерная
  доступность соседа ничего не гарантирует и наоборот.
  **Сосед за корпоративным сертификатом.** Статус `Нет ответа / tls error` означает, что
  TCP-соединение прошло, а проверка цепочки сертификатов — нет: у внутреннего УЦ
  (`Vozovoz Issuing CA` и подобные) нет доверия в системном хранилище контейнера. **Открывать
  что-либо в сети при этом НЕ нужно** — сеть уже работает. Нужны корпоративные CA в образе Web;
  они встроены начиная с 1.29.2 (те же, что давно лежат в образе Sender'а, см.
  [deploy/certs/README.md](deploy/certs/README.md)). Проверить можно прямо из контейнера:

  ```bash
  docker compose exec web wget -qO- https://<адрес-соседа>/api/version
  ```

  JSON в ответе — доверие есть; `cannot verify ... certificate` — образ собран без CA.
  Отличать от сетевых проблем по статусу: `connection failed`/`timeout` = соединения не было,
  `tls error` = дело в доверии.

  **На соседнем инстансе менять ничего не нужно.** Версия и активность снимаются с уже существующих
  публичных эндпоинтов `GET /api/version` и `GET /ready` — токен не требуется. Обратная сторона:
  если сосед закрыт ingress'ом с basic-auth или IP-фильтром, в списке он будет `Ошибка` (для
  basic-auth — `http 401`); лечится whitelist'ом IP опрашивающего хоста на стороне ingress.
  Если вы когда-либо решите закрыть `/api/version` или `/ready` авторизацией — помните, что этим
  сломаете реестр инстансов у всех соседей.
  Раздел admin-only; создание/изменение/удаление пишутся в журнал аудита (`instance.*`), сами
  проверки — нет. Откат (`down`) удаляет таблицу: теряется только список ссылок, работа инстансов не
  затрагивается. Порядок деплоя обычный (Web).
- **§90.1 — шифрование секретов `app_settings`.** Миграций, ENV и конфиг-ключей нет, но
  **все три сервиса обновляются вместе, и Web — не раньше остальных**. Пишет шифротекст только
  Web (страница настроек), а читают его при старте и по hot-reload все трое: если обновить Web,
  сохранить настройки ClickHouse и обновить Sender позже, старый Sender возьмёт строку `v1:…` как
  пароль и молча перестанет писать логи — в его логе будет обычная ошибка подключения к
  ClickHouse, без единого намёка на причину. Обратный порядок безопасен: обновлённые
  Receiver/Sender читают и старый plaintext (§90.1, «смешанное состояние»).
  Если разнос по времени неизбежен — до обновления Sender'а **не сохраняйте настройки через
  UI**: пока никто не нажал «Сохранить», в БД лежит прежний открытый текст и старые сервисы
  работают штатно.
- **§91 — журнал аудита.** Две миграции. `0038` аддитивная (индексы). `0039` **удаляет
  накопленные записи `team.switch`** и необратима: `down` их не восстанавливает.
  `scripts/release/rollback_info.py` эту потерю **не пометит** — он ищет `DELETE FROM` в
  `*.down.sql`, а здесь удаление в `up`. Строку «Откат» для CHANGELOG пишите вручную (тот же
  случай, что §87.4).
- **§94 — журнал отказов на входе («Логи → Отказы»).** Одна аддитивная миграция `0040`
  (три таблицы `rejected_*`, `down` их удаляет — данные наблюдаемости, восстановлению не
  подлежат и не требуются). ENV-переменных нет; в `config.yml` появилась необязательная
  секция `receiver.reject_log` (темп сброса и пределы буфера — без неё работают дефолты).
  **Срок хранения задаётся в интерфейсе**, «Настройки → Общие» → «Хранение отказов, дней»:
  0…365, по умолчанию 30, **ноль выключает сбор и удаляет накопленное**. Отдельного
  выключателя нет; аварийный стоп на уровне процесса — `receiver.reject_log.disabled: true`
  (нужен, когда PostgreSQL перегружен, а панель недоступна).
  **Порядок деплоя обычный.** Receiver до обновления Web пишет журнал, которого никто не
  читает; Web до обновления Receiver показывает пустой журнал — оба состояния безвредны.
  **Изменение существующей метрики:** у `nexus_requests_total` метка `node` при 404
  несуществующего узла теперь `<unresolved>` вместо пути из URL. Ряды с мусорными путями
  перестают появляться (раньше сканер плодил ряд на каждую попытку и они оставались
  навсегда); если на такие ряды был построен свой дашборд — он опустеет, детализацию по
  путям даёт журнал отказов. Новые ряды: `nexus_ingress_rejected_total{reason,status}`
  и `nexus_ingress_reject_dropped_total{cause}` — ненулевой второй означает, что журнал
  неполон (всплеск обогнал сброс либо PostgreSQL недоступен).
- **§95 — маскирование секретов в логах узлов по шаблонам.** Одна аддитивная миграция `0041`
  (таблица `log_mask_patterns` с сидами Telegram/green-api; `down` её удаляет — справочник, при
  повторном накате сиды восстановятся, пользовательские шаблоны — заново). **ENV и ключей
  `config.yml` нет** — доставка шаблонов в Sender идёт по Redis pub/sub (новая секция reload
  `masking`), как у остальных hot-reload-настроек. **Порядок деплоя обычный, но применяется
  Sender'ом:** маскирует именно Sender при записи лога в ClickHouse, поэтому маскирование начнёт
  действовать только после обновления **Sender**; Web до этого лишь ведёт справочник. Обновите
  Sender вместе с остальными (миграцию накатывает общий шаг, как обычно). **Маскируются только
  НОВЫЕ записи** — уже записанные логи с токенами остаются как есть (чистятся retention узла §4.3
  или вручную), это надо учитывать при инциденте утечки. **Границы:** маскируются колонки
  `url`/`method`/`parameters`, тела запроса/ответа — нет (план v2). **Это НЕ заменяет маскирование
  пути в access-логе nginx (§94/1.31.6):** тот сток (docker-логи балансировщика) закрывает nginx,
  этот (лог узла в ClickHouse) — §95; секрет проходит оба, нужны оба.
- **§78 — короткий адрес узла `/api/v1/<команда>/<путь>`.** Миграций, ENV и конфиг-ключей нет.
  Порядок деплоя обычный, но **Receiver и Web обновляются вместе**: Web начинает проксировать в
  Receiver ВСЁ под `/api/v1/*` одним маршрутом, и старый Receiver ответил бы на короткий адрес 404
  (это не поломка — просто фича не работает до обновления обоих; боевые legacy-адреса живут в любой
  комбинации версий).
  **Проверка перед выкатом (одна команда, выполняется на боевом PostgreSQL):**

  ```sql
  SELECT slug FROM teams WHERE lower(slug) IN ('request','requestasync','callback');
  ```

  Пусто — всё в порядке. Если что-то нашлось, у этой команды короткая форма адреса работать не
  будет (первый сегмент прочитается как метод), её узлы остаются доступны **только** по
  legacy-форме `/api/v1/request/<slug>/<путь>`. Выкат это не блокирует и такие команды не ломает:
  запрет на такие слаги действует лишь при создании НОВЫХ команд.
  **Изменение поведения, о котором нужно знать заранее:** запрос НЕ методом POST на
  `/api/v1/callback/…` теперь отвечает `405 Method Not Allowed` вместо прежнего `404 not found`,
  а неизвестный путь под `/api/v1/…` — ответом Receiver (`{"error":"node not found"}`) вместо
  ответа SPA-фолбэка Web (`{"error":"not found"}`). Мониторинг, различающий эти коды/тела, надо
  поправить. Метки Prometheus `method="request"`/`"requestAsync"` сохранены намеренно (на них стоят
  дашборд Kafka и алерт латентности); добавились только `callback` и `route` (обращения по короткому
  адресу, для которых узел не найден).
- **§62 — глобальный поиск узлов + история поиска.** Миграция `0025_user_search_history` создаёт
  таблицу `user_search_history(user_id, query, searched_at)` с FK на `users(id)` ON DELETE CASCADE
  (применяется автоматически на старте; чисто аддитивная, существующие данные не трогает). Новой
  ENV/инфраструктуры нет. Откат (`down`) удаляет таблицу — теряется только персональная история
  поиска. Новые эндпоинты (`GET /api/search/nodes`, `GET/POST/DELETE /api/me/search-history`) —
  session-only, отдаёт их Web Service; отдельного шага деплоя не требуют.
- **§50 — кеш узла по реальной команде + видимость редиректов.** Миграций и новой ENV нет. **Важно
  при деплое:** формат кредов в Redis-кеше конфига узла меняется (plaintext → шифр AES-256-GCM). После
  выката старые записи `node:default:*` у Receiver не расшифруются и трактуются как cache-miss с
  перечиткой из PostgreSQL (безопасно; в логах Receiver — кратковременный всплеск `decrypt cached
  auth`). Правки узлов вне команды `default` (target_url, статус, удаление, перенос) теперь применяются
  немедленно, а не по Redis-TTL. Sender по-прежнему следует 3xx-редиректам, но пишет их в служебный лог
  и в поле «Причина» лога узла (при `301/302/303` POST→GET предупреждает о потере тела).
- **Вручную** (для контролируемых деплоев — применить до старта трафика):

  | Действие | Команда (нативно) | Команда (в Docker) |
  |----------|-------------------|--------------------|
  | Применить все | `make migrate-up` | `docker compose -f <compose> run --rm web --migrate-up` |
  | Текущая версия | `make migrate-status` | `... run --rm web --migrate-status` |
  | Откатить N | `make migrate-down N=1` | `... run --rm web --migrate-down 1` |
  | Объявить версию и снять `dirty` (§74.4) | `make migrate-force V=28` | `... run --rm web --migrate-force 28` |

  (Флаги `--migrate-up`/`--migrate-down N`/`--migrate-force N`/`--migrate-status` есть у любого
  из бинарей `web`/`receiver`/`sender`, т.к. они общие.)

  > `--migrate-force` **не выполняет SQL** — он только записывает версию и снимает `dirty`.
  > Применяйте его, когда схема уже приведена в соответствие руками, иначе сервис поднимется
  > на схеме, которой нет. Номер сверяется с каталогом миграций: force на несуществующую
  > версию отклоняется.
  >
  > `--migrate-down` требует, чтобы версия из `schema_migrations` существовала в каталоге
  > миграций образа. Поэтому **откат схемы выполняется образом НОВОЙ версии** — старый образ
  > не знает миграций, которых у него нет, и отказывает с `no migration found for version N`
  > (§74.7).

> `make migrate-*` используют `--debug` (конфиг `config_debug.yml`, localhost) — это путь
> для локальной среды. На сервере без Docker запускайте бинарь напрямую с боевым
> `--config`, например: `bin/web --config config/config.yml --migrate-up`.

---

## 9. Обновление приложения и смена версии

Сервисы stateless — обновление сводится к замене кода/образов и перезапуску. Данные в
хранилищах не трогаются; новые миграции применятся автоматически на старте `web`/`receiver`.

### 9.0. Версионирование: откуда берётся версия и как присвоить новую

**Единый источник истины — git.** Версия вшивается в бинарь на этапе **сборки** из
`git describe --tags` (или имени git-тега в CI) через `ldflags` и далее без правок
доезжает в логи старта, флаг `--version`, метрики, Sentry-release и публичный
`GET /api/version` (его показывает SPA в футере, см. §30 ТЗ). **Версию руками — ни в
файлах, ни на сервере — задавать не нужно.**

Как это работает:

- **Сборка из исходников — основной (и единственный) путь.** `docker compose up -d --build`
  (прод) или `make build` (локально) вшивают версию из `git describe --tags --always --dirty`
  текущего рабочего дерева: Docker — внутри builder-стейджа (`.git` обязан быть в контексте
  сборки, см. `deploy/docker/*.Dockerfile`), `make` — через блок `version` в Makefile. Версия
  «сама подсасывается» из git, ручной правки файлов не требуется.
- **Fallback без git/ldflags** (голый `go build` без `.git`) — строка `0.0.0-dev` из
  `cmd/<svc>/versioninfo.json`. Это маркер «несборочной» версии, а **не** значение для
  бампа — поднимать его вручную НЕ нужно.

> **CI не собирает Docker-образы и не публикует их в registry.** Раньше это делал GoReleaser
> по тегу `v*`, но это требовало DinD/buildx/docker.io-auth на раннере и постоянно падало на
> инфраструктуре. Поэтому release-job убран; деплой — сборкой на сервере (§9.1).

`VERSION` в `.env` больше **не используется** (это был селектор тега образа на registry-пути,
который убран) — строку можно удалить. `web-ui/package.json` (`version`) с `/api/version` не
связан — фронт берёт версию из бэкенда.

Итого: **новая версия = новый git-тег + пересборка на сервере.** Пошаговый рецепт — в **§9.5**.

### 9.1. Обновление при сборке из исходников (варианты A/B/C)

> **Развёрнут профиль двух реплик (§5.5)?** Тогда эта процедура не подходит: `up -d --build`
> пересоздаст обе реплики сервиса разом, то есть даст простой, ради устранения которого профиль и
> заведён. Обновляйтесь скриптом `./scripts/deploy/rolling.sh` — он делает те же шаги (сохранение
> образов, дамп, сборка, миграции), но по одной реплике за раз.

```bash
cd nexus

# 0. СНАЧАЛА сохранить текущие образы под версионным тегом (§74.5) — иначе
#    сборка перетрёт nexus-*:latest, и откат превратится в пересборку.
./scripts/deploy/images.sh tag          # версия берётся из git describe текущего checkout'а

git fetch --tags
git checkout <новая-версия>          # тег/ветка с нужной версией

# Версия вшьётся в образ из git автоматически (git describe текущего checkout'а,
# §9.0) — править .env для версии приложения НЕ нужно.

# Пересобрать и перекатить только сервисы приложения:
# Вариант C (основной прод, корневой docker-compose.yml — без -f):
docker compose up -d --build web receiver sender
# для варианта A (всё в Docker):
docker compose -f deploy/docker-compose.yml up -d --build web receiver sender
# для варианта B (внешние сервисы):
docker compose -f deploy/docker-compose.app.yml up -d --build
```

Compose пересоздаёт контейнеры с новыми образами; хранилища (в варианте A — в volume'ах,
в варианте B — внешние, в варианте C — внешний CH + bundled PG/Redis/Kafka в volume'ах) не
пересоздаются. Новые `*.up.sql` накатятся автоматически.

> ⚠️ **«Не пересоздаются» — пока не менялась их спецификация в compose.** Если релиз правит сервисы
> зависимостей (§112 — `logging` у всех), `up -d web receiver sender` пересоздаёт и изменившиеся
> зависимости из `depends_on` — PostgreSQL-контейнер, Redis, Kafka (проверено экспериментом). На
> таком релизе приложение обновляется с `--no-deps`, а зависимости — отдельным шагом (§9.1.7).

> **Рекомендация:** перед обновлением, добавляющим миграции, сделайте дамп PostgreSQL
> (`pg_dump`) — это страховка для отката БД (§10).

### 9.1.1. Что изменится в поведении после обновления на §79

Раздел §79 миграций не добавляет, но меняет ВИДИМЫЕ величины — оператор должен знать заранее,
иначе изменение читается как потеря данных.

- **KPI «Неудачные доставки» и список под ним упадут.** Неудачной теперь считается запись, у
  которой в окне нет ни одного успешного прогона; записи, спасённые авто-репроцессором §36,
  исчезают из вида сами. Данные при этом не удаляются: строки прогонов остаются в ClickHouse, а в
  журнале логов такая запись видна как успешная. На боевом узле `kz` счётчик 17 → 1.
- **«Повторить все сейчас» перестаёт слать дубли.** Кнопка берёт только нерешённые записи и после
  успеха убирает строки `done=0` оригиналов. Границы: на внешней таблице §64 и на таблице чужой
  ноды §70.4 гейт владения запрещает DML, поэтому история оригиналов там остаётся — записи
  продолжат числиться неудачными до истечения периода или ручной очистки.
- **Очистка «Неудачных доставок» ограничена `peekCap` записей за нажатие** (раньше сплошной DELETE
  был безлимитным). Превышение возвращается как `capped` — UI просит нажать ещё раз.
- **График узла и спарклайны рабочего стола считают записи, а не строки-прогоны.** Значения
  снизятся на узлах с повторной доставкой (там столбцы были завышены кратно числу повторов), зато
  сумма столбцов сойдётся с «Всего». Столбец теперь относится к интервалу ПРИХОДА запроса, а цвет
  берётся по итоговому состоянию, поэтому **исторические столбцы могут меняться задним числом**:
  успешный повтор убирает красный сегмент из прошлого столбца. Это ожидаемое поведение.
- **Новый ключ конфигурации** `web.metrics_exact_chart_max_records` (дефолт `2000000`) — до
  скольких записей окна график строится точной формой. Сверх порога он считается по прогонам и
  помечает ответ `chart_unit=attempts`, о чём UI сообщает подсказкой. Ключ нужно добавить во ВСЕ
  файлы конфигурации, включая боевой `config/config.yml` (он не раскатывается автоматически).
  Уменьшайте порог, если ClickHouse упирается в память на больших окнах.
- **Метрики узла стали принимать фильтры журнала** (`q`, `method`, `client_host`, `status`, `done`).
  Полнотекстовый фильтр читает тела с диска: у пары запросов метрик появился потолок 10 с, при
  превышении вкладка деградирует в `chart_available=false`, а не копит запросы.

### 9.1.2. Что изменится в поведении после обновления на §98

Раздел §98 миграций не добавляет и новых ключей конфигурации не вводит, но меняет поведение,
о котором оператор должен знать заранее.

**Порядок выката: Sender → Receiver → Web.** Зависимость односторонняя: Web публикует событие
настроек в секции `general`, а применяет глобальную политику защиты узла Sender. Старый Sender эту
секцию не слушает и продолжает работать по `config.yml` — то есть при обратном порядке
администратор задаст значение в интерфейсе, а доставка ещё какое-то время будет жить по конфигу.
Ошибкой это не является и само проходит после обновления Sender'а.

- **Глобальные порог отказов и пауза до пробы теперь задаются в интерфейсе** (Настройки → Общие) и
  применяются на всех репликах БЕЗ перезапуска. `sender.circuit_breaker.*` в `config.yml` остаётся —
  он стал значением по умолчанию, действующим пока в интерфейсе ничего не задано. Приоритет:
  узел → общие настройки → `config.yml` → 5 отказов / 30 с.
  Изменение действует со СЛЕДУЮЩЕГО учтённого отказа; у узла, чья защита уже открыта, прежняя пауза
  доживает до истечения ключа в Redis (10 минут).
  Проверить применение в консоли логов можно по строке `circuit breaker policy applied from
  app_settings` — она пишется на уровне `info`, поэтому при `logging.level: 2` её не видно.
- **«Очистить все неудачные» теперь действительно чистит всё**, а не первую тысячу записей: очистка
  идёт батчами до исчерпания. На узле с большим объёмом неудач один клик работает заметно дольше
  прежнего (это ожидаемо — раньше он просто останавливался на тысяче) и создаёт в ClickHouse серию
  мутаций удаления. Потолок одной операции — 200 проходов; при упоре интерфейс просит нажать ещё раз.
- **Журнал узла листается дальше тысячи записей** (потолок поднят до 50 000). Разметка списка
  переписана на виртуализацию: в DOM живут только видимые строки. «Неудачные доставки» и «Журнал
  аудита» остались с прежним потолком.
- **В полях авторизации узла браузер больше не предлагает сохранённые пароли.** Поле секрета
  перестало быть полем типа `password` и маскируется стилем. Сохранённые в браузере пары
  «логин/пароль» для этих полей не подставляются — это и было целью. Форма смены собственного пароля
  пользователя работает с менеджером паролей как прежде.

### 9.1.3. Что изменится в поведении после обновления на §99 и §100

**Миграция 0042** (§99) создаёт справочник `node_groups` и добавляет `nodes.group_id UUID NULL` с
внешним ключом `ON DELETE RESTRICT`. Аддитивная (§74.2), совместима с **PostgreSQL 12**
(`uuid_generate_v4()`, а не `gen_random_uuid()`), выполняется мгновенно: таблица новая, колонка
без значения по умолчанию.

**Порядок выката: миграция → Web.** Колонку читает только Web; Receiver и Sender о ней не знают,
на маршрутизацию и доставку группа не влияет вовсе. Отдельного шага не нужно — миграции
применяются автоматически на старте `web`/`receiver`. На HA-стеке (§5.5) старая реплика Web,
пережившая накат, продолжает работать: аддитивная колонка ей не мешает.

**Откат схемы не требуется.** Код 1.34.x на схеме с 0042 стартует, сообщает об опережении логом
уровня `error` и метрикой `nexus_pg_schema_ahead=1`, а таблицу и колонку просто не читает —
привязки узлов к группам переживают откат и возвращаются при повторном накате. `--migrate-down 1`
нужен только если схему сознательно возвращают к 1.34.x (например, перед восстановлением из
дампа): он **удаляет справочник и все привязки безвозвратно**.

- **Справочник групп глобальный, без `team_id`** — как `host_allowlist` (§23) и `headers_catalog`
  (§24). Группа, заведённая в одной команде, видна во всех; фильтр на экране «Узлы» предлагает
  только те группы, что реально встречаются у видимых узлов.
- **Удалить используемую группу нельзя** — 409 от сервера и `ON DELETE RESTRICT` в СУБД. Сперва
  снимите её со всех узлов; счётчик в «Настройки → Группы» показывает, сколько их. Переименование
  разрешено всегда: узел ссылается на группу по id.
- **Управление группами — роль «Управление узлами»**; чтение справочника доступно любой сессии,
  иначе оператор видел бы узлы в секциях без названий.
- **§100 серверной части не имеет** — это изменение раскладки SPA. После выката убедитесь, что
  браузер взял НОВЫЙ `index-<hash>.js`: `index.html` не кешируется, обычного обновления страницы
  достаточно, но внешний прокси с агрессивным кешем может отдать старый интерфейс. Признак того,
  что бандл свежий, — фильтр «Группа» на экране «Узлы» и клик по пустому месту карточки, который
  открывает узел.

### 9.1.4. Что изменится после обновления на §101

Раздел §101 миграций схемы и новых ключей конфигурации не добавляет. Меняются метки метрик (`team`),
ключи Redis рантайма узла, контракт Receiver → Sender, дашборды Grafana и правила алертов.

**Порядок выката: Sender → Receiver → Web.** Что происходит при смешанных версиях:

| Сочетание | Поведение |
|---|---|
| новый Sender, старый Receiver | sync приходит без слога команды: счётчики с `team=""`, гаудж исхода не пишется (застывший ряд держал бы `NexusNodeDown`); breaker ведётся по `node_id` (его Receiver передаёт с §37). Async-конверты без `node_id` Sender ищет по пути: однозначный путь доставляется, **путь нескольких команд уходит в DLQ и сбрасывается** |
| новый Receiver, старый Sender | новые поля старый Sender игнорирует и ищет узел async-конверта по пути — прежний дефект межкомандной доставки |
| старый Web, новые Receiver и Sender | Web читает старые ключи Redis — бейджи узлов замирают на значениях до обновления — и группирует метрики без `team`; обновляйте его сразу следом |

Sender идёт первым намеренно. В окне между его обновлением и обновлением Receiver'а async-запрос к
пути, занятому узлами нескольких команд, теряется (`NexusDLQMessagesLost`), но не уходит на адрес и с
кредами узла чужой команды. Обратный порядок на то же окно вернул бы именно такую доставку. Поэтому
окно держите коротким: сначала соберите все три образа, затем `up -d` подряд. Затронутые пути:
`SELECT path FROM nodes GROUP BY path HAVING count(*) > 1;`.

Одиночный стек — сборка и перекат **по одному сервису**: команда `up -d --build web receiver sender`
из §9.1 пересоздаёт все три сразу и порядок не соблюдает.

```bash
./scripts/deploy/images.sh tag            # §74.5, как в §9.1
git fetch --tags && git checkout <новая-версия>

# Вариант C; для A/B — те же команды со своим -f. При COMPOSE_FILE/COMPOSE_PROFILES
# в .env (nginx, §5.4.1) флаги не нужны.
docker compose build sender
docker compose build receiver
docker compose build web

docker compose up -d sender
docker compose up -d receiver
docker compose up -d web

# Перечитать правила алертов: файл смонтирован как файл, `up -d` Prometheus не
# пересоздаёт (его спецификация не менялась), а сам он без рестарта правила не
# перечитывает.
docker compose restart prometheus
```

HA-стек (§5.5): `./scripts/deploy/rolling.sh` — порядок `sender receiver web` у него по умолчанию;
Prometheus скрипт не трогает, поэтому затем тот же `docker compose restart prometheus` (файлы стека
берутся из `COMPOSE_FILE` в `.env`, §5.5 шаг 8). Окно потерь здесь шире: пока скрипт катит реплики
Sender'а, старая реплика ещё доставляет неоднозначные сообщения по пути, в том числе взятые из DLQ.

**Проверка:**

```bash
# Метрики Sender несут команду, в метке node — путь узла без хвостов адреса
# (строки появляются после первых запросов)
curl -s http://localhost:9093/metrics | grep '^nexus_requests_total' | head -3
# HA: порты реплик не публикуются — изнутри контейнера
docker compose exec sender-1 wget -qO- http://localhost:9091/metrics | grep '^nexus_requests_total' | head -3
# Prometheus перечитал правила
curl -s http://localhost:9091/api/v1/rules | grep -c 'by (team, node)'     # не 0
```

Перенос бейджей со старых ключей Web пишет при старте одной строкой уровня `info` — `node status:
legacy outcome keys migrated to node id keys` с числами `legacy_paths`, `unique_paths`, `moved`
(`docker compose logs web | grep 'legacy outcome keys'`, в HA — `logs web-1 web-2`: переносит одна
реплика). При уровне логов строже `info` строки не будет.

**Что увидит оператор после обновления:**

- **Графики разрываются на выкате.** Ряды меняют идентичность: до обновления они без `team`, после —
  с ней. За окно выката узел в Grafana выглядит двумя рядами (`/telegram` и `messengers/telegram`).
  Панель Nexus приписывает узлу ряды до обновления, только если путь однозначен во всём инстансе, и
  только счётчики (§101.9).
- **Алерты по узлам мигают.** Метки алертов теперь включают `team`: прежние разрешаются, новые
  загораются заново после своего `for` (до 15 минут у `NexusNodeDegraded`).
- **Дашборды нужно переимпортировать**: `deploy/grafana/nexus-nodes.json` и `nexus-kafka.json`, uid
  прежние — импорт перезаписывает. Старые версии дашбордов работают, но склеивают одноимённые узлы.
- **Открытые circuit breaker'ы закрываются, серии отказов начинаются с нуля.** Ключи теперь по
  `node_id`; старые (`circuit:<путь>`, 10 минут) истекают сами и не переносятся. Узел, лежавший до
  выката, снова набирает порог отказов.
- **Бейджи исхода переносятся один раз при старте Web** — только для путей, однозначных во всём
  инстансе. Одноимённые узлы разных команд до первого вызова показывают вместо бейджа «—». Старые ключи
  не удаляются (живут 30 суток): их читает прежний Web при откате.
- **Старые async-сообщения без `node_id`**, стоявшие в очереди на момент выката, доставляются, если
  путь однозначен. Сообщение пути, занятого несколькими командами, уходит в DLQ с
  `reason=node_ambiguous` и сбрасывается репроцессором: срабатывает `NexusDLQMessagesLost`
  (`result="dropped"`), в логе Sender — `dlq drop: envelope is ambiguous`. Чьё это сообщение, в нём
  не записано, доставить его некому.
- **Одноимённые узлы не переименовывайте и не удаляйте**, пока в периодах графиков и в очередях
  есть данные до обновления: однозначность пути для них оценивается по текущей конфигурации, и
  данные ушедшей команды достанутся оставшемуся узлу (§101.13).
- **`/api/metrics/diagnostics`** показывает только ряды текущей команды сессии; у токена без текущей
  команды Prometheus-блок пуст (`prometheus_available=false`).

**Уже собранные ряды с токенами.** До §101 Receiver писал в метку `node` хвост адреса, у
passthrough-узлов — с токеном бота. После обновления новые такие ряды не появляются, но старые
хранятся до истечения retention (`PROMETHEUS_RETENTION`: 90 суток, у профиля малой памяти — 15).
Токены, которые могли увидеть держатели `metrics:read`, **перевыпускают владельцы ботов** — кодом это
не лечится. Удалить ряды раньше срока можно через admin API Prometheus. По умолчанию он выключен и
включается только на время операции:

```bash
# Префикс пути необязателен: адрес default-команды без слога давал метку, начинающуюся
# прямо с bot<id>: (первый сегмент адреса принимался за слог).
MATCH='match[]={node=~"(.*/)?bot[0-9]+:.*"}'

# 1. Что будет удалено (только чтение):
curl -sG http://localhost:9091/api/v1/series --data-urlencode "$MATCH"

# 2. Временно включить admin API. command в override ЗАМЕНЯЕТ список целиком:
#    перенесите его из `docker compose config prometheus` (там уже итог всех
#    override) и допишите флаг. Ниже — корневой compose без override (90d);
#    у профиля малой памяти там 15d.
cat > /tmp/prom-admin.yml <<'EOF'
services:
  prometheus:
    command:
      - --config.file=/etc/prometheus/prometheus.yml
      - --storage.tsdb.path=/prometheus
      - --storage.tsdb.retention.time=90d
      - --web.enable-admin-api
EOF
# -f — все файлы из колонки CONFIG FILES у `docker compose ls`, в том же порядке,
# и последним временный: явные -f отключают COMPOSE_FILE из .env и автоподхват
# docker-compose.override.yml. Пример — вариант C без override; с профилем малой
# памяти: -f docker-compose.yml -f docker-compose.override.yml -f /tmp/prom-admin.yml
docker compose -f docker-compose.yml -f /tmp/prom-admin.yml up -d prometheus

# 3. Удалить и вычистить с диска:
curl -s -X POST http://localhost:9091/api/v1/admin/tsdb/delete_series --data-urlencode "$MATCH"
curl -s -X POST http://localhost:9091/api/v1/admin/tsdb/clean_tombstones

# 4. Убедиться, что пусто, и вернуть Prometheus без admin API:
curl -sG http://localhost:9091/api/v1/series --data-urlencode "$MATCH"     # "data":[]
docker compose up -d prometheus
rm /tmp/prom-admin.yml
```

Шаблон отбирает токены Telegram-ботов. Другие секреты в хвостах адресов ищите по списку значений
метки: `curl -s http://localhost:9091/api/v1/label/node/values`.

**Внешний Prometheus и `exported_team`.** Если Nexus скрейпит внешний Prometheus, который вешает на
цель собственную метку `team`, то при `honor_labels: false` (по умолчанию) метка метрики
переименуется в `exported_team`, а в `team` окажется значение цели. Дашборды и алерты §101.11 тогда
группируют по метке цели, и одноимённые узлы снова слипаются. Переименуйте метку цели (например, в
`owner_team`).

**Откат.** Схему откатывать не нужно (§10.2). Прежний код снова ищет узел по пути и читает старые
ключи Redis: бейджи до первого вызова показывают значения на момент обновления. Дашборды и правила
§101 на метриках прежнего кода работают (метка `team` пуста), откатывать их не обязательно.
Повторное обновление в пределах 30 суток после отката бейджи заново не переносит (отметка
переноса жива): простаивающие узлы до первого вызова показывают исход, записанный до отката.

### 9.1.5. Что изменится после обновления на §107

**Миграция 0043** добавляет в `nodes` две колонки `BOOLEAN NOT NULL DEFAULT false`:
`sse_decline` («Не открывать поток (SSE) на GET») и `breaker_ignore_timeouts` («Не считать таймаут
отказом защиты»). Миграция аддитивная (§74.2), на PostgreSQL 12 выполняется мгновенно: значение по
умолчанию у `BOOLEAN NOT NULL` записывается в каталог, таблица не переписывается. Все существующие
узлы получают `false`, то есть прежнее поведение.

**Порядок выката: Receiver → Sender → Web.** Миграцию применяет первый стартовавший `receiver`
(или `web`). Sender сам не мигрирует, а новый Sender читает `breaker_ignore_timeouts` при разборе
async-сообщений и на старой схеме падал бы на каждом сообщении. Поэтому его обновляют после
Receiver'а. Смешанные версии:

| Сочетание | Поведение |
|---|---|
| новый Receiver, старый Sender | SSE-флаг работает (его применяет Receiver); флаг таймаутов старый Sender не знает — таймауты по-прежнему открывают защиту |
| новые Receiver и Sender, старый Web | оба флага выключены у всех узлов, включить их нечем: форма старая. Старый Web при сохранении узла колонки не трогает, включённые флаги не сбрасываются |
| старый Receiver, новый Sender | так выкатывать нельзя: схема без 0043, если её не применил Web |

Команды для одиночного стека (Вариант C; образы собираются заранее, чтобы окно смешанных версий
было коротким):

```bash
docker compose build receiver
docker compose build sender
docker compose build web
docker compose up -d --no-deps --wait receiver   # применяет 0043; --wait ждёт healthy
docker compose up -d --no-deps sender
docker compose up -d --no-deps web
```

**`--no-deps` обязателен.** У `receiver` в compose `depends_on: sender`, и `up -d receiver` без
флага сначала пересоздаёт Sender, если его образ уже пересобран, — то есть ровно запрещённый
порядок: новый Sender стартует раньше миграции. Compose v2 пересоздаёт зависимость, у которой
сменился образ (проверено на Compose v5.1). Обычная команда §9.1
`up -d --build web receiver sender` порядок тоже не соблюдает. Профиль двух реплик:
`./scripts/deploy/rolling.sh --services "receiver sender web"` — скрипт сам применяет миграции до
замены реплик и пересоздаёт их с `--no-deps`.

**После выката на бою** (команда `mcp`): включить «Не открывать поток (SSE) на GET» на MCP-узлах
(`mcp-1c-*`, `onec-rest-*`) и вернуть порог защиты с временных 100 к пустому полю (глобальное
значение). Переключатель виден только у узла `request` с входящим методом `ANY` или `GET`: узел с
другим входящим методом и так отвечает на GET отказом метода, и флаг у него сбрасывается при
сохранении. Проверка через сутки — в «Ошибках» этих узлов нет `upstream_timeout` у GET и
`circuit_breaker_open` у POST.

**Откат.** Схему откатывать не нужно (§10.2): прежний код колонки не читает. `--migrate-down 1`
удаляет обе колонки, и значения флагов теряются (см. §10.6).

### 9.1.6. Что изменится после обновления на §109

**Миграций нет.** Меняется поведение sync-трафика в окне выката Sender'а и уровень шумных строк лога.

- **Ответ на недоступный Sender — 503 вместо 502.** Если вызов не удалось отправить Sender'у за
  `sender_grpc.ready_wait_ms` (дефолт 30000; Sender перезапускается или лежит), клиент получает
  `503 {"error":"sender unavailable"}` и `Retry-After: 5`: вызов не отправлялся, повтор безопасен.
  Раньше тот же случай давал `502 «internal routing error»`. Клиентам, которые различают коды,
  стоит повторять 503. Обрыв Sender'а **посреди** вызова по-прежнему даёт 502: исход у получателя
  неизвестен.
- **Выкат одиночного Sender'а больше не рвёт sync-запросы**, если от начала его остановки
  (переход в `NOT_SERVING`) до открытого порта нового проходит меньше `ready_wait_ms`: дренаж 5 с +
  доигрывание текущих вызовов + пересоздание контейнера + старт. Запросы окна ждут его и уходят;
  рост латентности на время рестарта — норма. Долгие вызовы в полёте (long-poll ботов) держат
  остановку до `shutdown.timeout_sec`, и тогда окно может превысить 30 с — такие запросы получат 503.
  Проверка после выката: в метрике `nexus_sender_ready_wait_total` растёт `outcome="ready"` (в
  простое соединения к Sender'у не засыпают, поэтому `ready` — это настоящие ожидания выката), а
  `timeout` остаётся нулевым; в логе Sender'а строка `sender startup phases` с `until_grpc_ms`
  (время от начала старта приложения до открытого gRPC-порта).
- **Новый ключ `sender_grpc.ready_wait_ms`** (в секциях `receiver` и `web`, рабочий дефолт —
  конфиг править не нужно). `<0` возвращает прежний fail-fast.
- **Уход клиента — 499 и Debug.** Клиент закрыл соединение, не дождавшись ответа: Receiver
  отвечает 499 (в журнал отказов §94 не пишется), Web пишет строку на Debug. Такие события
  перестают приходить в Sentry.
- **Путь в чужой кодировке** (`%CE%F0`) — 404 вместо 502.
- **Токены ботов маскируются в Sentry по значению** (`bot<id>:***`) в любом поле события.
- **Compose-файлы с контейнером ClickHouse закрепили 26.3 LTS** (`deploy/docker-compose.yml`,
  оба шаблона standalone, `deploy/docker-compose.deps.yml`) с коррекцией учёта памяти
  (§5.4.2). Установки, где override — локальная КОПИЯ шаблона (способ 1 §5.3.1), не
  затрагиваются: версия меняется только по процедуре §5.4.2.
  ⚠️ Стек, подключающий шаблон напрямую через `-f` или `COMPOSE_FILE` —
  `deploy/docker-compose.standalone.override.yml` (способ 2 §5.3.1, в том числе вместе с профилем
  малой памяти) или `deploy/docker-compose.ha.standalone.override.yml`, — получит ClickHouse 26.3
  при первом же пересоздании контейнера `clickhouse` (например, `up -d --build` без списка
  сервисов). **Перед обновлением такого стека сделайте бэкап тома** по шагу 1 §5.4.2 — или
  закрепите прежний образ отдельным `-f`-файлом (§5.4.2, «Стек, где версия приходит из
  репозитория»). То же относится к **Варианту A** (`deploy/docker-compose.yml`): версия
  закреплена и в нём.
  ⚠️ **Откат релиза** для такого стека вернёт шаблону `24-alpine` поверх тома, уже записанного
  26.3. Перед откатом закрепите `26.3.33.24-alpine` отдельным `-f`-файлом либо откатывайте и том
  (шаг 5 §5.4.2).

**Порядок выката: Receiver → Sender → Web**, командами с `--no-deps` из §9.1.5. Смешанные версии совместимы: протокол
Receiver↔Sender не менялся. Выигрыш от быстрого старта (§109.2) даёт новый Sender, ожидание
готовности (§109.3) — новый Receiver, поэтому первым обновляется Receiver: следующий за ним рестарт
Sender'а он уже переживает.

**Откат.** Схему откатывать не нужно: миграций нет. Ключ `ready_wait_ms` прежний код игнорирует.

### 9.1.7. Что изменится после обновления на §112

**Миграций нет, ключей `config.yml` нет, образы не меняются.** Меняется спецификация контейнеров:
у всех сервисов появляется `logging` с потолком 250 МБ (§5.4.3). Новые переменные `.env`
(`DOCKER_LOG_MAX_SIZE`, `DOCKER_LOG_MAX_FILE`) необязательны.

- **Потолок применяется только пересозданием контейнера.** Пересоздание удаляет старый файл лога
  вместе с каталогом контейнера: место освобождается сразу (на бою — 1.2 ГБ у nginx), но история
  `docker logs` до этого момента пропадает. Нужна — сохраните заранее:
  `docker compose logs --no-color --timestamps nginx > nginx-before-112.log`.
- ⚠️ **Приложение обновляйте ТОЛЬКО с `--no-deps`:**

  ```bash
  docker compose up -d --build --no-deps web receiver sender
  ```

  Штатная команда §9.1 без `--no-deps` здесь не годится: у `receiver`, `sender` и `web` в
  `depends_on` стоят `postgres`, `redis`, `kafka`, а их спецификация в этом релизе тоже изменилась
  (`logging`), и compose пересоздаст их заодно — внезапный простой брокера и, на стеке с
  PostgreSQL в контейнере, всей шины. Проверено: зависимость с изменившимся только `logging`
  пересоздаётся при `up -d <зависимый сервис>` и не трогается с `--no-deps`.
- **Сервисы приложения получат потолок сразу. Зависимости останутся без потолка**, пока их не
  пересоздать. Сделайте это отдельно, в тихое время:

  ```bash
  docker compose up -d --no-deps --wait prometheus redis   # секунды: Redis — кеш и сессии (с appendonly — вход в панель не сбрасывается)
  docker compose up -d --no-deps --wait kafka              # брокер недоступен до минуты: async-приём ждёт или отвечает ошибкой
  docker compose restart sender                            # ОБЯЗАТЕЛЬНО после Kafka — см. ниже
  # только если включён профиль nginx (§5.4.1) или пары реплик (§5.5) — вход недоступен секунды:
  docker compose up -d --no-deps --wait nginx
  ```

  ⚠️ **После пересоздания Kafka перезапустите Sender.** Consumer Sender'а (kafka-go) после
  рестарта брокера иногда зависает: остаётся в consumer-группе, но не читает `nexus.async`, и
  очередь копится до перезапуска Sender'а. На стенде так случилось в одном прогоне из двух.
  До §113 собственная метрика `nexus_kafka_lag` при этом показывала 0; с §113 она берётся из
  брокера и растёт, как столбец `LAG` ниже. Сообщения не теряются: после `restart sender` (вход в
  группу — до минуты) очередь разбирается. С §113 Sender восстанавливается и сам: сторож
  пересоздаёт зависший reader через `kafka.consumer.stall_after_sec` (2 мин) + до 30 с (§9.1.8), и
  `restart sender` остаётся страховкой — если `LAG` не начал убывать за 3 минуты. Проверка по
  брокеру — столбец `LAG` должен уйти в 0:

  ```bash
  docker compose exec -T -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-consumer-groups.sh \
    --bootstrap-server localhost:9092 --describe --all-groups
  ```

  (`-e KAFKA_OPTS=` обязателен: иначе CLI наследует JMX-агент брокера §75 и падает с
  «Address in use».) Это свойство любого рестарта Kafka, не только этого релиза.

  ⚠️ `nginx` указывайте **только** на стеке, где он уже работает: явное имя сервиса включает его
  профиль, и на одиночном стеке без балансировщика команда подняла бы nginx и упёрлась в
  «port is already allocated» на 8000. На стеке с PostgreSQL в контейнере пересоздайте так же
  `postgres` (`up -d --no-deps --wait postgres`, секунды): панель и API, читающие базу, на это
  время отвечают ошибкой.
- **`docker compose up -d` без списка сервисов** пересоздаёт весь стек разом, включая Kafka, — то
  же окно 30–60 с.
- **Локальная копия шаблона в корне** (способ 1 §5.3.1: `docker-compose.override.yml`, скопированный
  из `deploy/docker-compose.standalone.override.yml`) обновлением не меняется, и её контейнер
  `clickhouse` останется без потолка. Добавьте в сервис `clickhouse` копии

  ```yaml
      logging:
        driver: json-file
        options:
          max-size: ${DOCKER_LOG_MAX_SIZE:-50m}
          max-file: "${DOCKER_LOG_MAX_FILE:-5}"
  ```

  и пересоздайте его (`docker compose up -d --no-deps clickhouse` — логи недоступны на время
  рестарта ClickHouse), либо перейдите на подключение шаблона через `-f`/`COMPOSE_FILE` (способ 2).
  Копиям, которые только правят существующие сервисы (порты, лимиты, профили, — как боевой
  override с postgres/receiver/sender/web), ничего делать не нужно.
- **Проверка** — команда `docker inspect` из §5.4.3: `map[]` у контейнера = он ещё не пересоздан.

**Откат.** Схему откатывать не нужно. `images.sh rollback --apply` пересоздаёт только приложение
(`--no-deps`), зависимости сохраняют потолок. Прежние compose-файлы потолка не задают: после
`git checkout` прежнего тега спецификация уже пересозданных зависимостей разойдётся с файлом, так
что и там приложение перезапускайте с `--no-deps`, иначе compose пересоздаст Kafka заодно.
Переменные `DOCKER_LOG_*` прежний код игнорирует.

### 9.1.8. Что изменится после обновления на §113

**Миграций нет.** Обновляются Sender и Web (порядок любой), а вместе с ними — правила алертов и
дашборды Grafana.

- **Новые ключи `config.yml`** (`sender.paused_sweep.backstop_sec`, `continuous`,
  `kafka.consumer.stall_after_sec`) — со значениями по умолчанию, править не нужно; смысл и
  ограничение на `retention.ms` — в §4.3 у топика `nexus.async.paused`.
- **Сторож зависшего consumer'а** (`kafka.consumer.stall_after_sec`, 120 с; `0` — выключен;
  на бою задаётся `KAFKA_STALL_AFTER_SEC` в `.env`, затем `docker compose up -d sender`). Если
  на партиции reader'а Sender'а стоит lag, committed не двигается, а сам reader ждёт в fetch дольше
  порога, reader пересоздаётся (без потерь, at-least-once): в логе Warn `kafka consumer stalled:
  recreating reader` (у проходных reader'ов очереди паузы и DLQ — `kafka pass reader reads
  nothing…`), метрика `nexus_kafka_consumer_restarts_total{group,reason}`. Рестарт Sender'а после
  пересоздания Kafka (§9.1.7) — теперь страховка. Reader'ы получают `client.id`
  `<группа>-<реплика>-<номер>-g<поколение>` — его видно в `kafka-consumer-groups.sh --describe
  --members` (столбец `CLIENT-ID`); раньше у всех был общий client.id kafka-go.
- **`nexus_kafka_lag` берётся из брокера** (`ListOffsets − OffsetFetch`), а не из статистики
  reader'а kafka-go. Метка `partition` вместо `-1` несёт реальный номер партиции: история до
  выката остаётся старыми рядами, графики за окно, захватившее выкат, покажут оба набора. Реплики
  Sender'а публикуют одинаковые значения — суммировать без `max by (group, topic, partition)` нельзя.
- **KPI lag на страницах «Обзор» и «Мониторинг Kafka» — только основная группа** (`nexus.async`).
  Очередь узлов на паузе и DLQ туда больше не входят: это отложенная работа, а не отставание
  Sender'а (06.10.2026 очередь узла на паузе подняла баннер «Высокий lag» при здоровом потоке).
- **Алерты** (`deploy/prometheus.alerts.yml`): `NexusKafkaLagHigh` не учитывает группы `-paused` и
  `-dlq-reprocess`; новый `NexusPausedBacklogStuck` — очередь паузы не пуста 30 минут, а узлов на
  паузе нет. Prometheus перечитывает правила только рестартом:

  ```bash
  docker compose restart prometheus
  curl -s http://localhost:9091/api/v1/rules | grep -c NexusPausedBacklogStuck   # не 0
  ```
- **Счётчики исходящих без откладываний паузы.** Повторный перенос сообщения в хвост очереди паузы
  — теперь `nexus_paused_requeued_total`, а не `nexus_requests_total{status="paused"}`; первое
  откладывание по-прежнему считается там. Панель, алерт `NexusNodeHighErrorRate` и дашборды
  отбрасывают `status="paused"` из исходящих, поэтому и история до выката пересчитывается: на бою
  «consumed» за дни инцидента упадёт примерно в 100 раз — это не потеря трафика. «Топ продюсеров»
  на странице Kafka теперь только по async-трафику.
- **Дашборды нужно переимпортировать**: `deploy/grafana/nexus.json`, `nexus-kafka.json` и
  `nexus-nodes.json` (uid те же — импорт обновит существующие). На `nexus-kafka.json` очереди
  паузы и DLQ вынесены на отдельную панель «Deferred queues».

**Откат.** Схему откатывать не нужно. Прежний код публикует lag со старой меткой `partition="-1"`,
а новые правила с ним работают (фильтр по `group` в нём есть); прежние правила с новым кодом снова
поднимут `NexusKafkaLagHigh` на очередь паузы. Исключение — `NexusPausedBacklogStuck`: прежний Sender
не публикует `nexus_paused_nodes`, и при непустой очереди паузы алерт может сработать ложно. Поэтому
после `git checkout` прежнего тега — `docker compose restart prometheus`: правила вернулись вместе с
деревом, но Prometheus перечитывает их только рестартом.

### 9.1.9. Что изменится после обновления на §114

**Миграций нет, ключей `config.yml` и переменных `.env` нет.** Обновляются Sender и Web (порядок
любой) и правила алертов.

- **Новая метрика `nexus_kafka_commit_errors_total{group}`** (Sender) — commit'ы офсетов, которые
  брокер отверг. Ряд каждой группы появляется нулём сразу после старта.
- **Сторож зависшего consumer'а (§113.6) не трогает дочитавший reader.** Если reader получил всё
  до конца лога, а committed стоит, — брокер отвергает commit, и перезапуск дал бы только повторную
  доставку. Вместо перезапуска — Warn `kafka commit stuck: reader caught up …` (не чаще раза в 5
  минут на группу). Reader, у которого есть непрочитанное, перезапускается как раньше. Проходные
  reader'ы (очередь паузы, DLQ) пересоздаются не чаще раза в 5 минут.
- **Новый алерт `NexusKafkaCommitFailing`** — ошибки commit группы идут дольше 10 минут. Prometheus
  перечитывает правила только рестартом:

  ```bash
  docker compose restart prometheus
  curl -s http://localhost:9091/api/v1/rules | grep -c NexusKafkaCommitFailing   # не 0
  ```

- **Страница Kafka не ждёт мёртвый брокер (Web).** Каждое чтение брокера ограничено 3 с (обход
  топиков — 10 с), неудача кешируется в Redis на те же 30 с, что и удачный ответ: `GET
  /api/kafka/overview` при недоступном брокере отвечает за ≈3 с, а не за десятки секунд. На
  странице — баннер «Брокер Kafka ответил не на все запросы» (reason `broker_unreachable`),
  «отложено: —» вместо нуля и «список топиков недоступен» вместо «Топиков нет». После
  восстановления брокера страница до 30 с может показывать «не ответил» — это кеш. Ключи кеша
  сменились на `v2:…`: старые истекут сами, реплики Web разных версий друг другу не мешают.
  Вкладка, открытая до выката, до перезагрузки показывает новый баннер сырым ключом
  `kafka.health.broker_unreachable.title` — достаточно обновить страницу. Таблица топиков, которая
  постоянно пишет «брокер не ответил» при живом брокере, — обход не укладывается в 10 с (общий
  кластер с сотнями пар «группа × топик»): Warn `kafka broker read failed` с `key=v2:topics` в логе
  Web; ключа конфига для бюджета нет.
- **«Проверить подключение» (`POST /api/kafka/test`) пингует брокеры запросом `ApiVersions`.**
  Раньше — `Metadata`, которую kafka-go отдаёт из кеша, и остановленный брокер отвечал «OK».
- **Lag посторонних consumer-групп в таблице топиков — только по партициям с сохранённой
  позицией.** Партиции без commit показываются на плашке группы («без commit: N парт.»), их lag
  не считается: раньше он считался от начала топика и раздувал lag отладочных групп. У групп
  Nexus lag не изменился.

**Runbook: брокер отвергает commit (`NexusKafkaCommitFailing`, в логе Sender'а `commit offset
failed` / `clog-retry commit failed` / `paused sweep commit failed` / `dlq reprocess commit
failed`).**

1. **Sender не перезапускать.** Доставка при этом идёт — не сохраняются только позиции. Рестарт
   перечитает всё после последнего удачного commit (приёмники получат повторы), а если не пишется
   `__consumer_offsets`, новый участник не войдёт в группу: ребаланс пишет туда же, и группа
   остановится целиком. Сторож §113.6 по той же причине такой consumer не перезапускает
   (в логе Warn `kafka commit stuck`).
2. Проверить топик позиций — ISR против `min.insync.replicas`:

   ```bash
   # -e KAFKA_OPTS= — без JMX-агента брокера: иначе CLI упадёт на занятом порту агента
   docker compose exec -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-topics.sh \
     --bootstrap-server localhost:9092 --describe --topic __consumer_offsets | head -5
   docker compose exec -e KAFKA_OPTS= kafka /opt/kafka/bin/kafka-configs.sh \
     --bootstrap-server localhost:9092 --entity-type topics --entity-name __consumer_offsets --describe
   ```

   `Isr` короче `min.insync.replicas` — запись в топик позиций может не проходить (Kafka 3.5
   отвергает commit с `NOT_ENOUGH_REPLICAS`; на 3.9 топик-уровневый `min.insync.replicas` commit не
   блокировал — поэтому смотрите и остальное). Затем — место на диске брокера (`df -h` тома Kafka),
   лог брокера (`docker compose logs --tail=200 kafka`) и текст ошибки в строке Sender'а
   `commit offset failed`: код ответа брокера называет причину.
3. После восстановления commit'ы возобновляются сами: позиции догоняют последнее доставленное,
   алерт гаснет через ~5 минут. Рестарт Sender'а после этого не нужен.

### 9.1.10. Что изменится после обновления на §115

**Миграций нет.** Обновляется только Web. Новые ключи `config.yml` — секция `web.logs_export`
(§7.3, все со значениями по умолчанию) и переменные `.env` `LOGS_EXPORT_MAX_ROWS`,
`LOGS_EXPORT_MAX_BYTES` (необязательны — без них действуют дефолты 50 000 и 100 МиБ).

- **Иконка вкладки браузера.** Вместо пустого документа — знак Nexus. Вкладка, открытая до
  выката, может показывать старую иконку из кеша браузера до перезагрузки.
- **Кнопка «Выгрузить» на вкладке «Логи»** (рядом со «Сбросить» в панели фильтров) открывает
  форму выгрузки журнала в `.xlsx` по фильтрам вкладки: оценка объёма, выбор числа строк, тела
  по галке. Доступна всем ролям, только из браузера: `GET /api/nodes/{id}/logs/export.xlsx` и
  `/logs/export/estimate` по API-токену отвечают 403.
- **Нагрузка на ClickHouse.** Отбор — top-N ключей по лёгким колонкам, затем строки батчами по
  ID в узком окне (одна-две гранулы на батч, в том числе на внешних таблицах §64). Полнотекстовый
  поиск без периода остаётся дорогим и упирается в `query_timeout_sec`.
- **В журнале аудита** появится действие `node.logs_export`.

### 9.1.11. Что изменится после обновления на §117

**Миграция 0044** удаляет из журнала отказов (§94) группы и сэмплы, в пути которых лежит открытый
секрет токена Telegram-бота (`bot<id>:<secret>` у passthrough-узлов, §39). **Необратимо**: down
ничего не восстанавливает. Теряется только история таких групп — они пересоберутся из следующих
отказов уже с маской `bot<id>:***`. Таблица маленькая (≤ 20 000 групп), миграция мгновенная.

**Миграция 0046** делает то же для слога команды: прежний Receiver резал адрес на слог и путь без
маски, и токен в первом сегменте короткой формы (`/api/v1/request/bot<id>:<secret>/sendMessage`)
оседал в `team_slug` — в «Отказах» такая группа видна как «команда не опознана». Тоже необратимо.
Посмотреть заранее, есть ли такие группы:
`SELECT count(*) FROM rejected_groups WHERE team_slug ~* 'bot[0-9]+:[a-z0-9_-]{20,}';`

**Миграция 0045** добавляет `rejected_groups.node_id UUID NULL` — узел, к которому относится
отказ. Аддитивная (§74.2), мгновенная, без внешнего ключа. Узел пишет новый Receiver при каждом
отказе после резолва; группы, накопленные до обновления, получают узел при следующем отказе — до
этого у них в «Отказах» нет ссылки на узел.

**Порядок выката: сначала Receiver.** Миграции применяет первый стартовавший `receiver` (или
`web`). Маскирует путь и пишет узел новый Receiver: пока работает старый, он снова пишет секрет в
новые группы (их вычистит только следующая такая миграция) и не пишет узел. Поэтому Receiver
обновляется первым, Web — после. Новый Receiver сам применяет миграции до приёма запросов, так
что на схеме без 0045 он не работает.

В CSV-выгрузке «Отказов» появляется последняя колонка `node` — текущий путь узла отказа.

### 9.1.12. Что изменится после обновления на §118

**Миграций и новых ключей `config.yml` нет.** Обновляются Sender и Receiver (порядок любой).

- **Получатели видят новый заголовок `X-Nexus-Id`** в каждом запросе шины: это ID записи лога
  доставки, одинаковый на всех повторах одного сообщения. По нему получатель может отсеивать
  повторы. Одноимённый заголовок клиента (если узел его пробрасывает) заменяется значением шины.
- **Остановка Sender'а больше не обрывает async-доставку посреди запроса.** Чтение очередей
  прекращается сразу, а доставки в полёте доигрываются и коммитятся под потолком
  `shutdown.timeout_sec` (30 с). Параллельно идёт `GracefulStop` gRPC, поэтому общее время
  остановки растёт не больше чем на 5 с — и только если потолок достигнут (короткое ожидание выхода
  оборванных доставок). Доставка дольше потолка обрывается, как раньше, и после старта уходит снова.
  В логе Sender'а видно `async consumer: draining in-flight deliveries`, а при обрыве —
  `drain ceiling reached`.
- **`stop_grace_period: 45s`** теперь задан receiver/sender/web во всех compose-файлах (раньше —
  только в HA-профиле). В одиночном стеке Docker больше не убивает сервис через 10 с посреди
  дренажа. Значение применяется только при пересоздании контейнера (`up -d`); `restart` его не
  подхватывает. Своё значение должно быть больше `drain_sec + timeout_sec` — это проверяет
  `tests/deploy`. 45 с покрывают обычную остановку; худший случай — потолок достигнут (5 + 30 + 5 с)
  и ClickHouse медленно принимает сброс логов (до 15 с) — 45 с может не хватить, и SIGKILL оборвёт
  сброс. Если на сервере бывают доставки дольше 30 с, поднимите `stop_grace_period` в локальном
  override до 60–70 с.
- RabbitMQAsync без AMQP `message_id`: ID в заголовке Kafka и ID конверта теперь совпадают.

### 9.1.13. Что изменится после обновления на §116

**Миграций схемы и новых ключей `config.yml` нет.** Пересобираются все три сервиса (Go 1.27.4,
образ сборки `golang:1.27.4-alpine` Docker скачает сам). Главное — PostgreSQL: с 1.42.0 минимальная
версия **16**, образ стека закреплён `postgres:16.16-alpine`. Что делать, зависит от того, где
работает база (`./scripts/deploy/pg_dump.sh --check` печатает режим):

| Где база | Что делать |
|---|---|
| нативная служба хоста (PostgreSQL 12, режим `native`) | перенос кластера в контейнер стека — отдельный шаг окна обновления, §5.4.4. Без него код 1.42 работает и на 12, но следующие релизы могут использовать синтаксис 13–16 |
| контейнер `postgres` этого стека (режим `docker`) | минорное обновление 16.x → 16.16 на прежнем томе, дамп не нужен. В одиночном стеке `docker compose up -d … web receiver sender` **сам пересоздаёт** контейнер `postgres` как зависимость (сменился образ) — база недоступна несколько секунд. Чтобы это не случилось посреди выката, сделайте отдельным шагом до него: `docker compose pull postgres && docker compose up -d postgres`. Пары §93: `rolling.sh` зависимости не трогает (`--no-deps`), поэтому шаг `up -d postgres` обязателен, иначе контейнер останется на прежней 16.x до первого `docker compose up -d` без имён сервисов |
| внешний сервер (вариант B, управляемый PostgreSQL) | проверить версию: `SELECT version();` — не ниже 16. Ниже — сначала обновить сервер, затем Nexus |

**Перенос нативной базы — отдельным этапом до обновления кода (рекомендуется).** Код 1.41.x
работает на PostgreSQL 16, поэтому базу можно перенести, не меняя Nexus, и обновить код позже —
тогда сбой однозначно указывает, база это или код. Этап 1: `./scripts/deploy/images.sh tag` (ДО
checkout — версию он берёт из `git describe`), `git checkout v1.42.0` **без сборки** (скрипт
переноса и закреплённый образ 16.16 есть только в новом теге, а `nexus-*:latest` остаются
прежними), перенос по §5.4.4, затем вместо его шага 7 —
`docker compose up -d --no-build receiver sender web` (+ `nginx`): поднимается прежняя версия,
`/api/version` её и покажет. Откат этапа 1 — только база (§5.4.4, «Откат базы»), код тот же.
Этап 2 — обычное обновление на базе в контейнере, но **`images.sh tag` не повторять**: дерево уже
на новом теге, и скрипт пометил бы прежние образы новой версией — откат стал бы ложным (образы
сохранены на этапе 1; явная версия — `images.sh tag 1.41.1`).

**Откат кода** на 1.41.x от места базы не зависит. Дерево 1.41.x описывает базу плавающим
`postgres:16-alpine`: если после отката выполнить `docker compose up -d` без имён сервисов,
контейнер базы пересоздастся этим тегом (минорная версия 16.x, том совместим).

- **Sentry:** события из логов строит логгер `vsilchenkov/logging` v1.8.0 (а не `sentry-go/slog`,
  который с v0.48 событий не создаёт). Контракт события прежний; после выката стоит убедиться, что
  ошибки по-прежнему доходят в Sentry.
- **CI:** golangci-lint v2.15.0 ставится `go install`, Node 22, trivy 0.76.2 — на сервер не влияет.

### 9.1.14. Что изменится после обновления на §119

**Миграция 0047** добавляет в `nodes` колонку `breaker_ignore_internal_errors BOOLEAN NOT NULL
DEFAULT false` — флаг узла «Не считать ответ 500 отказом защиты». Миграция аддитивная (§74.2),
мгновенная: значение по умолчанию записывается в каталог, таблица не переписывается. Все узлы
получают `false`, то есть прежнее поведение: ответ 500 открывает защиту, как раньше.

**Порядок выката: Receiver → Sender → Web** — как у §107 (§9.1.5), по той же причине: миграцию
применяет первый стартовавший `receiver` (или `web`), а новый Sender читает колонку при разборе
async-сообщений и на старой схеме падал бы на каждом из них. Команды — те же, что в §9.1.5, с
`--no-deps`; профиль двух реплик — `./scripts/deploy/rolling.sh --services "receiver sender web"`.
Смешанные версии:

| Сочетание | Поведение |
|---|---|
| новый Receiver, старый Sender | флаг старый Sender не знает — ответ 500 по-прежнему открывает защиту |
| новые Receiver и Sender, старый Web | флаг выключен у всех узлов, включить его нечем: форма старая. Старый Web при сохранении узла колонку не трогает, включённый флаг не сбрасывается |
| старый Receiver, новый Sender | так выкатывать нельзя: схема без 0047, если её не применил Web. Sync-запросы старый Receiver шлёт без флага — Sender считает 500 отказом, как раньше |

Кеш конфига узла в Redis (300 с) сбрасывать не нужно: запись, сделанная до обновления, без нового
поля читается как `false`, а после её истечения значение берётся из PostgreSQL.

**После выката на бою** (команда `mcp`): включить «Не считать ответ 500 отказом защиты» на узлах,
ведущих в публикации 1С (`vika_lrn`, `vika_dev1`…`vika_dev6`, `vika_calc`, `it_upr-dev`, `fiscal-pp`,
`hrm_dev`, `price_upload_pp` и другие публикации 1С): публикация отвечает 500 на ошибку в запросе
клиента, и серия таких ответов открывала защиту всего узла. 502/503/504, отказ соединения, DNS и TLS защиту
по-прежнему открывают. Проверка через сутки — в «Ошибках» этих узлов нет `circuit_breaker_open`
после ответов 500.

**Что ещё изменится в поведении** (без настройки):

- **Строка запроса уходит получателю как пришла** — побайтно, в порядке клиента, без перекодирования
  `%20` в `+` и `$`/`'` в `%XX`; пары с `;` и `?wsdl` больше не теряются. Вырезаются только
  служебные параметры режима узла. Получатели, которые до сих пор работали «благодаря» пересборке
  (например, ждали отсортированные ключи), увидят строку клиента — так и задумано.
- **Колонка журнала `parameters`** хранит эту же строку. Маски §95 и сохранённые фильтры, которые
  рассчитаны на `+` и `%24`, проверить после выката. Записи, сделанные до обновления, остаются в
  прежнем виде: их повтор уходит с `+`, для 1С строку надо исправить в окне повтора.
- **Отбитый открытой защитой запрос** получает `{"error":"circuit breaker open"}`,
  `Content-Type: application/json` и `Retry-After` (секунды до пробного запроса) вместо пустого 503.
  Собирает их Sender, поэтому заметно после выката Sender'а.
- **Пробный запрос защиты у узлов с флагом «Не считать таймаут отказом защиты» (§107.3)**: если
  проба получает таймаут ответа, защита теперь закрывается. Раньше она оставалась полуоткрытой и
  отбивала весь трафик узла 503 до 10 минут. С новым флагом так же ведёт себя проба с ответом 500.

**Откат.** Схему откатывать не нужно (§10.2): прежний код колонки не читает. `--migrate-down 1`
удаляет колонку, и значения флага теряются (см. §10.6).

### 9.2. Готовые образы из registry — больше не используется

Раньше образы публиковались GoReleaser'ом в GitLab Container Registry по тегу `v*`, и прод
тянул их (`build:` → `image:` через override `deploy/docker-compose.registry.yml`). От этого
**отказались**: сборка Docker-образов в CI требовала DinD/buildx/docker.io-auth на раннере и
нестабильно работала. Деплой теперь — **сборкой из исходников на сервере** (§9.1). Registry,
override-файл и переменная `VERSION` в `.env` для этого не нужны.

### 9.3. Переход на новую мажорную версию

1. Прочитать [CHANGELOG.md](./CHANGELOG.md) на предмет breaking-changes и новых миграций.
2. Снять дамп PostgreSQL и (при критичности) бэкап ClickHouse.
3. Применить миграции контролируемо: `... run --rm web --migrate-up` **до** перезапуска
   сервисов под нагрузкой.
4. Перекатить сервисы (§9.1).
5. Проверить `/health` всех трёх сервисов и вход в UI.

### 9.4. Откуда берётся версия (git → ldflags)

Версия вшивается в бинарь **на сборке** из `git describe --tags --always --dirty` — в Docker
внутри builder-стейджа (`deploy/docker/*.Dockerfile`, нужен `.git` в контексте), локально
через блок `version` в Makefile. `git describe` срезает ведущий `v` (тег `v1.0.0` → версия
`1.0.0`). Поэтому для корректной версии на проде нужен **checkout тега с `.git`** перед
`docker compose up -d --build`. `cmd/{web,receiver,sender}/versioninfo.json` содержат только
fallback-маркер `0.0.0-dev` (сборка совсем без git) и вручную не бампятся; `web-ui/package.json`
к `/api/version` отношения не имеет.

> **Суффикс `-dirty` (например `1.0.0-dirty`).** `git describe --dirty` дописывает `-dirty`, если
> на момент сборки в рабочем дереве есть **незакоммиченные изменения отслеживаемых файлов** (staged
> или unstaged; untracked-файлы не считаются). Так как образ собирается из текущего checkout'а
> (`COPY . .` копирует дерево как есть), любая локальная правка на сервере уедет в версию образа —
> и `/api/version` перестанет соответствовать тегу. **Перед `--build` дерево должно быть чистым:**
> собирай из свежего detached-checkout тега и проверяй `git status --porcelain` (должно быть пусто).
> Частый самострел — пересборка генерируемых, но отслеживаемых файлов (`docs/` через `make swagger`,
> `internal/web/static/` через `make build-ui`) без коммита: закоммить их до сборки.
>
> **Ложный `-dirty` при чистом `git status` на сервере.** `git describe`, в отличие от
> `git status`, **не освежает** stat-кэш индекса. После `COPY . .` у файлов в Docker-слое новые
> `mtime`/`inode`, и `git describe --dirty` без refresh принимает неизменённое дерево за грязное —
> версия уезжает как `v1.2.0-dirty`, хотя на хосте `git status` чист. Поэтому в
> `deploy/docker/*.Dockerfile` перед `git describe` стоит `git update-index -q --refresh` (он
> сверяет содержимое и обновляет stat-кэш; реальная грязь по-прежнему даёт `-dirty`). Если правишь
> эти Dockerfile — **не выкидывай** строку с `update-index`, иначе ложный суффикс вернётся.

### 9.5. Выпуск новой версии (тег → сборка на сервере)

**Коротко — три шага.** Версия = git-тег; деплой = пересборка на сервере из этого тега
(образы в CI/registry не собираются, §9.2).

```bash
# 1. Рабочая машина: слить релизный код dev → master и поставить тег.
git switch master
git merge --no-ff dev
git push origin master
git tag -a v1.0.0 -m "Release 1.0.0"        # тег на коммите master
git push origin v1.0.0                      # CI прогонит test/lint/build (валидация)

# 2. Прод-сервер: сохранить текущие образы, подтянуть тег и пересобрать.
cd nexus
./scripts/deploy/images.sh tag              # §74.5: nexus-*:latest → nexus-*:<текущая версия>
git fetch --tags
git checkout v1.0.0                         # checkout С .git — нужен для git describe
git status --porcelain --untracked-files=no # ДОЛЖНО быть пусто — иначе версия уедет как "-dirty" (§9.4).
                                           # Untracked (дамп БД, логи) версию не портят — их не проверяем
docker compose up -d --build web receiver sender         # Вариант C (корневой compose)
#   A: docker compose -f deploy/docker-compose.yml up -d --build web receiver sender
#   B: docker compose -f deploy/docker-compose.app.yml up -d --build

# 3. Проверка.
curl -s http://localhost:8000/api/version    # → {"version":"1.0.0"}
```

> Тег `v*` запускает в CI обычные test/lint/build (валидация кода), но **не** собирает
> образы — их собирает сам сервер при `--build`. Откат — `./scripts/deploy/images.sh rollback
> <прежняя версия>` (секунды, без сборки; §10.1).

Полный чек-лист (пример — `1.0.0`, Вариант C, внешний ClickHouse):

**A. Подготовка релиза (рабочая машина):**

- [ ] Код проходит CI на `dev` (`make test`, `golangci-lint run`, `cd web-ui && npm run lint && npm run build`).
- [ ] Встроенный SPA пересобран и закоммичен (`make build-ui` → `internal/web/static/`), если менялся `web-ui/`.
- [ ] Обновлён [CHANGELOG.md](./CHANGELOG.md) (фичи/фиксы/breaking-changes, список миграций).
- [ ] **В CHANGELOG есть строка «Откат» (§74.6)** — сколько миграций откатывать и что теряется.
      Считает `python scripts/release/rollback_info.py <прежний-тег> <новый-тег>`. Заодно
      проверить, что релиз не нарушает контракт схемы §74.2 (только аддитивные миграции;
      удаление/переименование колонки — через два релиза): если нарушает, откат кода без отката
      схемы невозможен, и это пишется в CHANGELOG явно.
- [ ] **Релиз меняет структуру CH-таблиц логов (новая/изменённая колонка в `RequiredLogColumns`)?**
      В описание релиза (секция CHANGELOG) ОБЯЗАТЕЛЬНО включён SQL для ручного запуска владельцами
      **внешних таблиц §64** (Nexus их не альтерит; имя `<db>.<table>` владелец подставляет сам) +
      примечание о поведении в деплой-окне. Образец — запись §67 (`client_host`).
- [ ] **Релиз содержит §69 (валидация схемы `target_url`)?** Проверить, нет ли на бою узлов с
      адресом без схемы — с версии §69 их сохранение, копирование и dry-run отдают 400, пока адрес
      не поправят вручную (автоматической миграции нет: `http` vs `https` не угадать):
      ```sql
      SELECT id, path, team_id, url_mode, target_url FROM nodes
      WHERE url_mode = 'static' AND target_url <> '' AND target_url !~* '^https?://';
      ```
      Пусто — деплой без последствий. Есть строки — поправить адреса до раскатки.
- [ ] Код слит в `master`: `git switch master && git merge --no-ff dev && git push origin master`.
- [ ] Поставлен и запушен тег `vX.Y.Z`: `git tag -a v1.0.0 -m "Release 1.0.0" && git push origin v1.0.0`.
      Версию в файлах поднимать НЕ нужно — её даёт git-тег при сборке (§9.0/§9.4).

**B. Подготовка прод-сервера (один раз):**

- [ ] Репозиторий склонирован **с `.git`** (нужен для `git describe` при сборке образов).
- [ ] В `.env` заданы реальные `CH_HOST/CH_PORT/CH_USER/CH_PASSWORD` внешнего ClickHouse и
      **обязательный** `ENCRYPTION_KEY` (32 байта base64, §2). `VERSION` не нужен (registry-путь убран).
- [ ] Кластер Kafka из 3+ брокеров? Подняты `KAFKA_TOPIC_REPLICATION_FACTOR=3` и `KAFKA_TOPIC_MIN_INSYNC_REPLICAS=2` (§2). На одном брокере — оставить дефолтные `1`/`1`.
- [ ] Используете дашборды панели / Telegram-алерты? Задан `PROMETHEUS_URL` (§21/§22).
- [ ] У CH-пользователя есть право создавать БД/таблицы (`nexus_<slug>`, §5.3).

**C. Раскатка:**

- [ ] **Перед обновлением с новыми миграциями** снят дамп PostgreSQL (`pg_dump`, §12) — страховка отката,
      в каталог `deploy/arc/` (исключён из git и из контекста сборки, см. `deploy/arc/README.md`).
- [ ] **Текущие образы сохранены под версионным тегом**: `./scripts/deploy/images.sh tag`
      (§74.5) — без этого сборка перетрёт `nexus-*:latest` и откат займёт время сборки.
- [ ] `git fetch --tags && git checkout v1.0.0`.
- [ ] `docker compose up -d --build web receiver sender` (Вариант C; для A/B — со своим `-f`).
- [ ] **Если релиз требует порядка сервисов** (в описании релиза это указано явно; например, §101 —
      Sender → Receiver → Web) — вместо команды выше сборка и `up -d` по одному сервису в заданном
      порядке (§9.1.4). HA-стек: `rolling.sh` катит `sender receiver web` сам.
- [ ] **Если релиз меняет образ брокера** (например, §75 — JMX-агент для размера топиков; в
      описании релиза это указано явно) — отдельным шагом `docker compose up -d --build kafka` в
      окне обновления: команда выше брокера не касается, а пересоздание контейнера означает
      простой Kafka 30–60 с (`requestAsync` в это время отвечает ошибкой).
- [ ] Миграции применились на старте `web`/`receiver` (в логах нет ошибок миграций, §8).

**D. Проверка:**

- [ ] `/health` всех трёх сервисов отвечает: `:8000` (web), `:8080` (receiver), `:9093` (sender).
- [ ] `GET /api/version` возвращает `1.0.0`; в футере SPA та же версия.
- [ ] Вход в UI под `admin` работает; ключевые сценарии (создание узла, sync/async-запрос,
      просмотр логов) проходят — при сомнениях сверьтесь с [docs/STAND_TESTING.md](./docs/STAND_TESTING.md).

> **Откат:** `./scripts/deploy/images.sh rollback <прежняя версия>` (§10.1). Схему откатывать
> только при нарушении контракта §74.2 и только образом НОВОЙ версии (§10.3).

**E. Публикация релиза в GitLab:**

CI по тегу собирает и проверяет код, но релиз в GitLab создаётся вручную (job `release` убран,
§9.0). Описание релиза — это то, что оператор читает перед выкатом, поэтому оно обязано нести
не только список изменений, но и **порядок обновления с сохранением текущих образов**: сервер
собирает образы сам, и пропущенный `images.sh tag` превращает откат из секунд в пересборку трёх
образов под нагрузкой.

```bash
# 1. Собрать описание: секция CHANGELOG этой версии + блок обновления/отката.
cp scripts/release/release_notes_template.md desc_1.0.0.md
#    сверху — секция CHANGELOG [1.0.0] (Added/Fixed/Changed + строка «Откат»);
#    в шаблоне подставить версии, заполнить «Особое в этом релизе» либо убрать раздел.

# 2. Создать релиз. Токен — PAT с правом api (gitlab.vozovoz.ru): GITLAB_TOKEN, иначе
#    пароль хоста из хранилища учёток git, которым идёт push (--check покажет «передан»).
python scripts/release/create_release.py v1.0.0 "v1.0.0" desc_1.0.0.md
```

- [ ] В описании есть блок **«Обновление»** с `./scripts/deploy/images.sh tag` ПЕРВЫМ шагом.
- [ ] В описании есть блок **«Откат»** с `images.sh rollback` и оговоркой про схему (§10).
- [ ] Строка «**Откат:** N миграций / без отката схемы» из CHANGELOG перенесена в описание —
      именно по ней оператор в аварии решает, нужен ли `--migrate-down` (§74.6).
- [ ] Если релиз требует **особого порядка обновления сервисов** (например, новое поле gRPC
      заполняет Sender, а читает Receiver — тогда Sender обновляется первым), это написано
      в разделе «Особое в этом релизе» явно. Умолчание здесь стоит одного неудачного выката.
- [ ] Если релиз добавляет **ключ `config.yml`** — он назван в описании: файл переносится на
      бой вручную, в git его нет (§2).
- [ ] Если релиз меняет **образ инфраструктуры** (брокер Kafka — §75 и подобные), в описании
      сказано: (а) что нужен отдельный шаг `docker compose up -d --build kafka` — штатная команда
      обновления его не затрагивает; (б) что это простой брокера 30–60 с (`requestAsync` отвечает
      ошибкой), то есть работа в окне; (в) **что проверить заранее** — доступность внешних
      артефактов сборки с прод-сервера (`curl -sI https://repo1.maven.org/maven2/`), иначе сборка
      упадёт уже в окне обновления; (г) **что проверить после** — `sizes_available: true` в
      `GET /api/kafka/topics` (или байты вместо «—» в колонке «Размер» на `/kafka`). Без пункта
      (г) фича не включается молча: сервисы обновлены, брокер прежний, и это выглядит как «в
      релизе ничего не завезли».

---

## 10. Откат на предыдущую версию

Полное ТЗ — [specs/sections/74-safe-rollback.md](./specs/sections/74-safe-rollback.md).
Здесь — процедуры для оператора.

**Главное в одном абзаце.** Откат кода и откат схемы — разные операции, и вторая нужна редко:
схема Nexus обратно совместима по контракту §74.2 (миграции только аддитивные, `SELECT *` в коде
нет), поэтому предыдущая версия кода спокойно работает на новой схеме. Сервис при этом стартует и
объявляет состояние логом уровня `error`, метрикой `nexus_pg_schema_ahead=1` и алертом
`NexusSchemaAheadOfBinary`. Схему откатывают **только** если релиз нарушил контракт (удалил или
переименовал колонку) — тогда и только тогда нужны шаги §10.3.

### 10.1. Быстрый откат кода (секунды, без сборки)

```bash
./scripts/deploy/images.sh list                  # какие версии сохранены на хосте
./scripts/deploy/images.sh rollback 1.20.2       # вернуть :latest на сохранённые образы
docker compose up -d --no-build --no-deps --force-recreate web receiver sender
#   (или сразу: ./scripts/deploy/images.sh rollback 1.20.2 --apply)
```

`--no-deps` обязателен (с 1.40.1 его ставит и `images.sh`): откат меняет только образы
приложения, а без флага compose пересоздаёт заодно зависимости из `depends_on`, чья спецификация
в файле разошлась с контейнером, — например, после релиза, менявшего `logging` (§9.1.7).

> **В профиле двух реплик (§5.5)** имена сервисов другие, а образ у пары общий — перезапускать надо
> реплики:
>
> ```bash
> NEXUS_RESTART_SERVICES="web-1 web-2 receiver-1 receiver-2 sender-1 sender-2" >   ./scripts/deploy/images.sh rollback 1.20.2 --apply
> ```

Затем — привести дерево в соответствие, чтобы следующая сборка шла от правильного кода:

```bash
git fetch --tags && git checkout v1.20.2
```

> **Порядок именно такой.** Сперва поднять сервис из сохранённого образа, потом чинить дерево:
> `git checkout` + `up -d --build` тоже работает, но это пересборка трёх образов (минуты), а
> `rollback` — перестановка тегов (секунды).

Если образ предыдущей версии на хосте **не сохранён** (шаг `images.sh tag` пропустили), остаётся
долгий путь: `git checkout <прежний тег>` → `docker compose up -d --build web receiver sender`.

### 10.2. Обычный случай: схему НЕ откатываем

После отката кода на схеме новой версии сервисы работают штатно. Признаки, что всё идёт как
задумано:

- в логе старта `web`/`receiver` — запись `postgres schema is newer than this build; starting
  anyway` с `db_version` и `binary_max_version` (она же уходит в Sentry);
- `nexus_pg_schema_ahead` = 1, через 15 минут поднимается алерт `NexusSchemaAheadOfBinary` —
  это напоминание, а не поломка;
- функциональность предыдущей версии работает полностью; данные, которые умела писать только
  новая версия (например, новые колонки), просто не заполняются.

Признак снимается сам, когда вы либо выкатите исправленную версию вперёд, либо откатите схему
по §10.3.

### 10.3. Откат схемы (только при нарушении контракта §74.2)

Нужен, если релиз удалял/переименовывал колонку или сужал `CHECK` — тогда старый код упадёт не на
старте, а на первом же запросе. Сколько миграций откатывать и что при этом теряется — строка
«Откат» в CHANGELOG выпускавшегося релиза.

**Инвариант: `--migrate-down` выполняется ОБРАЗОМ НОВОЙ ВЕРСИИ и ДО того, как `:latest` вернули
на старый образ.** Старый образ не знает миграций, которых у него нет, и отказывает с
`no migration found for version N` — оператор, начавший с отката образов, останется без
инструмента.

```bash
# 0. Дамп (если не снят перед обновлением) — down-миграции удаляют данные.
#    Скрипт сам определяет, где работает PostgreSQL (контейнер в этом стеке
#    или нативный сервис), и пишет в deploy/arc — каталог исключён и из git,
#    и из контекста сборки образов (см. deploy/arc/README.md).
./scripts/deploy/pg_dump.sh

# 1. Остановить ВСЕ три сервиса: работающий новый код обращается к колонкам,
#    которые down удалит.
docker compose stop web receiver sender

# 2. Откатить схему ОБРАЗОМ НОВОЙ ВЕРСИИ (:latest ещё не переставлен).
docker compose run --rm web --migrate-status          # текущая версия схемы
docker compose run --rm web --migrate-down 4          # N из строки «Откат» в CHANGELOG

# 3. Теперь вернуть код (§10.1) и поднять сервисы.
./scripts/deploy/images.sh rollback 1.20.2 --apply

# 4. Проверить.
curl -s http://localhost:8000/api/version
curl -s http://localhost:8000/health
```

Альтернатива шагу 2 — восстановить дамп, снятый **перед** обновлением: это надёжнее по данным,
но теряет всё, что накопилось в PostgreSQL после обновления (узлы, пользователи, аудит; логи в
ClickHouse не затрагиваются).

### 10.4. Оборванная миграция (`dirty`)

Если миграция упала на середине, сервис не стартует (`Dirty database version N`), и не работают
ни `up`, ни `down`:

```bash
# 1. Посмотреть, что успела сделать упавшая миграция:
docker compose exec -T postgres psql -U nexus -d nexus -c '\d+ <таблица>'
#    и сам файл migrations/NNNN_*.up.sql

# 2. Довести схему руками до состояния «до» или «после» этой миграции.

# 3. Объявить соответствующую версию (SQL при этом НЕ выполняется, §74.4):
docker compose run --rm web --migrate-force 28

# 4. Стартовать сервисы обычным образом.
```

### 10.5. Что при откате не трогается

- **ClickHouse** — колонки добавляются `ADD COLUMN IF NOT EXISTS … DEFAULT`, старый код пишет их
  подмножество. Откат CH-схемы не предусмотрен и не нужен. Исключение — релиз, менявший структуру
  логов у **внешних таблиц §64**: сверьтесь с CHANGELOG.
- **Kafka** — конверт async-сообщения JSON с `omitempty`, offsets консьюмер-групп сохраняются;
  сообщения, записанные новой версией, читаются старой.
- **Redis** — кеш конфига узла живёт 300 с и протухает сам. Если CHANGELOG релиза требует сбросить
  кеш (менялась семантика поля — так было в §50), удалите ключи: `redis-cli --scan --pattern
  'node:*' | xargs -r redis-cli del`.

### 10.6. Потери на down-миграциях (проверьте перед §10.3)

Не все `down` безобидны:

| Миграция | Что делает down |
| -------- | --------------- |
| `0014_rmq_async_node` | **удаляет узлы `RabbitMQAsync`** целиком, затем колонки `rmq_*`/`pull_*` |
| `0020_node_method_any` | падает, если остались узлы с методом `ANY` — сперва привести их к конкретному методу |
| `0024_nodes_timeout_600s` | ужимает `timeout_ms > 300000` до 300000 — завышенные таймауты узлов теряются |
| `0013_user_role_manager` | переводит всех `manager` в `viewer` |
| `0023`, `0025`, `0031`, `0032` | `DROP TABLE` — теряются избранное, история поиска, персональные периоды, реестр инстансов |
| `0026`, `0027`, `0028`, `0033` и прочие `ADD COLUMN` | удаляют только добавленную колонку (у `0033` — per-node настройки защиты узла; узлы возвращаются к глобальной политике) |
| `0034` | удаляет колонку `async_ack_spec` — настроенные шаблоны ответа приёма теряются, узлы возвращаются к `{"result":true,"id":…}`. Откатывать ПОСЛЕ возврата старого образа Receiver'а (см. §83 выше) |
| `0043` | удаляет колонки `sse_decline` и `breaker_ignore_timeouts` (§107) — флаги узлов теряются; подписка SSE снова висит до таймаута, таймаут снова открывает защиту |
| `0045` | удаляет колонку `rejected_groups.node_id` (§117) — «Отказы» снова без ссылки на узел; при повторном накате узел заполнится при следующем отказе группы. `0044` и `0046` в down ничего не восстанавливают (удалённые в up группы с секретом токена бота потеряны) |
| `0047` | удаляет колонку `breaker_ignore_internal_errors` (§119) — флаг узлов теряется; ответ 500 снова открывает защиту узла |

`python scripts/release/rollback_info.py <от-тега> <до-тега>` помечает такие миграции
автоматически (по `DROP TABLE`/`DROP COLUMN`/`DELETE FROM` в `*.down.sql`).

---

## 11. Запуск под Docker на Windows

На Windows используется **Docker Desktop** (WSL2-бэкенд). Команды `docker compose`
идентичны Linux — отличается только генерация `ENCRYPTION_KEY` и оболочка (PowerShell).

### 11.1. Полностью в Docker (все зависимости в контейнерах)

```powershell
# 1. Установить Docker Desktop и включить WSL2-интеграцию.
# 2. Подготовить секреты:
Copy-Item .env.example .env
#    Отредактируйте .env (пароли + ENCRYPTION_KEY). Сгенерировать ключ:
[Convert]::ToBase64String((1..32 | ForEach-Object { Get-Random -Maximum 256 }))

# 3. Поднять стек:
docker compose -f deploy/docker-compose.yml up -d --build

# 4. Bootstrap пароля admin:
docker compose -f deploy/docker-compose.yml run --rm web --set-admin-password 'СильныйПароль'

# 5. Проверка:
curl.exe http://localhost:8000/health
```

UI — `http://localhost:8000/`. Миграции применяются автоматически (§8).

### 11.2. Docker + внешние сервисы на Windows

Тот же `docker-compose.app.yml`, что и в §4. В `.env` укажите адреса внешних сервисов;
для сервисов, запущенных на самом Windows-хосте, используйте `host.docker.internal`:

```powershell
# .env (фрагмент):
#   PG_HOST=host.docker.internal
#   CH_HOST=host.docker.internal
#   REDIS_HOST=host.docker.internal
#   KAFKA_BROKERS=host.docker.internal:9092

docker compose -f deploy/docker-compose.app.yml up -d --build
docker compose -f deploy/docker-compose.app.yml run --rm web --set-admin-password 'СильныйПароль'
```

> Для разработки/отладки на Windows (поднять зависимости в Docker, а сами сервисы
> запускать под отладчиком VS Code) — см. [DEVELOPMENT.md](./DEVELOPMENT.md).

---

## 12. Бэкап и восстановление (кратко)

- **PostgreSQL** (критично — конфиг узлов, пользователи, секреты).

  **Штатный способ — `./scripts/deploy/pg_dump.sh`**: скрипт сам определяет, где работает база
  (контейнер сервиса `postgres` в этом compose-проекте или нативный сервис), обходит все три
  ловушки ниже, проверяет дамп на обрыв и пишет в `deploy/arc`. Разбор ниже нужен, если скрипт
  недоступен или что-то пошло не так — например `./scripts/deploy/pg_dump.sh --check` показал
  не тот режим (принудительно: `NEXUS_PG_MODE=docker|native`).

  **Если PostgreSQL НЕ в Docker** (нативный сервис — так был развёрнут бой до 1.42.0; с 1.42.0 он
  в контейнере стека, §5.4.4): `pg_dump` запускается
  с хоста, реквизиты берутся из `.env` (`PG_PORT` / `PG_USER` / `PG_DATABASE` / `PG_PASSWORD`;
  `PG_HOST` — намеренно нет, см. ловушку 2 ниже):

  ```bash
  cd /opt/nexus                     # каталог проекта, рядом с ним .env
  eval "$(grep -E '^PG_(PORT|USER|DATABASE|PASSWORD)=' .env)" && \
  env PGPASSWORD="$PG_PASSWORD" \
    pg_dump -h 127.0.0.1 -p "$PG_PORT" -U "$PG_USER" "$PG_DATABASE" \
    > deploy/arc/nexus_pg.sql
  ```

  Три ловушки, каждая из которых уже срабатывала на бою:

  1. **Реквизиты надо подтянуть из `.env` явно.** Оболочка файл не подхватывает, а `pg_dump` при
     пустых значениях молча берёт дефолты — роль и базу по имени ОС-пользователя — и падает с
     `FATAL: role "<логин>" does not exist`. `source .env` не подходит: в файле есть значения с
     пробелами без кавычек (`KAFKA_HEAP_OPTS=-Xmx1G -Xms1G`), оболочка выполнит их хвост как
     команду.
  2. **`PG_HOST` из `.env` брать нельзя.** Там записан адрес, по которому к базе обращаются
     КОНТЕЙНЕРЫ (`host.docker.internal`); с самого сервера это имя не резолвится —
     `could not translate host name "host.docker.internal" to address`. `pg_dump` запускается на
     хосте, поэтому хост локальный: `127.0.0.1` либо `-h /var/run/postgresql` (unix-сокет, если
     заходите под системным пользователем БД — тогда и пароль обычно не нужен).
  3. **Пароль передаётся через `env`, а не префиксом `PGPASSWORD=… pg_dump`.** Префикс стоит в
     начале длинной строки, его легко обрезать при копировании — и сбой выходит тихим: вместо
     ошибки просто запрос пароля (`Password:`), который выглядит как «он всегда спрашивает».
     С `env` та же потеря даёт `nv: command not found`, то есть видна сразу.

     Если пароль содержит `$`, кавычки или обратные кавычки, `eval` их съест — тогда прочитайте
     его отдельно, без интерпретации, и проверьте на невидимый CR (остаётся от Windows-редактора
     и даёт `FATAL: password authentication failed`):

     ```bash
     PGPASSWORD=$(grep -m1 '^PG_PASSWORD=' .env | cut -d= -f2- | tr -d '\r')
     printf '%s' "$PGPASSWORD" | od -c | tail -2     # хвост \r или неверная длина?
     ```

  **Пароль.** В команде выше он берётся из `.env` и передаётся `pg_dump` через `env` только на
  время вызова — вводить руками ничего не нужно, а в историю оболочки попадает имя переменной, а
  не значение. Это рабочий вариант по умолчанию. Альтернативы, если дампы снимаются регулярно или
  скриптом:

  1. **`~/.pgpass`** — пароль не нужно подставлять вообще. Формат строки
     `host:port:db:user:password`, значение берётся из `.env`, в историю не попадает:

     ```bash
     eval "$(grep -E '^PG_(PORT|USER|DATABASE|PASSWORD)=' .env)"
     umask 077
     echo "127.0.0.1:$PG_PORT:$PG_DATABASE:$PG_USER:$PG_PASSWORD" >> ~/.pgpass
     chmod 600 ~/.pgpass
     ```

     Права строго `600`: при более широких PostgreSQL **молча игнорирует файл**, и запрос пароля
     вернётся — это самая частая причина «`.pgpass` не работает».

  2. **Через системного пользователя `postgres`** — пароль не нужен вовсе (локальный сокет,
     `peer`-аутентификация в `pg_hba.conf`):

     ```bash
     sudo -u postgres pg_dump nexus > deploy/arc/nexus_pg.sql
     ```

  **Версия клиента должна быть не ниже версии сервера** (минимальная поддерживаемая версия
  сервера — 16): `pg_dump` более старой мажорной версии откажется работать с новой базой,
  обратное — допустимо. В docker-режиме клиент берётся из того же образа, что и сервер.

  **Если PostgreSQL в Docker** (варианты A/C — контейнер `postgres` в этом же стеке: бой с 1.42.0,
  dev-стенд, тестовые установки):

  ```bash
  docker compose exec -T postgres pg_dump -U nexus nexus > deploy/arc/nexus_pg.sql
  ```
- **`ENCRYPTION_KEY`** — храните в защищённом месте, **вместе с бэкапом БД**. Им зашифрованы
  креды узлов (`auth_credentials`, `incoming_auth_credentials`, `rmq_password`) и секреты
  настроек приложения (DSN Sentry, пароли ClickHouse и SMTP, токен Telegram-бота, §90.1) —
  без ключа дамп восстанавливается, но все эти значения придётся вводить заново.

  **Ротация ключа** (§90.4) — процедура целиком, порядок обязателен:

  1. Снимите дамп PostgreSQL (см. выше). Ротация переписывает значения на месте.
  2. `make rotate-encryption-key OLD_KEY=<старый> NEW_KEY=<новый>` — перешифровывает три
     секретные колонки `nodes` и четыре секрета `app_settings`. Утилита идемпотентна: значение,
     уже читаемое новым ключом, пропускается, поэтому прерванный прогон безопасно повторить.
     Предварительный прогон без записи — `DRY_RUN=true` **той же цели**:

     ```bash
     make rotate-encryption-key OLD_KEY=<старый> NEW_KEY=<новый> DRY_RUN=true
     ```

     Именно так, а не `--dry-run`: этот флаг GNU make разберёт как свой собственный
     («печатать команды, не выполняя») — вывод будет пустым, и его легко принять за
     «шифровать нечего».

     Параметры передаются **переменными окружения**, а не флагами: разбор командной строки в
     утилите принадлежит общему bootstrap'у, и на «чужом» флаге она печатает usage и
     завершается. Прямой запуск бинаря (без make) выглядит так:

     ```bash
     OLD_KEY=<старый> NEW_KEY=<новый> DRY_RUN=true ./rotate-key --config=/path/config.yml
     ```

     Отчёт (`rows_scanned`, `rows_reencrypted`, `rows_encrypted`, `rows_decrypted`,
     `rows_skipped_already_new`, `rows_skipped_plaintext`, `rows_empty`) печатается и при
     аварийном завершении — по нему видно, сколько строк уже переехало на новый ключ.
  3. Замените `ENCRYPTION_KEY` в `.env`.
  4. **Сразу** перезапустите все три сервиса. В окне между шагами 2 и 4 сервисы держат в памяти
     старый ключ: страница настроек отвечает 500 (`app_settings decrypt ...`), overlay
     откатывается на значения из `.env`/YAML и пишет ошибку в лог, узлы с зашифрованными кредами
     не отправляют. Сами процессы при этом живы.

  Значения, лежащие в БД открытым текстом (данные старше включения шифрования), не ошибка —
  ротация шифрует их новым ключом и показывает счётчиком `rows_encrypted`.

- **Разовая миграция открытых секретов (§90.6).** Шифрование `app_settings` включено позже
  появления самих полей, поэтому до первого сохранения настроек секреты продолжают лежать в
  БД читаемыми — то есть дамп по-прежнему их выдаёт. Перевести всё разом:

  ```bash
  make encrypt-secrets KEY=<текущий ENCRYPTION_KEY> DRY_RUN=true   # план, ничего не пишет
  make encrypt-secrets KEY=<текущий ENCRYPTION_KEY>                # запись
  ```

  Обрабатываются и колонки `nodes`, и секреты `app_settings`. **Повторный запуск безопасен:**
  значение, которое читается текущим ключом, распознаётся как уже зашифрованное и
  пропускается байт в байт — двойного шифрования не бывает (счётчик `rows_skipped_already_new`).
  Прогонять можно на работающих сервисах: оба формата читаются одинаково.

  Проверить, что открытых секретов не осталось:

  ```sql
  SELECT count(*) FILTER (WHERE auth_credentials <> '' AND auth_credentials NOT LIKE 'v1:%')
       + count(*) FILTER (WHERE incoming_auth_credentials <> '' AND incoming_auth_credentials NOT LIKE 'v1:%')
       + count(*) FILTER (WHERE rmq_password IS NOT NULL AND rmq_password <> '' AND rmq_password NOT LIKE 'v1:%')
    AS plaintext_in_nodes FROM nodes;

  SELECT value->'sentry'->>'dsn'                              NOT LIKE 'v1:%' AS sentry_plain,
         value->'clickhouse'->>'password'                     NOT LIKE 'v1:%' AS ch_plain,
         value->'mail'->>'password'                           NOT LIKE 'v1:%' AS smtp_plain,
         value->'notifications'->'telegram'->>'bot_token'     NOT LIKE 'v1:%' AS telegram_plain
    FROM app_settings WHERE id = 1;
  ```

- **Обратный ход ПЕРЕД откатом кода (§90.6).** Версия без §90.1 не понимает шифротекст в
  `app_settings` и примет строку `v1:…` за сам секрет — Sentry, ClickHouse, почта и Telegram
  получат мусор вместо DSN и паролей. Поэтому перед откатом на такую версию раскройте
  секреты обратно:

  ```bash
  make decrypt-secrets KEY=<текущий ENCRYPTION_KEY>
  ```

  Затрагиваются **только** `app_settings`. Креды узлов остаются зашифрованными, и утилита
  отказывается их раскрывать: все три сервиса читают эти колонки строгим `Decrypt`, то есть
  открытый текст означал бы неработающие узлы (они шифруются с самого начала, §5.5, и ни
  одна версия кода не ждёт их открытыми). После расшифровки секреты снова лежат в БД
  читаемыми — когда откат закончен, верните защиту прогоном `make encrypt-secrets`.
- **ClickHouse** — логи; стратегия бэкапа зависит от объёма (партиции по дням,
  housekeeping с retention). Для большинства сценариев логи не бэкапятся.

### 12.1. Резервная копия конфигурации и восстановление на новом сервере (§110)

Дамп PostgreSQL лежит на том же сервере и пропадает вместе с ним, а уцелевший дамп без
`ENCRYPTION_KEY` теряет все креды. Резервная копия конфигурации закрывает этот случай: файл
хранится **вне сервера**, зашифрован паролем (Argon2id → AES-256-GCM) и от `ENCRYPTION_KEY` не
зависит. Дамп PostgreSQL она не заменяет — логи ClickHouse, аудит, отказы и сессии в файл не
попадают (состав — ТЗ §110.2).

**Выгрузка — регулярно, на боевом сервере.** «Настройки → Резервная копия» (только admin, только
из браузера), пароль файла дважды (не короче 12 символов) → «Скачать файл». Получится
`nexus-backup-<instance.id|хост>-<UTC>.json`. Храните файл и пароль **раздельно и вне сервера**:
в файле креды всех узлов и bcrypt-хеши паролей пользователей, без пароля файл не восстановить.
Выгружайте после крупных изменений конфигурации; каждая выгрузка — запись `config.export` в
журнале аудита.

**Восстановление на новом сервере — по шагам.**

1. **Установить Nexus** обычной установкой (§3 или §5) той же или более новой версии: файл,
   выгруженный более новой версией, отклоняется (`backup.schema_newer`). `ENCRYPTION_KEY` может
   быть новым. **Сервисы не запускать до шага 2** (или запускать сразу с нужным `instance.id`):
   первый же старт любого из трёх сервисов фиксирует идентификатор ноды в PostgreSQL, а Web
   переименовывает под него базу Default.
2. **`instance.id` — до первого старта сервисов.** От него зависят имена баз команд в ClickHouse:

   | Погибшая нода | ClickHouse | Что задать |
   |---|---|---|
   | с идентификатором (`kz`) | уцелел, логи нужны | тот же `NEXUS_INSTANCE_ID=kz`: базы `nexus_kz_*` совпадут по имени и маркеру §70, старые логи будут видны в узлах |
   | без идентификатора (основная нода, базы `nexus_<slug>`) | уцелел | идентификатор пустой, **первый старт Web — с `--ch-adopt`** (или разово `instance.adopt_unowned: true`); иначе гейт §70.5 увидит непустую `nexus_default` на свежей PostgreSQL и Web не поднимется (5А.3). После первого старта флаг снять |
   | любая | новый или пустой | любой идентификатор; базы и таблицы создаст восстановление |

   Если сервисы уже стартовали с неверным идентификатором (в том числе с пустым) — PostgreSQL
   ещё пустая: пересоздайте её базу и запустите заново с правильным. `--instance-id-force` здесь
   не нужен.
3. **Подключение к ClickHouse** — в `config.yml` / `.env` (§5.1). Из файла оно не переносится:
   адрес погибшего сервера увёл бы все сервисы туда, где этих баз нет; пароля ClickHouse в файле
   нет вовсе. Web должен стартовать с доступным ClickHouse — без него восстановление выключено.
   Порядок запуска сервисов значения не имеет (5А.3): базу Default под непустой `instance.id`
   Web переименовывает на любом старте, пока нода пустая, — в том числе после Receiver и Sender
   и после собственного оборванного старта. Признак готовности — строка `clickhouse ownership
   confirmed` в логе Web; если её нет, а есть `clickhouse is not available; ownership gate
   skipped`, Web поднялся без ClickHouse: исправьте подключение и перезапустите его.
4. **Войти администратором** (пароль — §3.3) и открыть «Настройки → Резервная копия». Карточка
   «Восстановить из файла» активна только на чистом экземпляре: нет узлов и команд, кроме Default.
   На боевом сервере она выключена — сервер к тому же перепроверяет это под блокировкой таблиц.
5. **Файл и пароль → «Проверить файл».** Предпросмотр выполняет всю запись в PostgreSQL с
   откатом и показывает, что будет создано, решения по базам ClickHouse, предупреждения и
   блокирующие проблемы. Типичные:
   - *«база ClickHouse … принадлежит другой ноде Nexus»* — неверный `instance.id` (шаг 2).
     Не обходить: восстановление писало бы в базы соседа;
   - *«в базе … уже есть таблицы, а маркера владения нет»* — галочка «Занять существующие базы»,
     только если это логи этой же ноды;
   - *«внешняя таблица … не найдена»* — таблицами §64 владеет не Nexus: их создаёт владелец тем же
     DDL, что на погибшем сервере, до включения этих узлов;
   - *«узел … будет импортирован выключенным»* — узел не проходит нынешнюю проверку или ссылается
     на вход самого сервера; поправить и включить вручную;
   - *«таблица … лежит в базе другой ноды Nexus»* — таблица узла вне баз команд принадлежит
     соседней ноде на общем ClickHouse; узлы на ней импортируются выключенными;
   - *«база ClickHouse … из файла не соответствует instance.id этой ноды»* — источник с тем же
     идентификатором держал команду в базе с другим именем; команда получит базу по
     идентификатору, логи старой базы видны не будут;
   - *«маска логов … не проходит проверку»* (и хост, группа, шаблон) — блокирует восстановление:
     исправить строку на источнике, если он доступен, и выгрузить файл заново.
6. **Статусы узлов.** По умолчанию узлы RabbitMQ ставятся на паузу: если старый сервер всё-таки
   жив, две ноды не будут разбирать одну очередь. Остальные — как в файле.
7. **«Восстановить…»** → ввести адрес сервера (имя хоста из адресной строки, без порта) →
   результат. Сначала создаются базы и таблицы ClickHouse (уцелевшие дополняются колонками), затем
   одной транзакцией пишется PostgreSQL. Закрытая вкладка восстановление не прерывает. Сбой
   ClickHouse, включая `ALTER` уцелевшей таблицы, прерывает его до записи в PostgreSQL — исправить
   причину и повторить. «План восстановления отличается от предпросмотра» — состояние сервера или
   ClickHouse изменилось после «Проверить файл»: проверить файл заново. «Восстановление уже
   выполняется» — идёт другой импорт (в том числе на соседней реплике Web). Если браузер показал тайм-аут (очень
   большая конфигурация дольше `proxy_read_timeout` nginx, 600 с), обновите страницу: карточка
   «не чистый экземпляр» и запись `config.import` в журнале аудита означают, что восстановление
   завершилось.
8. **После восстановления:**
   - пользователи входят прежними паролями; у `admin` цели остаётся её пароль;
   - API-токены прежние — клиенты продолжают работать после переключения DNS;
   - если адрес сервера сменился — поправьте «Общие → Публичный адрес приложения» (он пришёл из файла);
   - включите узлы RabbitMQ;
   - перезапуск сервисов не нужен: Receiver и Sender читают узлы из PostgreSQL, настройки и маски
     доставляются событиями перезагрузки. Следующий старт проходит гейт §70 штатно
     (`instance_identity.ch_claimed = true`).

Повторно на тот же экземпляр файл не загружается — он уже не чистый. Начать заново можно только
с пересозданной базы PostgreSQL.

---

## 13. Типовые проблемы

| Симптом | Причина / решение |
|---------|-------------------|
| Сервис падает на старте с `ENCRYPTION_KEY invalid` | base64 не декодируется в ровно 32 байта — перегенерируйте (§2). |
| Страница настроек отвечает 500, в логах `app_settings decrypt <поле>: decryption failed` | `ENCRYPTION_KEY` не тот, которым секреты шифровались (§90.1): чаще всего ключ заменили без прогона `rotate-key` либо перезапустили сервис до ротации. Верните прежний ключ или доведите ротацию до конца (§12). В логах Receiver/Sender тот же случай выглядит как `app_settings secret decrypt failed, falling back to env` — они не падают, а работают на значениях из `.env`. |
| После входа по `http://<IP>` браузер возвращает на форму логина, хотя пароль верный | До версии с §90.2 так проявлялся `session_cookie_secure: true`: `Secure`-кука, отданная по HTTP, молча отбрасывается браузером. Начиная с §90.2 флаг означает «ставить `Secure`, когда запрос пришёл по HTTPS», и оба способа входа работают без правки конфига. Если симптом остался — проверьте, что панель обновлена, и что `session_cookie_samesite` не `none` (с ним вход по HTTP невозможен в принципе). |
| `InvalidReplicationFactor` при старте `sender` | `KAFKA_TOPIC_REPLICATION_FACTOR` в `.env` больше числа брокеров. Верните дефолтные `1`/`1` для одного брокера (`KAFKA_TOPIC_MIN_INSYNC_REPLICAS` — тоже, иначе записи упадут с `NotEnoughReplicas`). Уже созданным топикам правка не поможет — нужен `kafka-reassign-partitions`. |
| Kafka не поднимается за 10 сек | Норма для KRaft — дайте до 30 сек (`start_period`). Логи: `docker compose ... logs kafka`. |
| `web` стартует, но replay/live-tail отдают 404 | ClickHouse недоступен — некритично, остальное работает. Проверьте `CH_HOST`/`CH_PASSWORD`. |
| Не получается войти под `admin` | Не выполнен bootstrap пароля (§3.3) — пароль остаётся NULL после миграции. |
| Внешний сервис на хосте недоступен из контейнера | Используйте `host.docker.internal` в `.env` (проброшен в `docker-compose.app.yml`). |
| Узел на внутреннем домене отвечает `x509: certificate signed by unknown authority` | Корпоративный CA не в trust store контейнера. В образ Sender'а уже встроен **промежуточный** «Vozovoz Issuing CA» ([deploy/certs/](deploy/certs/README.md)) — пересоберите образ (`--build`). **Корневой** «Vozovoz Root CA» добавлять бесполезно: у него нет `basicConstraints: CA:TRUE`, Go отвергает его в любом случае (`parent certificate cannot sign this kind of certificate`). Подробности и способ обновить сертификат — в [deploy/certs/README.md](deploy/certs/README.md). |
| Узел на **внешнем** домене отвечает `x509: certificate signed by unknown authority`, следом — `circuit_breaker_open` | Сервер переехал на CA, которого нет в бандле alpine. Так было 29.07.2026 с боевым эквайрингом Альфа-Банка (`pay.alfabank.ru` → НУЦ Минцифры) — узел `qr` встал целиком. Проверьте издателя: `echo \| openssl s_client -connect <host>:443 -servername <host> \| openssl x509 -noout -issuer`. Если это НУЦ Минцифры — его корень уже встроен в образ Sender'а с 1.20.1 ([deploy/certs/](deploy/certs/README.md)), достаточно пересобрать образ (`--build`). Если другой УЦ — добавьте его корень по образцу из [deploy/certs/README.md](deploy/certs/README.md). Circuit breaker закроется сам после восстановления доставки. |
| Тестовый запрос (dry-run) со снятой галкой mock отдаёт `real call is not available: web.sender_grpc.addr is not configured` | В конфиге Web нет секции `web.sender_grpc` — она опциональна и намеренно без дефолта (§55, см. выше). Добавьте `addr: sender:9190` и перезапустите **только** Web. |
| `migrate down N: no migration found for version N` при откате схемы | Откат схемы запущен **старым** образом: миграции с такой версией в нём нет. Выполняйте `--migrate-down` образом НОВОЙ версии и **до** того, как вернули `:latest` на старый образ (§10.3). |
| В логе старта `postgres schema is newer than this build; starting anyway`, метрика `nexus_pg_schema_ahead` = 1 | Не поломка: код откачен, схема осталась от новой версии — штатное временное состояние (§10.2). Доведите откат до конца (§10.3) либо выкатите исправленную версию вперёд. |
| Сервис не стартует: `Dirty database version N. Fix and force version.` | Миграция оборвалась на середине; ни `up`, ни `down` в этом состоянии не работают. Приведите схему руками и объявите версию `--migrate-force N` (§10.4) — SQL он не выполняет. |
| `образ nexus-web:<версия> не найден` при `images.sh rollback` | Перед обновлением не выполнялся `images.sh tag`, и прежний образ остался безымянным. Смотрите сохранённые версии `images.sh list`; если нужной нет — долгий путь через `git checkout` + `up -d --build` (§10.1). |
| Сборка образа падает: `go: go.mod requires go >= 1.27.4 (running go 1.26.3; GOTOOLCHAIN=local)` | Сборка идёт на устаревшем базовом образе: Dockerfile с плавающим тегом (`golang:1.26-alpine` до 1.42.0) берёт локальную копию и не проверяет реестр, а в релизе поднята версия Go в `go.mod`. С 1.42.0 тег закреплён (`golang:1.27.4-alpine`), и при ошибке проверьте, что `FROM` в `deploy/docker/*.Dockerfile` совпадает с `go` в `go.mod`. Для плавающего тега обновите образ (`docker pull <образ>`) или выполните `docker compose build --pull <сервис>`. Упавшая сборка не пересоздаёт работающие контейнеры, поэтому старая версия продолжает обслуживать трафик. |
