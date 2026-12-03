# Шина данных — техническое задание (разделено по разделам)

Каждый раздел `nexus_spec.md` вынесен в отдельный файл. Исходный сводный файл сохранён
в [../nexus_spec.md](../nexus_spec.md).

Оглавление ниже — только навигация. Развёрнутое описание каждого раздела, с решениями и
граблями, идёт следом за таблицей: [О чём каждый раздел](#о-чём-каждый-раздел).

## Оглавление

| № | Файл | О чём |
|---|---|---|
| 1 | [01-purpose.md](01-purpose.md) | Назначение |
| 2 | [02-architecture.md](02-architecture.md) | Архитектура верхнего уровня |
| 3 | [03-receiver.md](03-receiver.md) | Receiver Service — эндпоинты, семантика, конфиг узла, URL-режимы, авторизация, состояния |
| 4 | [04-sender.md](04-sender.md) | Sender Service — gRPC API, устройство, логирование в ClickHouse |
| 5 | [05-storage.md](05-storage.md) | Хранилища: PostgreSQL, ClickHouse, Kafka, Redis, шифрование |
| 6 | [06-metrics.md](06-metrics.md) | Метрики и наблюдаемость |
| 7 | [07-web-ui.md](07-web-ui.md) | Веб-интерфейс — экраны, аутентификация, audit log, API-токены |
| 8 | [08-config.md](08-config.md) | Конфигурация приложения — файлы, env, `config.yml` |
| 9 | [09-resilience.md](09-resilience.md) | Высоконагруженность и отказоустойчивость |
| 10 | [10-testing.md](10-testing.md) | Тестирование — уровни, сценарный тест |
| 11 | [11-swagger.md](11-swagger.md) | Swagger / OpenAPI |
| 12 | [12-repo-structure.md](12-repo-structure.md) | Структура репозитория |
| 13 | [13-build-run.md](13-build-run.md) | Сборка и запуск — Makefile, Docker Compose |
| 14 | [14-logging-sentry.md](14-logging-sentry.md) | Логирование и Sentry |
| 15 | [15-acceptance.md](15-acceptance.md) | Критерии приёмки |
| 16 | [16-out-of-scope.md](16-out-of-scope.md) | Out of scope в v1 / планы на v2 |
| 17 | [17-patterns.md](17-patterns.md) | Паттерны разработки (Clean Architecture, фронтенд) |
| 18 | [18-multi-tenancy.md](18-multi-tenancy.md) | Multi-tenancy v2 — команды, изоляция, CH-БД per team, перенос узлов |
| 19 | [19-ch-templates.md](19-ch-templates.md) | Шаблоны запросов ClickHouse — каталог DDL, CODEC/индексы/TTL, авто-создание таблицы узла |
| 20 | [20-notifications.md](20-notifications.md) | Уведомления операторам в Telegram — cron-расписание, ошибки узлов, тестовая отправка |
| 21 | [21-ui-redesign.md](21-ui-redesign.md) | Редизайн UI под эталон (дизайн-токены, UI-kit, app-shell) + HTTP-API метрик панели… |
| 22 | [22-logging-controls-cards.md](22-logging-controls-cards.md) | Контроль логирования узла (тумблер, обрезка тел), раскладка карточками Overview, перевод… |
| 23 | [23-allowed-hosts-catalog.md](23-allowed-hosts-catalog.md) | Каталог разрешённых хостов (SSRF) — общий справочник exact/wildcard/regex, привязка к… |
| 24 | [24-headers-catalog.md](24-headers-catalog.md) | Справочник HTTP-заголовков — combobox с автодополнением и автосозданием, usage_count… |
| 25 | [25-topbar-swagger.md](25-topbar-swagger.md) | Swagger в шапке — два дока (Receiver + Web), popover, раздача обоих Web-бинарём |
| 26 | [26-roles-access-control.md](26-roles-access-control.md) | RBAC — три роли (Admin/Manager/Viewer), иерархия рангов, матрица доступа, self-service… |
| 27 | [27-rabbitmq-async.md](27-rabbitmq-async.md) | Тип узла RabbitMQAsync — Puller-воркер RabbitMQ→Kafka, поля `rmq_*`/`pull_*`… |
| [28](#28) | [28-online-metrics.md](28-online-metrics.md) | Онлайн-метрики и UX — публичный адрес приложения, онлайн-обновление метрик, период… |
| 29 | [29-node-comment.md](29-node-comment.md) | Комментарий узла — текстовое описание для команды (поле `comment`, форма/обзор узла)… |
| [30](#30) | [30-logging-panic-recovery.md](30-logging-panic-recovery.md) | Логирование, обработка паник и идентификация запросов — `safego.Recover` во всех… |
| [31](#31) | [31-kafka-monitoring.md](31-kafka-monitoring.md) | Мониторинг Kafka — admin-only alarm-dashboard `/kafka` (в блоке Аудита, не в Настройках)… |
| [32](#32) | [32-loop-protection.md](32-loop-protection.md) | Защита от зацикливания — служебный hop-счётчик `X-Nexus-Hops` (инкремент на каждом… |
| [33](#33) | [33-chart-tooltips.md](33-chart-tooltips.md) | Доработка тултипов графиков — единый презентационный `<ChartTooltip>` (период → главное… |
| [34](#34) | [34-ops-session-version-async-queue.md](34-ops-session-version-async-queue.md) | Операбельность — «Настройки» вниз сайдбара; |
| [35](#35) | [35-queue-tab-rework.md](35-queue-tab-rework.md) | Переработка вкладки «Очередь» (перерабатывает §34.4/§34.6) — реальная модель потока… |
| [36](#36) | [36-dlq-reprocessor.md](36-dlq-reprocessor.md) | Авто-репроцессор DLQ (развивает §34.4/§35) — фоновый периодический sweeper в Sender… |
| [37](#37) | [37-node-id-in-logs.md](37-node-id-in-logs.md) | Идентификатор узла в логах — колонка `node_id` (UUID) в CH-таблице: per-node атрибуция… |
| [38](#38) | [38-clog-retry-kafka.md](38-clog-retry-kafka.md) | Durable-retry проваленных CH-батчей через Kafka (замена NDJSON-fallback) — при… |
| [39](#39) | [39-path-passthrough.md](39-path-passthrough.md) | Path-passthrough — опциональный флаг узла `path_passthrough`: хвост входящего пути после… |
| [40](#40) | [40-any-http-method.md](40-any-http-method.md) | HTTP-метод «Любой» (`ANY`) для входящего и исходящего метода узла |
| [41](#41) | [41-universal-request-auth.md](41-universal-request-auth.md) | Универсальная динамическая авторизация — источник (заголовок/параметр) + имя поля для… |
| [42](#42) | [42-log-body-streaming.md](42-log-body-streaming.md) | Динамическая подгрузка тел логов — фикс зависания вкладки «Логи» на большом теле |
| [43](#43) | [43-body-size-hard-limit.md](43-body-size-hard-limit.md) | Жёсткий лимит размера тела — при `max_body_size_enabled` тело > лимита больше НЕ… |
| [44](#44) | [44-dashboard-counters.md](44-dashboard-counters.md) | Счётчики дашборда: **шапка = Σ строк таблицы** за выбранный период из ClickHouse… |
| [45](#45) | [45-user-default-team.md](45-user-default-team.md) | Смена **команды по умолчанию** пользователя прямо в списке `Settings → Users` — клик по… |
| [46](#46) | [46-node-status-redis.md](46-node-status-redis.md) | Персистентный статус «Down» узла через Redis |
| [47](#47) | [47-logs-filter-refinements.md](47-logs-filter-refinements.md) | Доработка фильтра логов узла и деталей лога |
| [48](#48) | [48-log-search-extended.md](48-log-search-extended.md) | Расширенный поиск по логам узла (log-search v2) |
| [49](#49) | [49-favorite-teams.md](49-favorite-teams.md) | Избранные команды |
| [50](#50) | [50-node-cache-teamslug-redirects.md](50-node-cache-teamslug-redirects.md) | Кеш узла по реальной команде + видимость редиректов + breaker |
| [51](#51) | [51-service-logging.md](51-service-logging.md) | Управление логированием сервисов |
| [52](#52) | [52-node-degraded-status.md](52-node-degraded-status.md) | Трёхсостоянье статуса узла OK / Degraded / Down |
| [53](#53) | [53-copy-node.md](53-copy-node.md) | Копирование узла |
| [54](#54) | [54-overview-filter-persistence.md](54-overview-filter-persistence.md) | Сохранение фильтров рабочего стола |
| [55](#55) | [55-dry-run-real-call.md](55-dry-run-real-call.md) | Dry-run: реальный вызов target |
| [56](#56) | [56-ch-schema-sync.md](56-ch-schema-sync.md) | Синхронизация схемы ClickHouse существующей таблицы (ALTER) |
| [57](#57) | [57-node-cache-invalidation.md](57-node-cache-invalidation.md) | Гарантированная инвалидация конфига узла в Receiver |
| [58](#58) | [58-node-share.md](58-node-share.md) | Поделиться узлом |
| [59](#59) | [59-nodes-ui-charts-config.md](59-nodes-ui-charts-config.md) | Мини-графики в списке узлов, перенос узла из формы, конфиг узла и копирование URL лога |
| [60](#60) | [60-node-move-shared-table.md](60-node-move-shared-table.md) | Перенос узла не утаскивает общую таблицу логов |
| [61](#61) | [61-log-attribution-and-move-preview.md](61-log-attribution-and-move-preview.md) | Атрибуция записей на общей таблице логов и предпросмотр переноса |
| [62](#62) | [62-global-node-search.md](62-global-node-search.md) | Глобальный поиск узлов + история поиска |
| [63](#63) | [63-node-author.md](63-node-author.md) | Автор создания и последнего изменения узла |
| [64](#64) | [64-manual-external-table.md](64-manual-external-table.md) | Ручная (внешняя) таблица логов ClickHouse |
| [65](#65) | [65-node-form-team-display.md](65-node-form-team-display.md) | Команда узла на форме и представление «только имя» |
| [66](#66) | [66-user-display-name.md](66-user-display-name.md) | Отображаемое имя пользователя |
| [67](#67) | [67-client-host-rdns.md](67-client-host-rdns.md) | Хост клиента в логах (reverse-DNS) + фильтр + счётчик «Всего» |
| [68](#68) | [68-multipart-form-data.md](68-multipart-form-data.md) | Поддержка multipart/form-data |
| [69](#69) | [69-queue-tab-and-target-url.md](69-queue-tab-and-target-url.md) | Вкладка «Очередь» для всех типов узлов, схема `target_url`, пересборка адреса доставки |
| [70](#70) | [70-multi-instance-clickhouse.md](70-multi-instance-clickhouse.md) | Несколько нод Nexus на одном ClickHouse |
| [71](#71) | [71-user-preferences.md](71-user-preferences.md) | Персональные предпочтения пользователя: дефолтный период рабочего стола per-team |
| [72](#72) | [72-logs-server-side-filter.md](72-logs-server-side-filter.md) | Серверная фильтрация логов узла |
| [73](#73) | [73-instances-registry.md](73-instances-registry.md) | Реестр инстансов в интерфейсе |
| [74](#74) | [74-safe-rollback.md](74-safe-rollback.md) | Безопасный откат на предыдущую версию |
| [75](#75) | [75-topic-size-jmx.md](75-topic-size-jmx.md) | Размер топиков Kafka на экране мониторинга |
| [76](#76) | [76-team-share.md](76-team-share.md) | Ссылка на команду: параметр `?team=<slug>` и кнопка «Поделиться» |
| [77](#77) | [77-logs-ux-and-scale.md](77-logs-ux-and-scale.md) | Логи узла: живое раскрытое тело, автопоиск и скорость на десятках миллионов записей |
| [78](#78) | [78-node-url-and-log-counters.md](78-node-url-and-log-counters.md) | Адрес узла без сегмента метода, счётчик логов по записям, проброс параметров при смене… |
| [79](#79) | [79-failed-unit-node-tab-metrics.md](79-failed-unit-node-tab-metrics.md) | Неудачные доставки как записи, вкладка узла в адресе, фильтры и шаг графика метрик, goleak |
| [80](#80) | [80-async-throughput.md](80-async-throughput.md) | Пропускная способность async-очереди: медленный узел не должен задерживать остальных |
| [81](#81) | [81-breaker-manual-reset.md](81-breaker-manual-reset.md) | Circuit breaker: отмена вызывающей стороны, ручной сброс, настраиваемая политика |
| [82](#82) | [82-sync-ceiling-and-async-ingress.md](82-sync-ceiling-and-async-ingress.md) | Потолок длительности sync-вызова и гейт async-входа |
| [83](#83) | [83-async-ack-template.md](83-async-ack-template.md) | Шаблон ответа приёма (ack) для async-узлов |
| [84](#84) | [84-node-observability.md](84-node-observability.md) | Наблюдаемость узла: шаг графика, произвольный период, латентность, пульс, ответ шины |
| [85](#85) | [85-replay-from-logs.md](85-replay-from-logs.md) | Повторная отправка запросов из логов за период |
| [86](#86) | [86-all-teams-scope.md](86-all-teams-scope.md) | Сквозной просмотр узлов всех команд («Все команды») |
| [87](#87) | [87-operator-role.md](87-operator-role.md) | Роль «Оператор» |
| [88](#88) | [88-mail-password-reset.md](88-mail-password-reset.md) | Почта (SMTP) и восстановление пароля |
| [89](#89) | [89-misc-improvements.md](89-misc-improvements.md) | Разные улучшения: локальные шрифты, код ноды во вкладке, ссылки на команду, внешний адрес |
| [90](#90) | [90-external-services-security.md](90-external-services-security.md) | Безопасность внешних сервисов: секреты в БД, Secure-кука, автозаполнение форм |
| [91](#91) | [91-audit-scale-and-scope.md](91-audit-scale-and-scope.md) | Журнал аудита: объём выдачи, видимость записей, состав событий |
| [92](#92) | [92-default-period-everywhere.md](92-default-period-everywhere.md) | Кнопка «По умолчанию» на всех экранах с периодом |
| [93](#93) | [93-ha-replicas.md](93-ha-replicas.md) | Развёртывание без простоя: две реплики каждого сервиса |
| [94](#94) | [94-rejected-requests.md](94-rejected-requests.md) | Журнал отказов на входе («Отказы») |
| [95](#95) | [95-log-secret-masking.md](95-log-secret-masking.md) | Маскирование секретов в логах узлов по шаблонам |
| [96](#96) | [96-replay-body-from-queue.md](96-replay-body-from-queue.md) | Повтор берёт тело из очереди, а не из журнала |
| [97](#97) | [97-configurable-body-limits.md](97-configurable-body-limits.md) | Настраиваемые лимиты размера тела: конфиг — потолок, интерфейс — рабочее значение |
| [98](#98) | [98-ui-usability-and-node-protection.md](98-ui-usability-and-node-protection.md) | Юзабилити интерфейса и настройки защиты узла |
| [99](#99) | [99-node-groups.md](99-node-groups.md) | Группировка узлов |
| [100](#100) | [100-click-targets.md](100-click-targets.md) | Зоны клика и природа навигационных элементов |
| [101](#101) | [101-team-node-identity.md](101-team-node-identity.md) | Команда в идентичности узла: метка `team`, Grafana, алерты, рантайм-ключи |
| [102](#102) | [102-method-breakdown.md](102-method-breakdown.md) | Запросы по методам: рейтинг подпутей на вкладке «Метрики» |
| [103](#103) | [103-node-search-comment.md](103-node-search-comment.md) | Поиск узла по комментарию |
| [104](#104) | [104-catalog-usage.md](104-catalog-usage.md) | Узлы, использующие элемент справочника (хосты, заголовки, группы) |
| [105](#105) | [105-log-client-filter.md](105-log-client-filter.md) | Клиент запроса в логах: фильтр по IP |
| [106](#106) | [106-netbios-client-host.md](106-netbios-client-host.md) | Имя клиента без PTR: NetBIOS-опрос и дозаполнение client_host |
| [107](#107) | [107-node-streams-and-slow-timeouts.md](107-node-streams-and-slow-timeouts.md) | Потоковые подписки и медленные ответы: SSE на GET и таймауты вне breaker |
| [108](#108) | [108-audit-revert.md](108-audit-revert.md) | Отмена изменения узла из журнала аудита и подсветка неактуальных строк |
| [109](#109) | [109-sender-restart-resilience.md](109-sender-restart-resilience.md) | Устойчивость sync к рестарту Sender и шум Sentry |
| [110](#110) | [110-config-backup.md](110-config-backup.md) | Резервная копия конфигурации: экспорт и импорт на чистый экземпляр |
| [111](#111) | [111-first-start-rebase.md](111-first-start-rebase.md) | Устойчивый первый старт ноды с `instance.id` |
| [112](#112) | [112-docker-log-rotation.md](112-docker-log-rotation.md) | Ротация логов контейнеров Docker |
| [113](#113) | [113-paused-sweep-honest-queue.md](113-paused-sweep-honest-queue.md) | Отложенные сообщения узлов на паузе: проход по событию, честные lag и метрики, очередь sync-узла |
| [114](#114) | [114-kafka-commit-stuck-and-monitor.md](114-kafka-commit-stuck-and-monitor.md) | Отвергнутый commit, страница Kafka при недоступном брокере, lag сторонних групп |
| [115](#115) | [115-logs-excel-export.md](115-logs-excel-export.md) | Выгрузка логов узла в Excel и иконка вкладки |
| [116](#116) | [116-go127-deps-pg16.md](116-go127-deps-pg16.md) | Go 1.27.4, обновление зависимостей и PostgreSQL 16.16 (перенос боевого кластера в Docker) |
| [117](#117) | [117-rejected-node-link.md](117-rejected-node-link.md) | Переход к узлу из «Отказов» |
| [118](#118) | [118-delivery-dedup.md](118-delivery-dedup.md) | Дедупликация доставки: анализ, сквозной `X-Nexus-Id`, мягкая остановка Sender |
| [119](#119) | [119-raw-query-and-breaker-500.md](119-raw-query-and-breaker-500.md) | Строка запроса без пересборки, ответ 500 вне защиты узла, ответ открытой защиты |

Номер раздела — ссылка на его развёрнутое описание ниже; у коротких разделов описание
исчерпывается строкой таблицы.

## О чём каждый раздел

<a id="28"></a>

### §28 — Онлайн-метрики и UX — публичный адрес приложения, онлайн-обновление метрик, период просмотра (1h..30d+календарь)…

[28-online-metrics.md](28-online-metrics.md)

Онлайн-метрики и UX — публичный адрес приложения, онлайн-обновление метрик, период просмотра (1h..30d+календарь), маскирование данных авторизации, понятные ошибки валидации, фильтр RabbitMQAsync, багфиксы стенда (CH-таблица, резолв async)

<a id="30"></a>

### §30 — Логирование, обработка паник и идентификация запросов — `safego.Recover` во всех горутинах, кастомный gin-recovery (500…

[30-logging-panic-recovery.md](30-logging-panic-recovery.md)

Логирование, обработка паник и идентификация запросов — `safego.Recover` во всех горутинах, кастомный gin-recovery (500 + лог + Sentry), сквозной `request_id` (UUID v4, `X-Request-Id`) в логах/Sentry, версия приложения в футере SPA (`GET /api/version`), bump логгера до v1.7.9 (`WithContext`)

<a id="31"></a>

### §31 — Мониторинг Kafka — admin-only alarm-dashboard `/kafka` (в блоке Аудита, не в Настройках): health-banner, KPI…

[31-kafka-monitoring.md](31-kafka-monitoring.md)

Мониторинг Kafka — admin-only alarm-dashboard `/kafka` (в блоке Аудита, не в Настройках): health-banner, KPI, throughput/lag графики (recharts), таблица топиков, top-узлы, брокеры. API `/api/kafka/{overview,timeseries,topics,by-node,test}` из Prometheus (`method="requestAsync"`) + Kafka Admin (`segmentio/kafka-go`, кеш Redis 30с), мягкая деградация, rate-limit 60/мин

<a id="32"></a>

### §32 — Защита от зацикливания — служебный hop-счётчик `X-Nexus-Hops` (инкремент на каждом проходе через шину, обрыв при…

[32-loop-protection.md](32-loop-protection.md)

Защита от зацикливания — служебный hop-счётчик `X-Nexus-Hops` (инкремент на каждом проходе через шину, обрыв при `receiver.max_hops`, дефолт 5 → **508 Loop Detected**, sync+async), self-reference валидация `target_url` при сохранении узла (`web.self_ingress_hosts`), метрика `nexus_loop_detected_total`

<a id="33"></a>

### §33 — Доработка тултипов графиков — единый презентационный `<ChartTooltip>` (период → главное значение → серии с маркерами →…

[33-chart-tooltips.md](33-chart-tooltips.md)

Доработка тултипов графиков — единый презентационный `<ChartTooltip>` (период → главное значение → серии с маркерами → подвал/дельта → действие) на recharts + Radix **без новых зависимостей**, интеграция во все графики (TrafficChart, Throughput/Lag Kafka, MiniSpark, Sparkline Overview), action «открыть логи за момент», i18n; partition-lag и «неделю назад» — out-of-scope (нет данных)

<a id="34"></a>

### §34 — Операбельность — «Настройки» вниз сайдбара;

[34-ops-session-version-async-queue.md](34-ops-session-version-async-queue.md)

Операбельность — «Настройки» вниз сайдбара; настраиваемая длительность сессии (app_settings + динамический провайдер TTL + hot-reload, валидация 5мин..30сут); обогащённый `GET /api/version` (commit/build_date) + dev-only override версии (гейт `web.allow_version_override`, прод запрещён); управление async-очередью Kafka на узле requestAsync (глубина/список 50+тело peek'ом, удаление одного/период/всё через Redis-tombstones `qcancel:<id>`, проверка в Sender, `/api/nodes/:id/async-queue/*`); фикс replay 405 (слать `IncomingMethod`, не залогированный `OutgoingMethod`)

<a id="35"></a>

### §35 — Переработка вкладки «Очередь» (перерабатывает §34.4/§34.6) — реальная модель потока (enabled+мёртвый адрес → DLQ, не…

[35-queue-tab-rework.md](35-queue-tab-rework.md)

Переработка вкладки «Очередь» (перерабатывает §34.4/§34.6) — реальная модель потока (enabled+мёртвый адрес → DLQ, не живая очередь); «неудачные доставки» из ClickHouse-логов (`done=0`, `CountFailed` + `/logs/failed-count`, переиспользование списка/тела/replay) вместо дорогого Kafka-DLQ-peek (удалён); честная семантика (живая очередь — tombstone-purge admin; неудачи — фильтр+пауза+replay, без фейк-очистки); `PATCH /nodes/:id/status` (пауза/отключение, manager+); RBAC-фикс (failed-view viewer+, управление очередью admin); KPI-шапка + две секции

<a id="36"></a>

### §36 — Авто-репроцессор DLQ (развивает §34.4/§35) — фоновый периодический sweeper в Sender повторно доставляет неудачные…

[36-dlq-reprocessor.md](36-dlq-reprocessor.md)

Авто-репроцессор DLQ (развивает §34.4/§35) — фоновый периодический sweeper в Sender повторно доставляет неудачные async-сообщения из `nexus.async.dlq` до per-node TTL (`dlq_ttl_seconds`, дефолт 24ч); уважает circuit breaker, tombstones, статус узла; republish-в-хвост, backoff = интервал прохода; финальный лог `ttl_expired`; глобальные флаги `reprocess_enabled/interval/max_scan`; UI-поле TTL + подсказка; метрики

<a id="37"></a>

### §37 — Идентификатор узла в логах — колонка `node_id` (UUID) в CH-таблице: per-node атрибуция для узлов, делящих одну таблицу…

[37-node-id-in-logs.md](37-node-id-in-logs.md)

Идентификатор узла в логах — колонка `node_id` (UUID) в CH-таблице: per-node атрибуция для узлов, делящих одну таблицу (счётчики/графики/очистка/replay фильтруют по узлу, `DeleteFailed` не задевает чужие записи). Sender пишет node_id (sync через gRPC, async/DLQ локально); миграция существующих таблиц (`ALTER ADD COLUMN` в Web+Sender); read-фильтр `(node_id=? OR node_id='')` (legacy-совместимость); node id в UI «Конфиг»

<a id="38"></a>

### §38 — Durable-retry проваленных CH-батчей через Kafka (замена NDJSON-fallback) — при недоступности ClickHouse Sender…

[38-clog-retry-kafka.md](38-clog-retry-kafka.md)

Durable-retry проваленных CH-батчей через Kafka (замена NDJSON-fallback) — при недоступности ClickHouse Sender продьюсит проваленный батч в топик `nexus.logs.retry`, отдельная группа `<group>-clog-retry` дренит его обратно в CH (retry-in-place с бэкоффом до восстановления). Реплицируемо, без локальных файлов; Kafka нагружается только во время простоя CH (сообщение на батч, не на запрос). Удалён `clickhouse.fallback_dir`, добавлен `kafka.retry_topic`. Отправка sync/async не блокируется, ошибки CH по-прежнему в Sentry

<a id="39"></a>

### §39 — Path-passthrough — опциональный флаг узла `path_passthrough`: хвост входящего пути после пути узла приклеивается к…

[39-path-passthrough.md](39-path-passthrough.md)

Path-passthrough — опциональный флаг узла `path_passthrough`: хвост входящего пути после пути узла приклеивается к `target_url` (longest-prefix-резолв + `JoinPath`, traversal-safe; оба URL-режима; sync/async/callback). По умолчанию off (точный матч сохранён). Лог-колонки разведены: `http_method` (глагол, новая, после `type`) и `method` (репурпозен → подпуть запроса, напр. `v1/GetParcelsInfo`); проброс `request_path` через gRPC/envelope, идемпотентная миграция CH-таблиц в Web+Sender. Replay passthrough-записи по полному подпути. UI: toggle в форме + колонки в логах

<a id="40"></a>

### §40 — HTTP-метод «Любой» (`ANY`) для входящего и исходящего метода узла

[40-any-http-method.md](40-any-http-method.md)

HTTP-метод «Любой» (`ANY`) для входящего и исходящего метода узла. Вх=ANY — узел принимает запрос любым методом (без 405). Исх=ANY — Sender зеркалит метод входящего запроса (PUT→PUT); pull-узлы → POST. Резолв `effectiveOutgoingMethod` в Receiver; replay ANY-узла по залогированному `http_method`. Миграция 0020 (CHECK +ANY), DTO `oneof …ANY`, UI-пункт «Любой». По умолчанию ничего не меняется

<a id="41"></a>

### §41 — Универсальная динамическая авторизация — источник (заголовок/параметр) + имя поля для **входящей** (token/basic…

[41-universal-request-auth.md](41-universal-request-auth.md)

Универсальная динамическая авторизация — источник (заголовок/параметр) + имя поля для **входящей** (token/basic, колонки `incoming_auth_dynamic_*`, миграция 0021) и **исходящей** (`*_from_request`) авторизации; новый каталог «полей запроса» (`request_fields_catalog`, миграция 0022, `/api/request-fields`) с обязательным выбором поля. Умный дедуп схемы (`Bearer <jwt>` не удваивается; кейс `?Bearer=Bearer+<jwt>`); пустое поле → исход без `Authorization` (не 401), вход → 401. Пересмотр статуса **«Down»** в Overview: по исходу ПОСЛЕДНЕГО вызова (gauge `nexus_node_last_request_error`), а не доле ошибок за период

<a id="42"></a>

### §42 — Динамическая подгрузка тел логов — фикс зависания вкладки «Логи» на большом теле

[42-log-body-streaming.md](42-log-body-streaming.md)

Динамическая подгрузка тел логов — фикс зависания вкладки «Логи» на большом теле. `Get` отдаёт **превью** (первые 64K рун, нарезка `substringUTF8` в CH) + полные длины `request_len`/`response_len`; остаток — срезами по рунам через `GET …/log/{logId}/body` (`which/offset/limit`, `eof`); очень большое — потоковым скачиванием `…/body/download` (`text/plain` attachment). Порт `LogReader.GetByIDPreview`/`GetBodyChunk` (`which` whitelist), `GetByID` сохранён для replay. UI: «показать весь» (с предупреждением >2 МБ) / «скачать» / «копировать»; `prettyMaybe` не парсит тела >256K (убирает синхронный фриз). Без миграций/ENV

<a id="43"></a>

### §43 — Жёсткий лимит размера тела — при `max_body_size_enabled` тело > лимита больше НЕ усекается тихо (§22.2 superseded)…

[43-body-size-hard-limit.md](43-body-size-hard-limit.md)

Жёсткий лимит размера тела — при `max_body_size_enabled` тело > лимита больше НЕ усекается тихо (§22.2 superseded): sync отклоняется (413 запрос / 502 ответ), async не доставляется; во всех случаях запись лога `done=0` + reason, тело не пишется, checksum по полному. Единая точка `SendUsecase.Send` (sync+async), CB по реальному статусу upstream. Тесты unit+integration

<a id="44"></a>

### §44 — Счётчики дашборда: **шапка = Σ строк таблицы** за выбранный период из ClickHouse (уникальные запросы), а не из…

[44-dashboard-counters.md](44-dashboard-counters.md)

Счётчики дашборда: **шапка = Σ строк таблицы** за выбранный период из ClickHouse (уникальные запросы), а не из Prometheus (попытки) — фикс расхождения шапки/таблицы; `error_rate=errors/incoming`. Дефолтный период 24ч + сохранение «под себя» (localStorage). Тоггл паузы автообновления + интервал в `app_settings` (`metrics_refetch_ms`, `/api/settings/public`). Процент ошибок по каждому узлу. Диагностический `GET /api/metrics/diagnostics` (Prometheus↔ClickHouse сверка). Дата+время в логах (`DD.MM HH:MM:SS`). Колонка «Команды» в `Settings → Users` (батч `ListTeamsByUsers`, warn-чип рассинхрона). Смежно: резолв current_team по членству (§18.9), невалидный UUID `:id`→404 (Sentry NEXUS-7). Keyset-пагинация логов `(date_request, ID)` — фикс стопора скролла на плотных секундах. Режим подсчёта уникальных точно/приблизительно (`metrics_approx_counts`, HLL ~3× быстрее). Скил `nexus-prod`

<a id="45"></a>

### §45 — Смена **команды по умолчанию** пользователя прямо в списке `Settings → Users` — клик по чипу команды в колонке «Команды»

[45-user-default-team.md](45-user-default-team.md)

Смена **команды по умолчанию** пользователя прямо в списке `Settings → Users` — клик по чипу команды в колонке «Команды». `PUT /api/users/:id/default-team` (admin) с валидацией членства (нельзя сделать дефолтной чужую команду → 400). Связан с §18.9 (резолв current_team по членству) и §44.G (колонка «Команды», warn-чип рассинхрона)

<a id="46"></a>

### §46 — Персистентный статус «Down» узла через Redis

[46-node-status-redis.md](46-node-status-redis.md)

**Персистентный статус «Down» узла через Redis** (переживает рестарт). §41-гаудж `nexus_node_last_request_error` in-memory — теряется при деплое, и все узлы ложно показывают «OK». Sender пишет исход последнего вызова в Redis (`nexus:node:last_error:<path>`), Web читает оттуда (fallback на Prometheus). Подтверждено на бою: statusnpd «OK» после деплоя, хотя последний запрос упал

<a id="47"></a>

### §47 — Доработка фильтра логов узла и деталей лога

[47-logs-filter-refinements.md](47-logs-filter-refinements.md)

**Доработка фильтра логов узла и деталей лога** (развивает §33.4/§42/§44). §47.1 — клик по столбцу графика по сегментам (баг-фикс §33.4): красный сегмент → логи `status=err`, синий → `status=all` за окно бакета; было `onlyErrors: errors>0` → бакет с любой ошибкой открывал только ошибки (4 из 19). §47.2 — поле «Параметры» в детали лога над телами request/response, лениво из уже отдаваемого `parameters`, скрыто при пустом. §47.3 — убран per-node процент ошибок из Overview (частичный реверс §44); общий `error_rate` в шапке сохранён. §47.4 — кликабельный спарклайн на карточке узла дашборда: клик по столбцу открывает логи узла за окно бакета (дип-линк `/nodes/:id?tab=logs&from&to`, `useSearchParams` в NodeDetail), как клик по графику узла

<a id="48"></a>

### §48 — Расширенный поиск по логам узла (log-search v2)

[48-log-search-extended.md](48-log-search-extended.md)

**Расширенный поиск по логам узла (log-search v2)** (развивает §7.4/§42/§47). Мини-язык `q`: `&`=И, `\|`=ИЛИ, `-`=НЕ, префиксы `url:`/`params:`/`req:`/`resp:`, `\`-экранирование; поиск теперь и по колонке `parameters`. Кнопки-тумблеры в поле как в VS Code: Aa (регистр), ab\| (целое слово), .* (regex — весь ввод одно RE2, мини-язык отключён); невалидный regex → 400. Один парсер/матчер `internal/domain/logsearch` для SQL (CH `position*`/`match`) и in-memory зеркала live-tail. Новые фасеты: `GET /nodes/:id/logs/methods` (distinct `method`, лениво при открытии дропдауна) и `/logs/date-range` (min/max дат → `min`/`max` полей дат, лениво при фокусе). Поля IP/Host убраны из UI (API-параметры сохранены). Анализ производительности: field-scoped термы не читают тела, keyset+LIMIT, skip-индексы — future work

<a id="49"></a>

### §49 — Избранные команды

[49-favorite-teams.md](49-favorite-teams.md)

**Избранные команды** (развивает §18/§45). Отображаемое имя команды без slug в шапке и списке переключателя (кастомный Popover вместо `<select>`); звезда «в избранное» возле команды; секция «Избранное» в сайдбаре — клик переключает команду, drag-and-drop (`@dnd-kit`) меняет порядок. Хранение пер-пользовательское в PG: `user_team_favorites(user_id, team_id, position)` с составным FK на `user_teams` ON DELETE CASCADE (инвариант «избранное ⊆ членство»); `favorites` в `GET /api/me/teams` + `PUT /api/me/favorite-teams` (full-replace, session-only)

<a id="50"></a>

### §50 — Кеш узла по реальной команде + видимость редиректов + breaker

[50-node-cache-teamslug-redirects.md](50-node-cache-teamslug-redirects.md)

**Кеш узла по реальной команде + видимость редиректов + breaker** (боевой баг + §18/§9.2). Web писал/инвалидировал ключ кеша `node:default:<path>`, а Receiver читает `node:<team_slug>:<path>` — для узла вне команды default правки (target_url, статус, **удаление**, перенос) не доходили до Receiver до Redis-TTL (до 5 мин). Фикс: ключ по реальному slug (`resolveCacheTeamSlug`), креды в кеше **шифруются** (Receiver делает Decrypt). Видимость 3xx-редиректов Sender: `CheckRedirect` логирует хопы (Info; Warn при POST→GET с потерей тела), дописывает сводку в `reason` лога (видно в UI «Причина»), `redactURL` режет query; следование редиректам оставлено. §50.4: circuit breaker не открывается по 4xx (инцидент site/push — 422 NotRegistered блокировали валидные пуши)

<a id="51"></a>

### §51 — Управление логированием сервисов

[51-service-logging.md](51-service-logging.md)

**Управление логированием сервисов** (ТЗ зафиксировано, реализация не начата). Служебные slog-логи всех трёх процессов в UI: консоль follow-tail отдельным пунктом сайдбара «Логи» (admin) — чипсы сервисов, поиск, Live с паузой, скачивание; runtime-смена уровня без рестарта (`LevelVar` в собственной сборке цепочки хендлеров + `app_settings.logging.level` + reload-шина на все сервисы); доставка через Redis-кольцо `nexus:logs:<service>` (LPUSH+LTRIM+EXPIRE, неблокирующий шиппер, маскировка sensitiveKeys). SysLog/SSE/персистентное хранилище — вне scope

<a id="52"></a>

### §52 — Трёхсостоянье статуса узла OK / Degraded / Down

[52-node-degraded-status.md](52-node-degraded-status.md)

**Трёхсостоянье статуса узла OK / Degraded / Down** (развивает §41/§46/§50.4). Продолжение инцидента site/push: серия 422 красила живой узел в Down (флаг «последний вызов не-2xx» булев). Новое: `domain.NodeOutcome` — ok (2xx) / degraded (не-2xx < 500, жёлтый бейдж) / down (транспорт или 5xx); граница = upstreamHealthy §50.4. Gauge `nexus_node_last_request_error` расширен до 0/1/2 (max по репликам = худшее), Redis-значение — намеренно другая кодировка `"1"`=down/`"2"`=degraded (legacy/rolling-совместимость, матрица в разделе). API: `last_outcome` аддитивно, `last_error` back-compat. Счётчики ошибок §44 и `incomplete_total` не меняются

<a id="53"></a>

### §53 — Копирование узла

[53-copy-node.md](53-copy-node.md)

**Копирование узла** (развивает §3.3/§5.5/§18/§23/§26). `POST /api/nodes/{id}/copy` (manager+): серверный клон всех настроек **включая креды** (decrypt→re-encrypt внутри бэкенда, через API не проходят) с новым `path` в той же команде; копия всегда `paused`; ссылки allowlist-хостов клонируются в той же UoW-транзакции со снимком; аудит `node.copy` с провенансом source_node_id; CH-таблица сохраняется (§37 атрибутирует по node_id). UI: кнопка «Копировать» в шапке NodeDetail + диалог с префиллом `<path>-copy`

<a id="54"></a>

### §54 — Сохранение фильтров рабочего стола

[54-overview-filter-persistence.md](54-overview-filter-persistence.md)

**Сохранение фильтров рабочего стола** (развивает §7.3/§28.4/§44.B). Баг-репорт: поиск/метод/статус/период сбрасывались при уходе на узел и возврате («Назад» браузера или кнопка «Узлы»). Гибрид: URL — источник истины (`?q=&method=&status=&range=` \| `from`+`to`, имена симметричны `periodParams()`), `sessionStorage` — зеркало на случай перехода, теряющего query (кнопка «Узлы» = `NavLink to="/"`). Сериализуются только отличия от дефолта → чистый URL при дефолтных фильтрах и живая звёздочка §44.B; выбран `sessionStorage`, а не `localStorage` (не вытесняет звёздочку, фильтр не «прилипает» на недели) и не PG (§49 — оверкилл, шаринг покрыт URL). Грабли: `save` строго до `setParams` (иначе очистка воскресает), debounce поиска ~300 мс (Safari троттлит `replaceState`), восстановление через `replace` (Back не ломается)

<a id="55"></a>

### §55 — Dry-run: реальный вызов target

[55-dry-run-real-call.md](55-dry-run-real-call.md)

**Dry-run: реальный вызов target** (развивает §7.5.1/§4/§23/§32.2/§9.5/§46/§52). Боевой инцидент: узел висел 30с, а dry-run упирался в `auth.incoming` и не доходил до сути. Диалог доведён до §7.5.1: chips «Заголовки»/«Query» + подсказка, какое поле ждёт узел, чекбокс mock (вкл по умолчанию) + предупреждение при снятии; кнопка «Тестовый запрос» ещё и на странице просмотра узла (manager+). Реальный режим идёт **через Sender по gRPC** (тот же путь и клиент, что боевой трафик: редиректы §50, retry, лимит тела §43) — не своим клиентом Web (другой контейнер → ложный успех) и не через Receiver (тот резолвит узел из БД, а конфиг несохранён). Новое поле `bool dry_run = 30` в `SendRequest` гасит побочку: метрики §6, gauge §41/§52, персист статуса §46 и **circuit breaker §9.5/§50.4** (иначе тест по мёртвому адресу красил бы живой узел в Down и отдавал 503 боевому трафику); CH — двойной гейт `logging_enabled && !dry_run`; страховка `node_path=__dryrun_<path узла>`. Безопасность: реальный режим проходит self-reference §32.2 (сейчас его в dry-run нет) и allowlist §23; аудит различает mock/реальный. Порядок деплоя: Sender → Web

<a id="56"></a>

### §56 — Синхронизация схемы ClickHouse существующей таблицы (ALTER)

[56-ch-schema-sync.md](56-ch-schema-sync.md)

**Синхронизация схемы ClickHouse существующей таблицы (ALTER)** (развивает §19/§4.3/§22/§26; закрывает ловушку C.1). Смена шаблона/CH-настроек не применялась к уже созданной таблице (`CREATE TABLE IF NOT EXISTS` = no-op). §56 применяет её через `ALTER`: чистый планировщик `PlanSchemaSync` диффит целевой шаблон против снимка существующей таблицы (`system.columns`/`data_skipping_indices`/`tables`) и выдаёт ALTER-операторы (CODEC / ADD·DROP INDEX / MODIFY·REMOVE TTL) + список неприменимого (движок/ORDER BY/PARTITION BY → нужна пересоздача). Модель **предпросмотр + явное применение** (не побочка сохранения: ALTER'ы тяжёлые/частично необратимы): `POST /nodes/{id}/ch-schema/plan` (read-only DDL) → оператор видит точный DDL → `apply` (аудит `node.ch_schema_sync`, manager+). Нормализация CODEC — best-effort; `ADD INDEX` без авто-`MATERIALIZE` (историю оператор материализует сам)

<a id="57"></a>

### §57 — Гарантированная инвалидация конфига узла в Receiver

[57-node-cache-invalidation.md](57-node-cache-invalidation.md)

**Гарантированная инвалидация конфига узла в Receiver** (развивает §9.2/§50/§51). Окно рассинхрона: write-through в Redis из Web молча становится no-op при провале резолва team-slug → старый конфиг (в т.ч. авторизация) живёт до TTL (до 300 с prod); L1-кеш Receiver'а Web инвалидировать не мог (до 2 с). Выделенный pub/sub канал `nexus:nodes:invalidate` ([platform/nodeevents](../../internal/platform/nodeevents/nodeevents.go)): Web публикует событие (team_id+path[+old_path]) после commit в Create/Update/Delete/Move/SetStatus (best-effort), Receiver подписан → резолвит team_id→slug → выселяет узел из L1 (`L2Reader.Invalidate`) и Redis (`DEL`), следующий запрос перечитывает свежий конфиг из PG. Публикация по team_id, а не slug: провал резолва slug на Web (тот же сбой, что ломает write-through) не блокирует инвалидацию — slug резолвит Receiver. Остаточное окно — только полный отказ Redis в момент публикации (TTL-страховка)

<a id="58"></a>

### §58 — Поделиться узлом

[58-node-share.md](58-node-share.md)

**Поделиться узлом** (развивает §18/§26/§53/§7.4). Кнопка «Поделиться» копирует ссылку на страницу узла в UI (`${origin}/nodes/{id}`, team-независимую) — на просмотре и в форме правки, доступна всем ролям. При открытии такой ссылки из другой команды сессия авто-переключается на команду узла: резолвер `GET /api/nodes/{id}/team` (session-only, проверяет членство) сообщает команду узла ДО загрузки самого узла (team-scoped `GET` вернул бы 404), хук `useEnsureNodeTeam` один раз переключает команду (`POST /api/me/switch-team`) и залипает на `ready`. Если команда узла пользователю недоступна → «Узел не доступен» (no-leak 404). Аудит прав кнопок узла: закрыта дыра — Replay был доступен `viewer` (группа `authed` + кнопка без гейта), перенесён в `authedManager`+`RequireSessionOnly`, на фронте (LogsTab/QueueTab) disabled для viewer

<a id="59"></a>

### §59 — Мини-графики в списке узлов, перенос узла из формы, конфиг узла и копирование URL лога

[59-nodes-ui-charts-config.md](59-nodes-ui-charts-config.md)

**Мини-графики в списке узлов, перенос узла из формы, конфиг узла и копирование URL лога** (развивает §22/§18/§21/§47, frontend-only). Табличное представление списка узлов получает мини-график трафика вместо кнопки «Перенести» — тот же `Sparkline` и те же данные `/api/metrics/nodes`, что в карточках (новых запросов нет), с тултипом по бакету и кликом → логи за окно бакета. Кнопка «Перенести» убрана из обоих представлений и переехала в форму правки узла между «Отмена» и «Поделиться» (admin-гейт сохранён; после переноса — уход на список, т.к. узел стал чужим). Read-only вкладка «Конфиг узла» дополнена командой-владельцем (имя резолвится по членствам — API узла отдаёт только `team_id`) и списком передаваемых заголовков. В журнале запросов полный URL стал копируемым: при наведении на обрезанную ячейку всплывает блок с адресом и кнопкой «Скопировать» — на popover с ручным управлением, т.к. обычный tooltip в плотной таблице закрывался от наведения на соседнюю строку и клик уходил в раскрытие записи (проверено на стенде). Проверено и подтверждено без правок кода: чтение логов прекращается при закрытии консоли/уходе со страницы

<a id="60"></a>

### §60 — Перенос узла не утаскивает общую таблицу логов

[60-node-move-shared-table.md](60-node-move-shared-table.md)

**Перенос узла не утаскивает общую таблицу логов** (чинит дефект §18 Move). `RENAME TABLE` выполнялся безусловно, хотя `clickhouse_table` штатно делит семейство узлов одного сервиса: перенос одного узла уносил общую таблицу в БД целевой команды, а остальные оставались со ссылкой на несуществующую — логирование ломалось молча, наружу шло только `code: 60, Unknown table` (на стенде перенос 1 узла из 176 обезглавил 175). Теперь считается число других узлов на той же таблице (по всем командам, без team-scope): личная — переезжает как раньше; общая — остаётся у прежней команды вместе с историей, а переехавшему узлу создаётся своя таблица по его шаблону. Попутно: занятое имя в целевой БД больше не роняет `RENAME` (пропуск, узел пишет в существующую). PG-запись остаётся авторитетной, все CH-операции — best-effort; при неизвестном статусе таблицы поведение прежнее

<a id="61"></a>

### §61 — Атрибуция записей на общей таблице логов и предпросмотр переноса

[61-log-attribution-and-move-preview.md](61-log-attribution-and-move-preview.md)

**Атрибуция записей на общей таблице логов и предпросмотр переноса** (продолжение §60, развивает §37/§18/§7.4). Фильтр `node_id = <id> OR node_id = ''` засчитывал записи без идентификатора ЛЮБОМУ узлу таблицы: на общей таблице узел видел чужие строки, после переноса — из другой команды (на стенде у переехавшего узла «появились» 590 201 чужая строка). Теперь послабление действует только на личной таблице; на общей — строго свой `node_id`; статус неизвестен → прежнее мягкое правило. Цена: карта «таблица → число узлов» считается ОДНИМ запросом, кешируется на минуту, обновляется вне блокировки в одной горутине, после неудачи не повторяется чаще 15 с (иначе лежащая БД получала бы запрос на каждое обращение к логам) и переживает отмену запроса пользователя. Плюс `GET /api/nodes/{id}/move-preview`: сообщает ДО переноса, что таблица общая либо что имя в целевой команде занято (узел подключится к чужим данным, а не начнёт с пустой) — диалог переноса показывает это предупреждением, сам перенос дублирует в лог

<a id="62"></a>

### §62 — Глобальный поиск узлов + история поиска

[62-global-node-search.md](62-global-node-search.md)

**Глобальный поиск узлов + история поиска** (развивает §18/§26/§49/§54/§58). Поле поиска в шапке ищет узлы во ВСЕХ командах пользователя (`GET /api/search/nodes`, session-only, `ListNodesFilter.TeamIDs` → `team_id = ANY`, обход членств как §58, обогащение имён команд из `ListUserTeams` без лишних запросов); выбор результата → `navigate(/nodes/:id)`, команду переключает существующий `useEnsureNodeTeam` §58; введённый `q` не очищается и переживает «Назад» через `sessionStorage` (`nexus.globalsearch.q`, не URL — топбар глобален). Префикс `/api/search/*`, а не `/nodes/search` (конфликт static-сегмента с wildcard `:id` в gin). История поиска — последние 10 строк на пользователя в PG (`user_search_history`, миграция 0025, образец §49; FK на `users` ON DELETE CASCADE; дедуп PK+`ON CONFLICT`; cap+trim в usecase; **без audit** — высокочастотно), ОДНА общая для глобального поиска и поля «Поиск» Overview; API `GET/POST/DELETE /api/me/search-history` (session-only, `user_id` из сессии); триггеры записи — выбор результата / Enter / blur непустого (не префиксы)

<a id="63"></a>

### §63 — Автор создания и последнего изменения узла

[63-node-author.md](63-node-author.md)

**Автор создания и последнего изменения узла** (развивает §21/§26/§59). В инфо-вкладке «Конфиг» узла — строка «Создано» (дата + `Автор: <логин создателя>`, всегда) выше строки «Обновлено» (дата + `Автор: <логин редактора>`, показывается только если узел меняли: критерий `updated_at ≠ created_at`). Источник — две новые колонки-логина `nodes.created_by`/`updated_by` (миграция 0026, `VARCHAR`, образец `node_allowed_hosts.created_by`), пишутся в тех же UPDATE/INSERT, что бампают `created_at`/`updated_at` (`Create`/`Copy`→created_by; `Update`/`SetStatus`/`Move`/allowlist-snapshot→updated_by; сигнатура `UpdateAllowedHostsSnapshot` +`updatedBy`). Не аудит-лог (retention чистит, /api/audit только manager+, доп. запрос на Get) — автор всегда в лад с датой, виден всем ролям (`NodeResponse`, логин не секрет). Без бэкфилла: у узлов до 0026 «Автор: —»

<a id="64"></a>

### §64 — Ручная (внешняя) таблица логов ClickHouse

[64-manual-external-table.md](64-manual-external-table.md)

**Ручная (внешняя) таблица логов ClickHouse** (развивает §19/§37/§56/§61). Режим «Nexus как фронт логирования»: в CH-таблицу пишет посторонний сервис, Nexus только читает логи и считает по ним счётчики. До раздела «ручная» таблица (пустой `clickhouse_template_id`) обслуживалась как обычная и была уязвима на четырёх путях — провижининг по дефолтному шаблону, стартовые ALTER'ы обоих сервисов с backfill-мутациями, §56-синхронизация и, самое опасное, housekeeping: `DROP PARTITION` сносит партицию ЦЕЛИКОМ, а не строки узла (дефолт retention 90 дней). Новый флаг `nodes.external_table` (миграция 0027) делает таблицу неприкосновенной на всех четырёх; перенос узла в другую команду перестаёт ребейзить её имя на БД команды (иначе узел ушёл бы на несуществующее имя, а таблица осталась без читателя). Та же миграция разово проставляет дефолтный шаблон legacy-узлам с пустым `template_id` — иначе смена семантики молча выключила бы им retention. Структуру внешней таблицы Nexus не правит, поэтому её пригодность проверяется явно: `POST /api/ch-tables/verify` сверяет колонки и типы с `RequiredLogColumns` (лишние колонки допускаются, `DateTime('UTC')` == `DateTime`, `Nullable`/`LowCardinality` — расхождение), работает и для несохранённого узла. Форма создания узла заодно получает разумные дефолты: шаблон по умолчанию вместо «ручной», редактируемый префикс `<БД команды>.` в имени таблицы и включённый лимит тела из `web.node_default_max_body_size` (50000)

<a id="65"></a>

### §65 — Команда узла на форме и представление «только имя»

[65-node-form-team-display.md](65-node-form-team-display.md)

**Команда узла на форме и представление «только имя»** (развивает §18/§21/§58/§59). Форма узла получает read-only строку `Команда: <имя>` вверху правой колонки (над «Предпросмотром»): правка — `team_name` из резолвера §58 (ключ `["node-team", id]` уже закеширован `useEnsureNodeTeam`, второго запроса нет), создание — имя текущей команды сессии из членств. Представление команды в UI узла унифицировано: **только имя** — на вкладке «Конфиг» убраны `(slug)` и фолбэк на сырой UUID (имя недоступно → «—»). Новых эндпоинтов нет

<a id="66"></a>

### §66 — Отображаемое имя пользователя

[66-user-display-name.md](66-user-display-name.md)

**Отображаемое имя пользователя** (развивает §7.1/§7.9/§26/§63). Обязательное поле «Имя»: колонка `users.name` (миграция 0028, разовый backfill `name = login` — администратор правит имена руками), `name` обязателен в `POST/PUT /api/users`, отдаётся в `userResponse`/`meResponse`/`teamMemberResponse`, поиск ILIKE и по имени. Интерфейс показывает имя вместо логина (сайдбар-чип, Users, участники команд; логин остаётся вторичной строкой на админ-экранах — это кредентиал). Подписи автора — снапшотом: `Session.Name` → `Actor.UserLogin = DisplayName()` (фолбэк логин для сессий до деплоя) → `nodes.created_by/updated_by` §63 и `user_audit.user_login` пишутся именем; резолв на чтении невозможен (users admin-only, пользователь удаляем). Старые записи остаются с логином (= имени на момент миграции). След переименования — в аудите (`name`+`prev_name`)

<a id="67"></a>

### §67 — Хост клиента в логах (reverse-DNS) + фильтр + счётчик «Всего»

[67-client-host-rdns.md](67-client-host-rdns.md)

**Хост клиента в логах (reverse-DNS) + фильтр + счётчик «Всего»** (развивает §4.3/§42.10/§48/§64). Колонка `client_host String` **AFTER IP** в `RequiredLogColumns` (новые таблицы — из шаблона, существующие — стартовый ensure `EnsureClientHostColumn`; внешние §64 — ручной ALTER владельца, SQL обязателен в описании релиза). Заполняет Sender: порт `HostResolver` + `internal/platform/rdns` — `Lookup` с нулём I/O (только L1), промах → фоновый резолв (Redis-кеш `nexus:rdns:<ip>` с TTL позитив/негатив → PTR-lookup, singleflight, fail-open; `rabbitmq://…` §27.10 → пусто); конфиг `sender.rdns`. UI: фасет `GET /nodes/{id}/logs/client-hosts` + cmdk-фильтр «Хост клиента» во втором ряду расширенных фильтров (колонки в таблице логов НЕТ, в DTO записи не отдаётся); фильтр работает в snapshot/live/count. Счётчик «Показано N из M»: `GET /logs/count` — `count()` под теми же фильтрами (общий `searchConds` с Search, `before_id` игнорируется), таймаут 10с → мягкая деградация; в Live скрыт. Деплой-окно внешних таблиц: INSERT буферизуется в Kafka-retry §38, facet деградирует пустым списком (`isMissingColumnErr`), verify показывает Missing

<a id="68"></a>

### §68 — Поддержка multipart/form-data

[68-multipart-form-data.md](68-multipart-form-data.md)

**Поддержка multipart/form-data** (развивает §4.3/§22.2/§42.10/§7.4.1/§43). Полная проброска тела с вложениями отправитель→получатель во всех видах отправки (sync/async/RabbitMQAsync/dry-run) — тело везде непрозрачные байты, `Content-Type` с `boundary` дословно, кода не потребовалось. Размер сообщения уже честный: `request_size`/`response_size` считаются по полному телу до усечения (вложения учтены). В ClickHouse тело вложения НЕ хранится — вместо него §68-плейсхолдер со сводкой частей (имя поля/`filename`/тип/размер, без содержимого; потолки 50 частей / скан 1000; безопасный fallback при неразобранном теле), точка подстановки — `SendUsecase.Send` (`logBodyCopy`, симметрично для запроса и multipart-ответа). Multipart освобождён от пер-узлового `max_body_size` (тело в CH и так не пишется); действуют только транспортные капы (`receiver.max_body_bytes` 5 МиБ, Kafka ~10 МиБ). Replay multipart-записи отклоняется 422 (`ErrReplayBodyMultipart`, детект `IsMultipartLogPlaceholder`), ручной override тела разрешён; UI показывает warn-подсказку и дизейблит кнопку. Без миграций/новых конфиг-ключей. Ограничение: записи до §68 (сырое тело) детект не ловит

<a id="69"></a>

### §69 — Вкладка «Очередь» для всех типов узлов, схема `target_url`, пересборка адреса доставки

[69-queue-tab-and-target-url.md](69-queue-tab-and-target-url.md)

**Вкладка «Очередь» для всех типов узлов, схема `target_url`, пересборка адреса доставки** (развивает §34/§35/§36/§3.3–3.4). Разбор боевого инцидента 2026-07-27: узел сохранили с `target_url` без схемы → все доставки падали `unsupported protocol scheme ""`, а после правки конфига застрявшие async-сообщения повторялись ещё сутки, и очистить их из UI было нельзя. §69.1 — вкладка доступна у `request`/`requestAsync`/`RabbitMQAsync`; у sync секция «Ожидают отправки» и peek Kafka отсутствуют (очереди нет), «Неудачные доставки» с replay/очисткой работают у всех; тексты паузы/подсказок/подтверждений для sync отличаются по смыслу (запросы отклоняются, а не копятся; авто-повтора нет). §69.2 — при `url_mode=static` непустой `target_url` обязан быть абсолютным http(s)-адресом с хостом (`ErrNodeTargetURLScheme` → 400 + `node.validation.target_url_scheme`, зеркало в `nodeValidation.ts`, `TrimSpace` в `SetDefaults`); при `from_request` не проверяется — поле скрыто, остаточное значение не должно блокировать сохранение; общий хелпер `domain.AbsoluteHTTPURL` переиспользован резолвером Receiver'а и `ValidatePublicBaseURL`. §69.3 — для static адрес доставки собирается заново перед каждой отправкой (свежий `target_url` + хвост path-passthrough + query конверта) в `buildSendInput`, поэтому чинятся все три пути (consumer, delay-топик §3.6, DLQ §36); `from_request` и сбой разбора → адрес из конверта; ограничение — правка query внутри `target_url` на застрявшие сообщения не действует. §69.4 — `List`/`purge` не сканируют топики для sync-узлов, `purge-failed` не пишет им tombstone'ы. Без миграций и новых конфиг-ключей

<a id="70"></a>

### §70 — Несколько нод Nexus на одном ClickHouse

[70-multi-instance-clickhouse.md](70-multi-instance-clickhouse.md)

**Несколько нод Nexus на одном ClickHouse** (развивает §18/§19/§4.3/§56/§64/§14/§6). Нода = самостоятельное развёртывание со своими PostgreSQL/Redis/Kafka и общим хранилищем логов. Идентификатор `instance.id` (пусто = текущая нода, иначе 1–8 символов, тестовая — `kz`) разводит имена баз: `nexus_<id>_<slug>`; он же тег Sentry, метка `nexus_instance` и атрибут логов. Разведения имён мало (слаг допускает `_`, поэтому `kz_edo` и `kz`+`edo` дают одно имя), поэтому вводится **маркер владения** — служебная таблица `__nexus_owner` (`TinyLog`, невидима для поиска бесхозных таблиц) с атомарным захватом через `CREATE TABLE` без `IF NOT EXISTS`. Гейт закрывает всё разрушающее: `DROP PARTITION` housekeeping'а (сносил партицию целиком по чужому retention), удаление «бесхозных» таблиц, `ALTER` §56, стартовые `ADD COLUMN`/мутации размеров тел, `CREATE`/`RENAME` таблиц и баз, `DELETE` неудачных доставок, послабление `node_id=''` §61. Первый запуск с пустым `instance.id` при существующей `nexus_default` останавливается; смена идентификатора на живой ноде запрещена. Межнодовая работа разрешена только через внешнюю таблицу §64 — и там осознанно **и чтение, и запись**. Redis/Kafka/Prometheus разделять между нодами нельзя (pub/sub-каналы, имена топиков и групп, агрегация запросов панели)

<a id="71"></a>

### §71 — Персональные предпочтения пользователя: дефолтный период рабочего стола per-team

[71-user-preferences.md](71-user-preferences.md)

**Персональные предпочтения пользователя: дефолтный период рабочего стола per-team** (развивает §44.B/§54/§18). Дефолтный период жил в `localStorage` (`nexus.overview.period`) — один ключ на браузерный профиль, без привязки к пользователю и команде: у оператора разные команды означают разные горизонты наблюдения, настройка не переезжала на другое устройство, а два человека за одной машиной перетирали дефолты друг другу. Вводится generic-хранилище `user_preferences` (`user_id`, nullable `team_id`, `key`, `value JSONB`, миграция 0031) + `GET/PUT /api/me/prefs`; первый ключ — `overview.period`, будущие префы (§48 «сохранённые фильтры per-user») ложатся туда новым `key` без миграции и правки бэкенда. уникальность даёт индекс по выражению `COALESCE(team_id, …)` — иначе upsert глобальных префов превращается в append; `UNIQUE NULLS NOT DISTINCT` не подходит (PostgreSQL 15+, а бой на 12); два FK (составной на `user_teams` для инварианта «преф ⊆ членство» и прямой на `users` для строк с `team_id IS NULL`). Значение непрозрачно для сервера, контракт держит клиент; чтение при сбое хранилища деградирует в пустой список, а не в 500 — рабочий стол ждёт префы перед запросом метрик. Резолв: преф команды → глобальный преф → системные 24ч. Переключение команды всегда даёт её период — сбрасывается даже выбранный вручную (первое появление `teamId` сбросом не считается, поэтому прямая ссылка `?range=…` при открытии уважается); в сессионное зеркало §54 период не пишется, так что возврат на «Узлы» тоже показывает дефолт команды. Прежнее localStorage-значение разово мигрирует в глобальный преф (удалить механизм через два релиза). Вне scope — вкладки узла и Kafka-монитор (остаются на 24ч), DELETE-эндпоинт

<a id="72"></a>

### §72 — Серверная фильтрация логов узла

[72-logs-server-side-filter.md](72-logs-server-side-filter.md)

**Серверная фильтрация логов узла** (развивает §7.4/§35/§44/§48/§64/§67). Боевой инцидент: при фильтре «Ошибки» шапка показывала «Показано 3 из 33», скролл не шёл, остальные 30 ошибок посмотреть было нельзя — быстрые фильтры применялись в браузере к уже загруженной странице, а счётчик «из M» считался сервером по всей таблице. §72.1 — семантика приведена к полному дополнению (`ok = done=1 AND 200<=status<400`, `err = NOT ok`): до этого запись с 3xx не проходила НИ ОДИН фильтр и пропадала из UI, а незавершённая с кодом 2xx числилась успехом; предикат один на SQL (`condLogOK`), live-tail (`logRecordOK`) и подсветку строк (`isLogOK`), семантика `done` не тронута (на ней KPI §35 и счётчики §44). §72.2 — параметры запроса собирает единственный модуль `lib/logsQuery.ts` для списка, счётчика и SSE-стрима; `status`/`done` обязаны входить в `queryKey` (иначе react-query отдаёт прежний кеш и фильтр снова лишь прячет строки), клиентский пост-фильтр удалён, дип-линки §33.4/§35/§47.1 фильтруются первым же запросом, live-буфер чистится при смене фильтра. §72.3 — keyset-пагинация вынесена в общий хук `useInfiniteLogs`, «Неудачные доставки» вкладки «Очередь» (был жёсткий `limit=50` вообще без пагинации) листаются скроллом. §72.4 — временное окно дублируется по колонке партиционирования `date_create` с запасом ±1 день: замер 200 000 строк дал 200 000 прочитанных строк и 3 части против 8 192 и 1 части; гейт `external_table` §64 обязателен (integration-подтест показывает потерю записи без него), границы считаются в UTC, сужение действует только при заданном окне. §72.5 — возврат к верху схлопывает накопленные страницы (авто-рефетч перезапрашивал все 20 сразу); `maxPages` не подходит — ломает накопительный список §44.K. Без миграций и новых конфиг-ключей

<a id="73"></a>

### §73 — Реестр инстансов в интерфейсе

[73-instances-registry.md](73-instances-registry.md)

**Реестр инстансов в интерфейсе** (развивает §70; опирается на §30/§34.3, §9.6, §26, §7.13). §70 ввёл понятие инстанса — самостоятельного развёртывания шины со своими PostgreSQL/Redis/Kafka, — но оставил его невидимым: каждая нода знает только себя (`instance_identity` — синглтон). Вкладка **Настройки → Инстансы** (admin-only) показывает соседние развёртывания: название, адрес-гиперссылка, код инстанса, версия, статус; переход в соседа — в новой вкладке. §73.1 — терминология: «узел» = маршрут шины (`domain.Node`), «инстанс» = развёртывание (`domain.PeerInstance`); раздел назван «Инстансы», а не «Ноды», чтобы не сливаться с разделом «Узлы». §73.3 — **токен не нужен и на удалённой стороне менять нечего**: версия и активность снимаются с уже публичных `GET /api/version` и `GET /ready`, опрашиваемых параллельно; опрашивает сервер, а не браузер (CORS не настроен, CSP задаёт `connect-src 'self'`, плюс снимается mixed-content). §73.4 — таблица `peer_instances` (миграция 0032) отдельно от `instance_identity`, без `team_id`, уникальность по `lower(base_url)`, кеш последней пробы для мгновенной отрисовки; адрес нормализуется и обязан быть origin'ом без пути и userinfo. §73.5 — семь admin-only маршрутов под session-cookie; недоступность соседа — его статус, а не ошибка запроса (200). §73.8 — границы защиты: редиректы не выполняются, тело читается ограниченным ридером, наружу идут только распарсенные поля (ни сырого тела, ни `checks` из `/ready`); приватные диапазоны намеренно НЕ блокируются — риск принимается ролью admin. Два конфиг-ключа: `web.instance_probe_timeout_ms`, `web.instance_probe_rate_limit_per_min`

<a id="74"></a>

### §74 — Безопасный откат на предыдущую версию

[74-safe-rollback.md](74-safe-rollback.md)

**Безопасный откат на предыдущую версию** (развивает §5.1/§14/§6/§70). Стратегия эксплуатации 24/7 — «при критическом дефекте возвращаемся на предыдущую версию, потом чиним», — не работала: откаченный Web/Receiver вообще не стартовал (`no migration found for version 32` → `exit 1`), потому что `golang-migrate` требует, чтобы версия из `schema_migrations` существовала в каталоге миграций образа; тем же гейтом блокировался и `--migrate-down` старым образом, то есть оператор, успевший пересобрать старый тег, оставался без инструмента отката. §74.2 — контракт схемы (только аддитивные миграции, `ADD COLUMN` nullable либо `NOT NULL DEFAULT`, никаких `SELECT *`, удаление колонки — через два релиза по expand/contract): именно он делает откат кода безопасным без отката схемы. §74.3 — старт при схеме новее бинаря **разрешён по умолчанию** (без ключей конфига и флагов: правка `config.yml` на боевом сервере в аварии — те же потерянные минуты), но объявляется громко — запись уровня `error` (уровень выбран ради Sentry: порог `sentry.level` = error, `warn` туда не доедет), метрики `nexus_pg_schema_version`/`nexus_pg_schema_ahead` и алерт `NexusSchemaAheadOfBinary` при удержании >15 мин; `dirty` по-прежнему валит старт. §74.4 — `--migrate-force <N>` снимает `dirty` и объявляет версию, **SQL не выполняя** (схему доводит оператор), номер сверяется с каталогом. §74.5 — образы приложения версионируются перед обновлением (`scripts/deploy/images.sh tag/rollback/list`), иначе `up --build` перетирает `:latest` и откат превращается в пересборку трёх образов. §74.6 — строка «Откат: N миграций / без отката схемы» в каждом релизе CHANGELOG, значение готовит `scripts/release/rollback_info.py`. §74.7 — инварианты процедуры: down выполняется образом НОВОЙ версии до пересборки, при остановленных сервисах. Вне рамок — горизонтальное масштабирование (отдельное ТЗ), автоматический откат, откат ClickHouse/Kafka/Redis (не требуется). Без миграций

<a id="75"></a>

### §75 — Размер топиков Kafka на экране мониторинга

[75-topic-size-jmx.md](75-topic-size-jmx.md)

**Размер топиков Kafka на экране мониторинга** (развивает §31, опирается на §6/§13). Колонка «Размер» в таблице «Топики» с самого появления раздела показывала прочерк: поле `size_bytes` не заполнялось никогда, и вопрос «сколько занимает очередь» решался через `ssh` на брокер. §75.1 — разбор источников: админ-протокол через `segmentio/kafka-go` размер НЕ отдаёт (`DescribeLogDirs` в библиотеке нет ни методом, ни сообщением в `protocol/`), `kafka_exporter` его не экспонирует ВОВСЕ (только партиции/offsets/lag — то, что Nexus считает сам), единственный источник — JMX брокера (`kafka.log:type=Log,name=Size`) → метрика `kafka_log_log_size{topic,partition}` в именовании официального `examples/kafka-2_0_0.yml`. §75.2 — агент подключается **javaagent внутрь процесса брокера** (свой образ `deploy/docker/kafka.Dockerfile` + минимальный `deploy/kafka-jmx.yml` + `KAFKA_OPTS` в трёх compose + job `kafka-jmx` на `kafka:7071`): standalone-экспортёр требовал бы JMX RMI (фиксация `java.rmi.server.hostname`, второй порт) и стороннего образа, официального у jmx_exporter не существует. Эксплуатация: применение = пересоздание контейнера брокера (простой 30–60 с, `requestAsync` отвечает ошибкой), ошибка в конфиге агента роняет БРОКЕР (JVM не стартует с битым javaagent), образ Kafka становится собираемым, причём без сети — jar агента лежит в `deploy/vendor/` (подмена версии/зеркала через `JMX_AGENT_SRC`), в версионировании образов §74.5 брокер не участвует. Отдельная грабля, найденная стендом: `KAFKA_OPTS` наследуют CLI-утилиты (`kafka-topics.sh` и пр.) и пытаются занять уже занятый порт 7071 → healthcheck обязан выглядеть как `KAFKA_OPTS= /opt/kafka/bin/kafka-topics.sh …`, иначе брокер вечно `unhealthy` и `sender` (`condition: service_healthy`) не стартует вообще. §75.3 — `PromMetrics.KafkaTopicSizes` (instant `sum by(topic)(kafka_log_log_size)`) домешивается в `TopicInfo` ДО записи в Redis-кеш (один запрос на TTL 30 с); величина суммирует ВСЕ реплики — «занято на дисках кластера», а не логический объём. Деградация поблочная: нет Prometheus/агента или чужая Kafka → нули и прежний прочерк. §75.4 — прочерк получает `title`-подсказку, иначе читается как «топик пуст». Вне рамок: `retention_ms` (источник — `DescribeConfigs`), история размера графиком, участие размера в порогах/алертах, установка `kafka_exporter`. Без миграций и новых ключей конфига

<a id="76"></a>

### §76 — Ссылка на команду: параметр `?team=<slug>` и кнопка «Поделиться»

[76-team-share.md](76-team-share.md)

**Ссылка на команду: параметр `?team=<slug>` и кнопка «Поделиться»** (развивает §18/§58/§49/§54/§71, frontend-only). Активная команда жила только в серверной сессии (§18.3): переслать коллеге «рабочий стол команды X» было нечем, а два таба на `/` могли смотреть на разные команды неразличимо по URL. §76.2 — кнопка `Share2` в строке команды попапа team-switcher'а (не во вкладке `Настройки → Команды`: та admin-only, а шарить вправе любой участник) копирует `${origin}/?team=<slug>`; ссылка по **slug**, а не по id как в §58 — slug глобально уникален и неизменяем (`PUT /api/teams` принимает только `name`), поэтому читается человеком и не протухает. §76.3 — параметр живёт на `/`, `/kafka`, `/audit` по белому списку; `/nodes/*` исключены (командой страницы владеет §58, два механизма подрались бы), `/settings/*` — вне скоупа команды (§7.14.1). §76.4 — семантика **зеркала**: значение параметра всегда равно slug'у текущей команды сессии, расхождение живёт только внутри окна применения ссылки; входящее значение применяется один раз (`POST /api/me/switch-team`), запись всегда `replace` и функциональной формой (чужие ключи фильтров §54 обязаны выжить). §76.5 — резолв slug→id клиентский по членствам из `GET /api/me/teams`: нового эндпоинта не нужно, а «нет такой команды» и «я не член» неотличимы by design (no-leak, как единый 404 §58.3); неудача (нет команды, 403 на switch) → неблокирующий баннер + приведение параметра к реальной команде. Грабли §76.7: приём `isFetchedAfterMount` из §58 неприменим (у `["me-teams"]` нет `refetchOnMount:"always"` → флаг навсегда `false`); зеркало заморожено на время своего же `switch-team`, иначе затирает саму применяемую ссылку; состояние баннера входит в зависимости эффекта, т.к. на ошибке членства остаются той же ссылкой (structural sharing). Без миграций, новых эндпоинтов и ключей конфига

<a id="77"></a>

### §77 — Логи узла: живое раскрытое тело, автопоиск и скорость на десятках миллионов записей

[77-logs-ux-and-scale.md](77-logs-ux-and-scale.md)

**Логи узла: живое раскрытое тело, автопоиск и скорость на десятках миллионов записей** (развивает §7.4/§42/§44.K/§48/§64/§67/§72). Четыре жалобы, три из которых упираются в одно: список перезапрашивался целиком и без временно́го окна. §77.1 — tail-poll вместо полного рефетча: раз в 5 с тянется только «что появилось после самой свежей строки» и вливается сверху с дедупом по `id`; существующие строки не пересоздаются → раскрытое тело живёт; `collapseToFirstPage` §72.5 не срабатывает при раскрытой строке. §77.2 — серверное автоокно: запрос без пользовательского `from` сужается окнами `1ч→6ч→24ч→7д→30д→90д→∞` от якоря-курсора, пока не набран `limit` (замер на бою: 870–980 мс → 75–185 мс на страницу, 11 млн строк); последняя попытка всегда без границы — контракт конца истории `items.length < pageSize` не тронут; пресетов периода в UI осознанно НЕТ (при непрерывной прокрутке они не меняли бы ничего видимого); `Count` автоокном не сужается. §77.3 — кнопки «Применить» нет: Enter/blur у поиска, сразу — у комбобоксов/дат/тумблеров; коммит только при отличии от применённого (двойной Enter+blur, blur об «Сбросить»); запрос дольше 0.7 с → строка «Поиск…» с настоящей отменой (AbortSignal → разрыв ctx → clickhouse-go снимает запрос в CH); запрос дольше 2 с → автопауза tail-poll/счётчика. §77.4 — сегмент «Завершено/В работе» удалён из UI как доказанный дубль «OK/Ошибок» (count по 7 комбинациям на 17 боевых узлах: `err ≡ done=no` везде; write-path пишет `Done=(2xx)` → `condLogOK` вырождается в `done=1`); параметр API `done` и предикаты §72.1 живут, дип-линк §47 показывается чипом. §77.5 — все замеры. Без миграций и новых конфиг-ключей

<a id="78"></a>

### §78 — Адрес узла без сегмента метода, счётчик логов по записям, проброс параметров при смене метода

[78-node-url-and-log-counters.md](78-node-url-and-log-counters.md)

**Адрес узла без сегмента метода, счётчик логов по записям, проброс параметров при смене метода** (развивает §3/§18/§32.2/§40/§67.4/§72.2/§77.2). Три замечания боевой команды `webhook`. §78.1 — короткая форма адреса `/api/v1/<команда>/<путь>` без `request`/`requestAsync`: синхронность берётся из `node.root_method` при том же резолве узла, что и сейчас (ни полей, ни миграций, ни лишних запросов); pull-узлы `RabbitMQAsync` → 404, paused sync → 202 `queued` как раньше; **legacy-формы работают без ограничения срока** — адреса уже выданы наружу. §78.2 — механика: `/api/v1/*path` рядом с `/api/v1/request/*path` роняет gin при старте (`catch-all wildcard … conflicts with existing path segment 'request'`, проверено на v1.12.0), поэтому три маршрута заменяются ОДНИМ catch-all с разбором первого сегмента в handler'е; разбор в `NoRoute` отвергнут (терялись бы rate-limit и метрики — `GinMiddleware` выходит при пустом `FullPath`), обёртка-рерайтер вокруг движка — тоже (единая точка на всём трафике ради одного маршрута). Ключ rate-limit обязан срезать сегмент метода (иначе смена формы адреса удваивает квоту), метка `method` переезжает из `FullPath` в контекст со ЗНАЧЕНИЯМИ ПРЕЖНИМИ (`request`/`requestAsync` — на них стоят дашборд Kafka и алерт латентности), неразрезолвленные 404 метятся `route`. Web проксирует `/api/v1/*path` одним маршрутом вне группы `/api` (CSRF на боевой трафик по-прежнему не вешается). Явная смена контракта: не-POST на `/api/v1/callback/…` → 405 вместо 404. §78.3 — слоги `request`/`requestasync`/`callback` резервируются доменной валидацией без миграции (существующие команды не ломаются; проверка при выкате). §78.4 — самоссылка §32.2 обязана понимать новую форму (иначе защита молча слабеет), replay/dry-run остаются на legacy-форме. §78.5 — карточка узла: короткий адрес основной, классический — свёрнутой строкой; у `default`-команды с зарезервированным первым сегментом пути показывается форма со слогом. §78.6 — «Показано 17 из 40»: `Count`/`CountFailed` считали СТРОКИ (строка = прогон доставки; redelivery/DLQ/replay пишут свою строку с тем же `ID`, внутренние ретраи схлопнуты в `attempts`), список — записи; единица приводится к записи везде (`uniqExact(ID)`, `LIMIT 1 BY ID` в `Search`), `CountFailed` сходится с `FailedIDs`/`DeleteFailed` («очищено N» перестаёт расходиться с числом отменённых), live-tail и `CountErrors` §20.3 намеренно не трогаются; дедуп фронта остаётся (курсор строится по свежайшей попытке), контракт конца истории §72.2 сохранён; страховка от дорогого `uniqExact` — действующий таймаут 10 с, план «Б» с `metrics_approx_counts` записан, но не вводится. §78.7 — проброс query при `GET`→`POST` подтверждён на боевом узле и фиксируется контрактом (query всегда в URL; тело = тело входящего, конверсии query→body нет и не вводится; `Content-Type` голого GET — известное ограничение, вне рамок), закрывается приёмочным тестом — сегодня эта связка не покрыта

<a id="79"></a>

### §79 — Неудачные доставки как записи, вкладка узла в адресе, фильтры и шаг графика метрик, goleak

[79-failed-unit-node-tab-metrics.md](79-failed-unit-node-tab-metrics.md)

**Неудачные доставки как записи, вкладка узла в адресе, фильтры и шаг графика метрик, goleak** (развивает §35/§36/§21/§48/§47.4/§72/§78.6). Боевой разбор 2026-08-05 (узел `kz`, команда `conv`): в «Неудачных доставках» висели 17 записей, из которых **16 уже доставлены**, а «Повторить все сейчас» взяло их же и отправило заново — 15 дублей в 1С. §79.1 — единица неудачи меняется со СТРОКИ на ЗАПИСЬ: неудачна та, у которой в окне НЕТ НИ ОДНОГО прогона `done=1` (успешный повтор дописывает строку, а старая `done=0` остаётся навсегда — отсюда KPI узла показывал 1 ошибку против 13 на вкладке «Очередь»); новое множество тождественно `Errors` из `NodeKPI`, фильтр `done` журнала НЕ трогается (там это свойство строки, у него есть зеркало live-tail и инварианты §72.1). Три формы SQL под три задачи по принципу «платить за малую сторону»: счётчик — разностью за один проход, набор ID — кандидаты `done=0` минус проба `done=1` по этим же ID, список — страница кандидатов с отсевом и добором; `NOT IN`/`GROUP BY ID HAVING`/`argMax` отвергнуты (память по большой стороне либо другая семантика). Разность считается в Go с клампом (на HLL даёт underflow `uint64`), в DML node-фильтр строгий даже на внешней таблице §64 (послабление §61 в `DELETE` = удаление чужих строк). §79.2 — «Повторить все» больше не захватывает доставленные и после успеха удаляет строки `done=0` оригинала одним batch-вызовом (best-effort: отказ гейта §70.4 не роняет операцию, границы защиты перечислены явно); очистка §36.10 считает множество один раз для tombstone'ов и удаления (уходит расхождение `cancelled=5 / deleted=10`), но ограничивается `peekCap` за вызов. §79.3 — вкладка узла в адресе `?tab=`: источник истины — URL, клик пишется `push` («Назад» = предыдущая вкладка), окно и быстрые фильтры логов переезжают туда же (иначе Back/Forward разъедется), уход с логов их чистит, рендер вкладок остаётся условным (контракт монтирования `LogsTab`), «Поделиться» отдаёт ссылку с текущей вкладкой. §79.4 — расширенные фильтры журнала на вкладке «Метрики» (KPI и график под теми же условиями, общий `searchConds`, обязательный `DateCreateAligned` §72.4, таймаут 10 с и отключение поллинга на медленном фильтре). §79.5 — поле «Шаг графика» (`1ч…30д` + `авто`, `step_seconds` наружу вместо угадывания ширины столбца) и главное: **запись относится к интервалу своего прихода, а цвет берётся по итоговому состоянию** — после успешного авто-повтора красный сегмент исчезает сам, исторические столбцы меняются задним числом (ожидаемо, в подсказке); цена — группировка по `ID` за окно (~800 МБ на 10 млн записей, `metrics_approx_counts` тут не спасает), поэтому при `kpi.total` выше порога режим деградирует в счёт по попыткам с явным флагом в ответе. §79.6 — `goleak` доводится с 5 пакетов до 21 (13 без опций, 8 с общими наборами исключений в `internal/platform/testleak`), `tests/integration` вне политики осознанно, известные подвисающие горутины продакшн-кода вынесены в отдельную задачу и глушить их исключениями запрещено. Без миграций

<a id="80"></a>

### §80 — Пропускная способность async-очереди: медленный узел не должен задерживать остальных

[80-async-throughput.md](80-async-throughput.md)

**Пропускная способность async-очереди: медленный узел не должен задерживать остальных** (развивает §3.5/§5.1/§9/§31/§36). Боевой инцидент 2026-08-05: лаг `nexus.async` рос непрерывно, при этом три из четырёх инстансов consumer'а простаивали, in-flight = 1. §80.1 — диагноз: ключ публикации = путь узла (ради FIFO §3.5), поэтому все сообщения узла всегда в одной партиции, а внутри партиции они обрабатываются строго последовательно; потолок узла = `1 / латентность внешнего вызова` независимо от числа партиций и инстансов. Узел `acs_sigur` (219 запросов/ч × p95 22,4 с) требовал **136 % ёмкости одной партиции** — структурный дефицит, лаг растёт линейно; заодно он блокировал быстрый `omnichannel` (2,7 % ёмкости), захешированный на ту же партицию (у обоих по 50 сообщений в очереди, возраст головы 25 минут). §80.2 — диагностика «кто держит очередь»: доля ёмкости = `запросов × p95 / период`, блок на экране мониторинга с партицией, темпом, p95, долей, числом ожидающих и возрастом головы; попутно чинится метрика лага (все инстансы пишут одну серию, библиотека отдаёт `partition="-1"` для group-reader → `sum()` показывает лаг одного инстанса, и на этом же дефекте стоит алерт) — источник истины админ-протокол. §80.3 — пул воркеров с группировкой по ключу: разные узлы параллельно, один узел последовательно (FIFO сохраняется), окно in-flight, коммит по watermark; мёртвый ключ `sender.workers` оживает под эту семантику. §80.4 — per-node `async_max_inflight` (по умолчанию 1) для узлов, которым порядок не нужен: единственное, что лечит узел, не помещающийся в партицию, ценой потери порядка. §80.5 — circuit breaker перестаёт превращать «медленно» в «не доставляем вообще»: тем же вечером 562 записи ушли в DLQ **без единого сетевого вызова** (`circuit_breaker_open`, `duration_ms=0`, `attempts=0`), потому что порог и cooldown (5 / 30 с) захардкожены; выносятся в конфигурацию с переопределением на узле, вклад таймаута при живом соединении отделяется от отказа соединения, состояние показывается в UI. §80.6 — кеш узлов на Sender (сейчас `SELECT` на каждое сообщение) и предел бесконечного повтора на месте (иначе партиция замерзает навсегда). §80.7 — меры без кода и их цена (смена числа партиций временно нарушает FIFO узла). Без миграций

<a id="81"></a>

### §81 — Circuit breaker: отмена вызывающей стороны, ручной сброс, настраиваемая политика

[81-breaker-manual-reset.md](81-breaker-manual-reset.md)

**Circuit breaker: отмена вызывающей стороны, ручной сброс, настраиваемая политика** (развивает §9.5/§50.4/§52/§36/§79.1/§80.5). Боевой инцидент 2026-08-06 (`acs_sigur`, команда `webhook`): шина перестала доставлять к ИСПРАВНОМУ приёмнику и не вышла из этого сама — 71 sync-вызов, 0 успешных, 65 обрывов ровно по 50 000 мс, и параллельно 313 async-сообщений в DLQ с `attempts=0`. §81.1 — диагноз: соединение рвал элемент инфраструктуры перед шиной, а учёт здоровья узла (`ошибки нет И статус < 500`) засчитывал это ОТКАЗОМ ПРИЁМНИКА; пять подряд открывали breaker, а половинчато-открытая проба обрывалась так же — выхода из состояния не существовало. Ключ breaker'а один на узел и общий для sync и async, поэтому обрывы синхронного трафика душили асинхронную доставку того же узла. §81.1.1 — находка, без которой фикс опасен: `RecordFailure` вызывается уже отменённым контекстом, а go-redis отбрасывает команду в пуле (`waitTurn` проверяет `ctx.Done()`), то есть сегодня часть отказов молча не доезжает и корректность держится на побочном эффекте библиотеки — отвязка контекста и классификация обязаны идти одним блоком. §81.1.2 — что оказалось вне шины: клиент застрял на одном пакете (5 325 отправок, 92 уникальных тела, один пакет 4 555 раз), приёмник обрабатывает пакет квадратично (12 записей — 0,5 с, 102 записи — до 171 с) и при этом идемпотентен (повтор — 8 мс), а обрыв делал внешний DDoS-фронт; смена адреса на прямой сдвинула указатель клиента на 585 записей. §81.2 — трёхзначный вердикт вместо булева «узел здоров»: «воздержался», когда ушла ВЫЗЫВАЮЩАЯ сторона (дискриминатор — живость родительского контекста, не текст ошибки), плюс стабильные маркеры `client_canceled`/`upstream_timeout` вместо сырого текста stdlib, который тащил в журнал полный URL (утечка класса §68). §81.3 — порог и cooldown уезжают в конфигурацию с переопределением на узле, политика хранится рядом с состоянием (Web и Sender читают разные конфиги — единственный способ показать «3 из 5» и обратный отсчёт честно). §81.4 — карточка состояния на вкладке «Очередь» (видна всем ролям) и ручной сброс (manager+, аудит `node.breaker_reset`): сброс = удаление состояния плюс снятие персистентного бейджа «Down», иначе действие выглядит безрезультатным. §81.5 — записи `client_canceled` видны в «Неудачных доставках», но исключены из массового повтора: приёмник тело принял и, вероятно, обработал (урок §79 — 15 дублей). Одна миграция (per-node политика)

<a id="82"></a>

### §82 — Потолок длительности sync-вызова и гейт async-входа

[82-sync-ceiling-and-async-ingress.md](82-sync-ceiling-and-async-ingress.md)

**Потолок длительности sync-вызова и гейт async-входа** (развивает §3/§9.3/§78/§81.2). Продолжение разбора `acs_sigur` 06.08.2026: §81 остановился на выводе «рвёт инфраструктура перед шиной» — вывод верный, но НЕПОЛНЫЙ, внешний фронт срабатывал первым и прятал собственный потолок Nexus. §82.1 — потолок: gRPC-сервер Sender'а не объявлял EnforcementPolicy, поэтому действовал дефолт grpc-go (допустимый интервал ping'ов 5 минут), а клиенты пингуют каждые 30 с; на третьем нарушении сервер шлёт GOAWAY «too_many_pings» и закрывает СОЕДИНЕНИЕ ЦЕЛИКОМ. В unary-RPC сервер до ответа молчит, счётчик нарушений растёт беспрепятственно → потолок 4×keepalive_time_sec, и timeout_ms узла на него не влияет. Замеры на стенде (узел 600000 мс, приёмник 300 с, curl без таймаута): 502 на 121,013 с напрямую в Receiver и на 91,024 с через Web — потолок плавающий, ping-таймер привязан к соединению пула, а не к запросу. Async не затронут (Kafka-consumer зовёт приёмник без gRPC) — отсюда боевая картина, где async доставлял за 145–155 с, а sync не доходил ни разу. Контракт: timeout_ms узла — единственный предел длительности sync-вызова. Новая секция sender.grpc_keepalive с проверкой согласованности на старте; флаг deny_ping_without_stream инвертирован (дефолт true в yaml не выразить без указателя). §82.2 — client_canceled больше не обвиняет клиента: маркер ставится на ЛЮБУЮ смерть родительского контекста (уход клиента, shutdown, обрыв транспорта Receiver→Sender), и именно эта подмена увела разбор во внешний фронт больше чем на сутки; отдельный маркер не вводится, вместо него честный godoc и способ различить (Unavailable vs Canceled), CallerGone→ParentGone. §82.3 — async-эндпоинт принимает только async-узел: /api/v1/requestAsync/ не проверял root_method вовсе (послабление ради §3.6 было выдано наружу), из-за чего узел acs_sigur с root_method=request принимал ~11 async-запросов в минуту от клиента, застрявшего на logId 78241 больше суток — ~1,5 млн повторных записей в приёмник за сутки, и отбить его настройкой узла было нечем. Теперь 404 «node not found» (существование узла не раскрываем) + warn с root_method/client_ip + метрика nexus_async_ingress_rejected_total. ЛОМАЮЩЕЕ изменение контракта. Границы закреплены тестами: §3.6 (paused sync → очередь) и callback §16 не затронуты; побочно закрыт приём push'а pull-узлом RabbitMQAsync. Миграций нет

<a id="83"></a>

### §83 — Шаблон ответа приёма (ack) для async-узлов

[83-async-ack-template.md](83-async-ack-template.md)

**Шаблон ответа приёма (ack) для async-узлов** (развивает §3.1/§3.6/§16/§36/§78.1/§82.3). Узел декларативно описывает, чем шина отвечает клиенту на успешный приём запроса в очередь, вместо жёсткого {"result":true,"id":"<uuid>"}. Причина: клиенты с курсором (СКУД Sigur, callback-провайдеры) двигают свой указатель только по эхо-подтверждению из собственного тела — acs_sigur ждёт {"confirmedLogId": <max logId пакета>}, и без него шлёт тот же пакет бесконечно. §82.4 вынес это «вне шины» для sync-режима справедливо, но в async шина отвечает СВОИМ телом, и §83 эту границу пересматривает. Спека в JSONB nodes.async_ack_spec (NULL = «как раньше»): status (0 = прежний код, иначе только 2xx), content_type (белый список json/text — значение уходит в заголовок), body — текст шаблона. Свой мини-DSL без внешних зависимостей (internal/domain/ackspec, прецедент — logsearch §48): ${ source.path | fn }, источники body/query/path/nexus, функции max/min/first/last/count/default(x), индексы [n]/[*]/["ключ.с.точкой"], экранирование $${. Правило типизации: плейсхолдер вплотную в кавычках подставляется JSON-литералом вместе с ними — "${ ... | max }" даёт 79154, а не "79154"; числа идут через json.Number, иначе курсоры > 2^53 теряют точность. ЗАГОЛОВКИ ЗАПРОСА ИСТОЧНИКОМ НЕ ЯВЛЯЮТСЯ (там Authorization), а тело и query приходят после вырезания кред — эхо не вернёт клиенту его же секрет. Применяется к async 200, к 202 paused-узла (§3.6) и к callback §16; к ОШИБКАМ приёма — никогда (клиент счёл бы запрос принятым и стёр журнал). Рендер идёт ДО публикации в Kafka: при on_error=error 400 обязан означать «не принято», иначе шина сама порождала бы дубли. Деградация on_error=default отвечает как раньше + warn + метрика nexus_async_ack_render_failed_total{node,reason} — при 200 иначе невидима; провал шаблона НЕ красит узел в degraded (это исход Sender'а, а не шины). Спека переживает смену request↔requestAsync (у pull-узла сбрасывается в аудит), а узел, возвращённый в sync, накопленную очередь больше не доставляет — она уходит в DLQ с reason=node_not_async, причём сообщения §3.6 (принятые на паузе) доставляются как прежде: различает поле конверта ingress_method. Предпросмотр POST /api/nodes/ack-preview (manager+, по спеке, а не по id узла) и подробная справка в карточке формы. Миграция 0034 (аддитивная)

<a id="84"></a>

### §84 — Наблюдаемость узла: шаг графика, произвольный период, латентность, пульс, ответ шины

[84-node-observability.md](84-node-observability.md)

**Наблюдаемость узла: шаг графика, произвольный период, латентность, пульс, ответ шины** (развивает §33/§48/§52/§71/§79/§80/§83). Диагноз на боевом acs_sigur (24 ч): Всего=Доставлено=4558, Ошибок 0 — и при этом p95 30,5 с, p99 143 с при медиане 5,3 с. Ошибок ноль не потому, что хорошо, а потому что timeout_ms=600000 не даёт ничему упасть: запросы не отказывают, а ЖДУТ; p99 — это ожидание в очереди (в пик 1114 записей за полчаса, доля ёмкости партиции 161 %), а не медленный приёмник. Экран не показывал ни когда было плохо, ни что узел молчал 16 часов. §84.1 — круглый шаг графика: «Авто» выдавало 3ч→225 с (3 мин 45 с) и 14д→13440 с (3 ч 44 мин), потому что окно делилось на 48/84/90; теперь снап ВВЕРХ на лестницу делителей 86400 (1м/5м/10м/15м/30м/1ч/2ч/3ч/6ч/12ч/1сут) — toStartOfInterval считает от UTC-эпохи, и только делитель суток кладёт границы на круглые отметки; снап вверх гарантирует, что столбцов не станет больше, чем сегодня. Меняются три окна из шести (3ч→300 с, 14д→21600 с, 30д→43200 с). §84.2 — период и шаг в адресе СВОИМИ ключами range/step/mfrom/mto: разделить from/to с дип-линком журнала нельзя (журнал признаёт окно только при обеих границах, а метрики умеют одностороннее; плюс правило «остаются только ключи целевой вкладки» требует однозначного владельца). §84.3 — вид запоминается ДЛЯ КАЖДОГО УЗЛА: строка префа §71 на узел, ключ node.metrics.view.<id без дефисов> — 50 символов при VARCHAR(64), UUID без дефисов проходит формат ключа, миграции нет и потолка по числу узлов нет (карта в одном значении упёрлась бы в CHECK 4096 байт на ~40 узлах). Дефолт шага перестаёт быть «Авто»: наибольший шаг лестницы, дающий ≥24 столбца (24ч→1ч), и подсвечен конкретный сегмент. §84.4 — произвольный период применяется КЛИКОМ ПО ДНЮ (переиспользуется поле даты журнала §48.8: клик применяет дату+время и закрывает поповер), кнопка «Применить» убрана, пикер один на все пять экранов; открытые границы: пустое «по» → сейчас, пустое «от» → глубина хранения узла (старше данных нет физически), обе пустые → период НЕ применяется (защита от полного скана), фактическое окно всегда показано подписью. §84.5 — график латентности p50/p95 по тем же бакетам, отдельным конкурентным запросом (свернуть в один нельзя: внутренний GROUP BY ID уже схлопнул строки в записи); пустой интервал — РАЗРЫВ линии, а не ноль. §84.6 — пульс узла: last seen берётся из той же агрегации, что KPI (бесплатно), «за всё время» — строго по клику (полный max без окна = скан 10-млн таблицы §64), порог тишины = 3 шага графика. §84.7 — исход последнего вызова §52 в шапке узла (закрывает follow-up §52): общий резолвер Redis→Prometheus, ok бейджа не рисует (шум), «неизвестно» не красится в ok. §84.8 — узловой срез §80.2 без единого нового запроса: доля ёмкости считается из уже полученных метрик, голова очереди — из уже загруженного списка; общий экран «кто держит очередь» остаётся за §80. §84.9 — ответ шины в журнале: отрендеренный ack не сохраняется НИГДЕ (ни конверт Kafka, ни headers, ни лог; Receiver с ClickHouse не соединён), поэтому вместо хранения — пересчёт по текущему шаблону, показываемый ТОЛЬКО если у узла включено изменение ответа И запись прошла async-путём (гейт по типу ЗАПИСИ, а не по root_method: спека переживает перевод узла в sync и работает на паузе, §83.5). Шесть границ защиты прямым текстом в интерфейсе, из них главные — «это сейчас, а не тогда», «при on_error=error записи не будет вообще» и «при on_error=default провал следа не оставляет». Миграций нет

<a id="85"></a>

### §85 — Повторная отправка запросов из логов за период

[85-replay-from-logs.md](85-replay-from-logs.md)

**Повторная отправка запросов из логов за период** (развивает §7.4.1/§35/§36.11/§79.2/§48/§72/§78.6/§84.4). Боевой инцидент: приёмник отвечал 200, запись получала done=1, очередь очищалась — но из-за собственного дефекта запросов он не обрабатывал; после починки понадобилось переотправить всё за период, ВКЛЮЧАЯ успешно доставленное. Ни один существующий механизм не подходит, и причина у всех одна — они построены вокруг НЕУДАЧИ (одиночный replay — по записи; «Повторить все сейчас» берёт `Unresolved`, то есть пустое множество; авто-репроцессор §36 видит только DLQ). §85.2 — набор задаётся периодом (общий пикер §84.4) плюс ТЕМИ ЖЕ фильтрами журнала (подпуть, полнотекст §48, OK/Ошибки §72.1), собранными тем же модулем: свой язык фильтрации развёл бы предпросмотр и отправку. Единица — ЗАПИСЬ (§78.6), повторяется по данным ПЕРВОГО прогона в окне. §85.3 — пригодность решает одна доменная функция на пять причин отказа (`record_not_async`, `body_multipart` §68, `body_truncated`, `body_missing`, `already_replay`); порядок проверок значим — multipart раньше усечения, иначе плейсхолдер (он короче тела) объявляется обрезанным и точная причина подменяется неточной; пустое тело у GET отказом не считается. Маркер `…(truncated)` и признак `request_size > length(request)` переезжают в домен из двух разных мест. §85.4 — повторяются только async-записи; на sync-узле операция закрыта, но НЕ потому, что таких записей у него не бывает (бывают — §3.6 принимает на паузе, плюс узел мог быть переведён из async): невозможна именно реинжекция, гейт §82.3 даст 404. §85.5 — батчи с keyset-курсором ASC по `(date_request, ID)`; «нажать ещё раз» как в §79.2 не работает, потому что там множество сужается успехом, а здесь нет — повторное нажатие взяло бы те же первые N и дало дубли. §85.5.1 — ловушка «строка против записи» МЕЖДУ батчами: `LIMIT 1 BY ID` схлопывает прогоны только внутри страницы, и запись с прогонами t1/t3 уезжает дважды; лечится ограниченной пробой `min(date_request)` по ID страницы (приём §79.1), курсор двигается через КАЖДУЮ просмотренную строку. §85.6 — защита от самоусиления: границы окна фиксируются на предпросмотре (иначе «по сейчас» затягивает собственные повторы) и записи с `__replay_of` исключаются по умолчанию. §85.7 — предпросмотр показывает два множества с разбивкой по причинам и флагом `exact`; проценты НЕ экстраполируются (непригодные распределены неравномерно). §85.9 — manager+, session-only, аудит `node.replay_period` на КАЖДЫЙ батч (прогон обрывается закрытием вкладки), свой rate-limit, маршруты вне группы async-queue (там `KafkaRateLimit` зарубил бы цикл). Миграций нет

<a id="86"></a>

### §86 — Сквозной просмотр узлов всех команд («Все команды»)

[86-all-teams-scope.md](86-all-teams-scope.md)

**Сквозной просмотр узлов всех команд («Все команды»)** (развивает §18/§44/§49/§62/§65/§71/§76). На бою двенадцать команд, а экран показывает ровно одну: скоуп живёт только в сессии (`Session.CurrentTeamID`), и «окинуть взглядом всё хозяйство» нечем — единственное кросс-командное чтение до §86 это поиск §62 (подстрока, до 50 строк, без метрик). §86.2 — «Все команды» это РЕЖИМ ПРОСМОТРА, а не команда: сессионная `current_team_id` не меняется (её читают ~90 мест, и специальное значение потребовало бы от каждого уметь «команда не выбрана», включая мутации, которым писать было бы некуда). Множество — членства пользователя, роль его не расширяет (no-leak, как §62.3/§76.5), и резолвится ОНО НА КАЖДЫЙ ЗАПРОС, то есть строже сессионного скоупа §18.3, переживающего исключение из команды. Значение скоупа `*`, а не `all`: `all` проходит формат slug'а и однажды столкнулось бы с реальной командой. §86.3 — `scope=all` на `/api/nodes`, `/api/metrics/nodes`, `/api/audit`; только session-cookie (API-токен закреплён за одной командой → 403); `scope=all` ≠ существующий `team_id=*` аудита («все команды инстанса», admin-only) — разные множества; фильтрация переиспользует `ListNodesFilter.TeamIDs` §62, миграций нет; имена команд НЕ обогащаются сервером (у клиента уже есть карта из `/api/me/teams`). §86.4 — метрики каждого узла СОХРАНЯЮТСЯ: строки грузятся порционно по мере попадания в поле зрения, а KPI-шапка отдельным запросом со своим автообновлением (дешевле полного прохода её не посчитать — единой таблицы нет, у каждой команды своя БД CH); отсюда уточнение §44.A: в сквозном режиме шапка = Σ по ВСЕМ узлам скоупа, а не по загруженным строкам (иначе итог менялся бы от прокрутки), режим одной команды не затронут. §86.4.1 — ЗАМЕР НА БОЮ (34 узла / 33 таблицы / 24ч ≈ 1.2 с / 30д ≈ 3.6 с) отверг батч `GROUP BY node_id` (таблиц столько же, сколько узлов; общая ровно одна) и показал, что стоимость определяется ОБЪЁМОМ ДАННЫХ, а не числом узлов: `gate` — 2 узла и 2.23 с, `vika` — 12 узлов и 0.64 с; ориентир §44.L «171 узел ≈ 7 с» синтетический. §86.5 — избранное для пункта хранится в `user_preferences` §71 (ключ `teams.favorite_all`), а НЕ в `user_team_favorites`: там составной FK на `user_teams`, псевдо-идентификатор не вставится; миграции нет. §86.6 — команда узла выбирается ЯВНО (`team_id` в `CreateNodeRequest`, пусто → команда сессии; чужая → 403), молчаливое наследование убрано как у API-токенов §18.3; префикс БД ClickHouse следует за выбранной командой, иначе `normalizeCHTable` сохранит явно указанный чужой префикс и узел начнёт писать логи в БД другой команды. §86.7 — колонка/чип «Команда», ключ строки и сшивка метрик по `id`, а не по пути (`UNIQUE(team_id, path)` — совпадение путей норма); `?team=*` разбирается ДО резолва slug'а и выпадает из машины зеркала §76 (не вызывает switch-team, не поднимает баннер), режим зеркалится в `sessionStorage`, иначе §58 при клике по узлу молча высаживал бы в одну команду. §86.8 — бейдж исхода читается по ключу `nexus:node:last_error:<path>` БЕЗ команды (и метка Prometheus тоже): существующий дефект, невидимый пока на экране одна команда; §86 показывает такие узлы как «неизвестно», а team-квалифицированный ключ вынесен в follow-up (меняет контракт Sender↔Web). Числа и спарклайн не задеты — они из CH по `node_id`. Миграций нет

<a id="87"></a>

### §87 — Роль «Оператор»

[87-operator-role.md](87-operator-role.md)

**Роль «Оператор»** (развивает §26/§35/§85/§7.4.1/§81.4/§7.9/§7.10). Четвёртая роль UI между `viewer` и `manager`: дежурный разбирает затор (вкладка «Очередь» целиком, пауза/отключение/включение, сброс breaker, повтор из логов одиночный и за период, чтение аудита), но узлы не создаёт, не меняет и не копирует. Причина: §35.5 и §85.9 требуют `manager`, а это же право переписать адрес доставки, креды и авторизацию — чтобы дать человеку разгребать очередь, ему выдавали право сломать маршрутизацию. §87.2 — возможности оператора СТРОГОЕ ПОДМНОЖЕСТВО менеджерских, поэтому линейная иерархия §26 сохраняется (`viewer 0 < operator 1 < manager 2 < admin 3`), решётка прав не нужна, а гейты просто опускаются с `RequireMinRole(manager)` на `RequireMinRole(operator)`; сдвиг рангов `manager` 1→2 / `admin` 2→3 безопасен, потому что РАНГ ВЫЧИСЛЯЕМЫЙ — в PG, сессии Redis и JSON API живёт строка роли (проверено грепом: `rank` нигде не персистится), то есть ни миграции данных, ни инвалидации живых сессий. §87.3 — две неочевидные границы: смена статуса ОТДАНА оператору (кнопки физически на вкладке «Очередь», меняется одно поле `status`, иначе оператор видел бы захлёбывающийся узел и не мог притормозить), а dry-run НЕ отдан, хотя ничего не сохраняет (`POST /nodes/dry-run` принимает ПРОИЗВОЛЬНЫЙ конфиг в теле, а не id узла, и в реальном режиме §55 бьёт по внешней цели через Sender — это инструмент авторинга). §87.4 — миграция 0035 расширяет CHECK; `down` переводит операторов в `viewer` и роль ТЕРЯЕТСЯ, причём `rollback_info.py` этой потери НЕ ПОКАЖЕТ (он смотрит `DROP TABLE`/`DROP COLUMN`/`DELETE FROM`, а тут `UPDATE`) — строку «Откат» пишем вручную. §87.5 — четыре карточки роли сеткой 2×2: в ряд не помещаются (окно 460 px → ~97 px на карточку, подсказки рвутся по слогам), диалог получает прокрутку; чип роли — четвёртый цвет `warn`. §87.6 — границы защиты перечислены явно: не ACL на узел, объём повторов не ограничен (только rate-limit), пауза = отказ в обслуживании, очистка очереди необратима, чтение тел не ужесточено. Одна миграция (0035)

<a id="88"></a>

### §88 — Почта (SMTP) и восстановление пароля

[88-mail-password-reset.md](88-mail-password-reset.md)

**Почта (SMTP) и восстановление пароля** (развивает §7.1/§7.9/§7.10/§20/§26.4/§28/§9.4). Забытый пароль чинился только руками админа: `POST /api/users/:id/password` требует роли `admin`, `POST /api/me/password` — знания текущего пароля; на бою это десятки человек в двенадцати командах, и каждый случай — выдача временного пароля в мессенджере. Почтового канала у шины не было вовсе (единственный внешний — Telegram §20), а колонка `users.email` заполнялась админом и не использовалась нигде, кроме поиска. §88.2 — секция `mail` в singleton'е `app_settings` (не `smtp`: SMTP тут деталь транспорта, а внутрь входят и параметры самого восстановления); `enabled` по умолчанию false (fail-closed), пароль маскируется при чтении и не перезаписывается маской, `helo_host` заведён потому, что имя хоста контейнера — случайный hex и часть релеев такое EHLO отвергает, запрет `\r\n` в `from_name` закрывает инъекцию MIME-заголовка (по той же причине имя пользователя не подставляется в тему). §88.3 — транспорт на `wneessen/go-mail`: решение принято сравнением двух НАПИСАННЫХ реализаций, stdlib требует ~250 строк против ~90 (implicit TLS 465 `smtp.SendMail` не умеет; PLAIN поверх открытого канала stdlib запрещает намеренно, а внутренние релеи на :25 настроены именно так; `AUTH LOGIN` в stdlib ОТСУТСТВУЕТ, а строки-вызовы сервера не стандартизированы; MIME руками), и все эти места ломаются МОЛЧА — симптом не падение, а нечитаемое письмо; транзитивных модулей ноль (x/crypto и x/text уже в графе); `starttls` требует шифрования обязательно (молчаливый откат в открытый канал для письма со сбросом недопустим). §88.4 — токен в PG (миграция 0036), а не в Redis: подсчёт активных на пользователя, гашение ВСЕХ выданных ссылок при смене пароля (в Redis — обход ключей на каждую смену) и различение «истекла»/«использована»; в БД только SHA-256 хеша, одноразовость атомарным CAS, не более 3 активных, ленивая чистка с хвостом 7 дней. Единый ответ `202` во ВСЕХ исходах (нет пользователя / нет email / отключён / неоднозначный email / лимит / почта выключена), причина — в аудит и лог; постоянное время НЕ имитируется осознанно (обработчик не ждёт SMTP, а форма входа уже течёт по времени сильнее — bcrypt считается только для найденного). `validate` НЕ расходует токен: корпоративные шлюзы с click-time protection сами открывают ссылки и убивали бы её раньше адресата. Признак доступности отдаётся полем в уже запрашиваемом формой входа `GET /api/version` (ноль лишних запросов) из памяти процесса по reload-событию `mail` — этот эндпоинт опрашивают соседние инстансы §73, чтение БД на каждый вызов недопустимо; в условие входит и публичный адрес §28 (без него ссылка в письме без хоста). §88.5 — письмо уходит ФОНОМ (синхронная отправка сделала бы время ответа оракулом и дала усилитель отказа), цена признана явно: пользователь не узнает о сбое, поэтому кнопка тестового письма обязательна как синхронная диагностика. §88.6 — шаблоны по языку ПОЛУЧАТЕЛЯ (`users.lang`), не запрашивающего; HTML со встроенными стилями, без картинок и трекинг-пикселей, ссылка продублирована текстом. §88.7 — переиспользуется общий механизм смены пароля (гасит все живые сессии), порядок значим: политика пароля проверяется ДО гашения токена, активность — и при запросе, и при подтверждении (между ними до суток); гашение прочих ссылок встроено в общий механизм, поэтому срабатывает и при админской смене. Одна миграция (0036)

<a id="89"></a>

### §89 — Разные улучшения: локальные шрифты, код ноды во вкладке, ссылки на команду, внешний адрес

[89-misc-improvements.md](89-misc-improvements.md)

**Разные улучшения: локальные шрифты, код ноды во вкладке, ссылки на команду, внешний адрес** (развивает §21/§70.8/§49.2/§76/§18.1/§78.5). §89.1 — шрифты эталона уехали из `fonts.googleapis.com` в репозиторий: в изолированном контуре интерфейс молча деградировал на системный стек, и отказ ничем не сигнализировался. Файлы лежат в `web-ui/src/assets/fonts` и попадают в бинарь через УЖЕ существующую директиву `//go:embed index.html assets` (Vite кладёт их в `dist/assets` с хешем) — правки embed и нового маршрута не потребовалось, это и определило выбор `src/assets` вместо `public`. Три закодированные в скрипте обновления ловушки: без «современного» User-Agent Google отдаёт `.ttf` без `unicode-range` и тоже с кодом 200; Inter и JetBrains Mono ВАРИАТИВНЫЕ — на все веса одного сабсета отдаётся ОДИН файл (33 блока css2 → 13 URL), и наивное имя с весом кладёт в репозиторий 12 побайтово одинаковых копий (626 КБ вместо 226 КБ) НЕЗАМЕТНО, потому что Vite схлопывает их по хешу; `--retry-all-errors` недоступен в curl 7.67 из Git for Windows. `unicode-range` обязателен (без него блоки одного семейства переопределяют друг друга и кириллица не грузится), инлайн woff2 запрещён явно (`jetbrains-mono-cyrillic-ext` весит 1,6 КБ при пороге 4096 → уехал бы в base64 внутрь render-blocking CSS и упёрся в новый CSP). CSP лишилась всех внешних источников; при раздаче `.woff2`/`.map` тип ставится явно (их нет в таблице Go, а в alpine нет `/etc/mime.types`), заодно закрыты отсутствие `Cache-Control` у `/assets/*` (embed.FS даёт нулевой ModTime → нет валидатора → бандл качался каждый заход) и отдача index.html с кодом 200 на удалённый ассет. §89.2 — заголовок вкладки «Nexus KZ» из `instance.id`, монтируется в `App` (а не в `AppShell`), чтобы работать и на экране логина; переиспользует уже существующий `queryKey ["version"]` — новых запросов ноль. §89.3 — избранное и переключатель команд стали настоящими `<Link>` (§79.3 повторно): адрес `?team=<slug>` был, а открыть его в новой вкладке было нечем. Левый клик по-прежнему обрабатывается приложением с `preventDefault`, потому что отдать его роутеру значит запустить зеркало §76 как ВХОДЯЩУЮ ссылку (двойной switch-team) и напороться на два его дефекта — залипший ref одноразовости после `/nodes/:id` и приоритет сквозного режима §86.7.1. Две ловушки: `@dnd-kit` кладёт в `attributes` `role="button"` и на `<a>` явная роль перебивает нативную (строка перестаёт быть ссылкой), `draggable={false}` обязателен против нативного HTML5-драга. §89.4 — «Внешняя ссылка» у КОМАНДЫ (а не у узла: шлюз публикует команду целиком), миграция 0037; путь в адресе РАЗРЕШЁН (поэтому `ValidatePublicBaseURL` §28 переиспользовать нельзя), query/fragment запрещены, хвостовые слеши срезаются (иначе `//` посередине адреса, чего глазами не видно). Ловушка хранения: у команды ТРИ независимых места сканирования, и пропуск в `ListUserTeams`/`ListTeamsByUsers` отдаёт пустую строку именно в `/api/me/teams` без единого падения. В конфиге узла — третья строка «внешняя: <ссылка команды>/<путь узла>». Терминологически разведено с §76 («ссылка на команду» — это `?team=` внутри Nexus). §89.6 — найденный по дороге дефект: адрес узла собирался по слагу ТЕКУЩЕЙ команды сессии, что на форме создания с явным выбором команды (§86.6) давало неверное превью. Одна миграция (0037)

<a id="90"></a>

### §90 — Безопасность внешних сервисов: секреты в БД, Secure-кука, автозаполнение форм

[90-external-services-security.md](90-external-services-security.md)

**Безопасность внешних сервисов: секреты в БД, Secure-кука, автозаполнение форм** (развивает §5.5/§7.1/§14.5/§8.4/§20/§27/§88). §90.1 — DSN Sentry, пароли ClickHouse и SMTP, токен Telegram-бота лежали в JSONB `app_settings` ОТКРЫТЫМ текстом (расхождение с §5.5, зафиксированное в §88 как принятое): прочитавший `.env` брал их из БД одним `SELECT`, то же давал любой дамп или бэкап. Шифруются тем же AES-256-GCM и в том же месте, что креды узлов, — в адаптере PostgreSQL, `domain.AppSettings` снаружи остаётся plaintext (§4.1), маскирование `***` при чтении через API не менялось; схема БД не меняется. Граница защиты названа явно: закрыты дамп/бэкап/прямой доступ к PG, НЕ закрыт атакующий с доступом к `.env` (ключ там же) — Vault/KMS вне рамок, версия `v1:` заведена под такой переход. Миграции данных нет: чтение принимает и шифротекст, и исторический plaintext (различение по форме безопасно — Sentry DSN с двоеточиями даёт другое число частей), значение дозревает при первом сохранении или при `rotate-key`. Два читателя ведут себя ПО-РАЗНОМУ намеренно: web-репозиторий строгий (ошибка → 500), потому что `usecase.Update` это read-modify-write и мягкая подмена затёрла бы рабочий секрет при сохранении соседней настройки; bootstrap-overlay мягкий (поле → nil, сервис живёт на env, Error в лог), потому что overlay по контракту опциональный слой поверх обязательного env-конфига. Порядок внедрения значим: читатели учатся понимать шифротекст РАНЬШЕ включения записи, иначе overlay молча зальёт `v1:...` в пароль ClickHouse. §90.2 — `Secure` брался статическим флагом, а `X-Forwarded-Proto` не читался нигде, хотя DEPLOYMENT велит его прокидывать: при `secure: true` вход по `http://<IP>` отвечал 200, но браузер молча отбрасывал куку (RFC 6265bis §5.5) и `/api/auth/me` давал 401 — петля возврата на форму входа без единой ошибки в логах; обратный выбор снимал защиту для входа по DNS. Теперь `Secure` вычисляется на запрос (прямой TLS или `X-Forwarded-Proto: https`, первая запись цепочки), `true` = «ставить, когда канал позволяет», `false` = аварийный выключатель; доверять заголовку безопасно — атрибут только СУЖАЕТ отправку куки, подделавший навредит себе (тем и отличается от `X-Forwarded-For`, где подделка искажает аудит). Ограничение: `samesite=none` требует Secure, поэтому с ним вход по HTTP невозможен в принципе. Попутно `Logout` не выставлял `SameSite` вовсе. §90.3 — Chrome эвристически считает пару «текстовое поле + `type=password`» формой логина и подставлял сохранённый логин в поле «Пользователь» ClickHouse; отсутствие `<form>` не спасает — у form-less разметки эвристика самая агрессивная. Лечится `autocomplete=off`/`new-password` (приём уже был в `SecretInput`); форма входа намеренно не тронута. §90.4 — `rotate-key` забывал `nodes.rmq_password` (после смены ключа pull-узлы молча переставали подключаться) и падал целиком на одном историческом plaintext-значении; теперь три колонки `nodes` + четыре секрета `app_settings`, plaintext шифруется и считается отдельным счётчиком (прогон с `OLD_KEY == NEW_KEY` работает как разовая миграция §90.1), не бьющийся старым ключом шифротекст остаётся ошибкой. Документ настроек разбирается в нетипизированную карту — типизированная структура молча выбросила бы незнакомые поля. Логика вынесена из `package main` в пакет, иначе её не покрыть тестами. Миграций нет

<a id="91"></a>

### §91 — Журнал аудита: объём выдачи, видимость записей, состав событий

[91-audit-scale-and-scope.md](91-audit-scale-and-scope.md)

**Журнал аудита: объём выдачи, видимость записей, состав событий** (развивает §7.13/§18.1/§26/§87/§86.7/§72/§77). Жалоба «в аудите мало строк» оказалась не про хранение (retention 365 дней, записи на месте), а про выдачу, и причин нашлось три независимых. §91.1 — пагинации не существовало вовсе: страница просила `limit: 200` одним запросом, `offset` не передавала никогда, а ответ шёл без общего числа, поэтому обрезка НИЧЕМ не показывалась (201-я запись просто не существовала для пользователя). Введён keyset-курсор `before_ts`+`before_id` (работают только парой: половина курсора = молча другая выборка, а не «страница дальше») и `GET /api/audit/count`; сортировка стала `created_at DESC, id DESC`, потому что метки НЕ уникальны и на границе страницы записи либо дублировались, либо терялись — по той же причине курсор сравнивает кортеж. Условия WHERE у списка и счётчика собирает общий код: разъехавшись, они дали бы «N из M», где M посчитано по другому множеству. Миграция 0038 — аддитивный индекс под keyset. Вторая причина: записи с `team_id IS NULL` (входы, неудачные логины, восстановление пароля, действия над пользователями — §18.1) не попадали НИ В ОДИН режим просмотра, кроме ручного `?team_id=*`, потому что условие `team_id = $1` отсекает их всегда; §91.2 добавляет их к скоупу для роли admin (operator/manager видят строго свою команду — глобальные записи это входы ВСЕХ пользователей инстанса, и расширять видимость за пределы членств нельзя, ср. §62.3/§76.5/§86.2). Третья причина — §91.2: `team.switch` забивал журнал. Он больше не пишется: переключение команды это обычная навигация, его выполняют и переходы по ссылкам §76/§89.3 (то есть записи появлялись без участия пользователя), а при двенадцати командах они вытесняли содержательные события из видимого окна. Запись была ещё и бесполезной — `actor` вычисляется ДО смены, поэтому строка уходила со СТАРЫМ `team_id` и в журнале новой команды не показывалась. Накопленные записи вычищает миграция 0039, она НЕОБРАТИМА (строка «Откат» в CHANGELOG обязательна). Заодно закрыто расхождение §7.13: `user.logout` был объявлен константой с самого начала, но не писался никогда — теперь пишется, и только после успешного удаления сессии. §91.3 — подгрузка по скроллу как в логах узла, но не копипастой: общая механика (накопление страниц, дедуп по id, порог 200px, догрузка при недоборе высоты, схлопывание кеша у верха, потолок строк) вынесена в `useInfiniteList`, а `useInfiniteLogs` остался его обёрткой с прежним API — LogsTab/QueueTab не тронуты. Карточка рендерится всегда, а не по приходу данных: иначе структура прыгает, а скролл-контейнер появляется позже первой страницы. Попутно `colSpan={6}` не учитывал седьмую колонку «Команда», появляющуюся в сквозном режиме. Две миграции (0038, 0039)

<a id="92"></a>

### §92 — Кнопка «По умолчанию» на всех экранах с периодом

[92-default-period-everywhere.md](92-default-period-everywhere.md)

**Кнопка «По умолчанию» на всех экранах с периодом** (развивает §71/§44.B/§86.7/§84.3). §71 закрепил дефолтный период за одним экраном и одним режимом, и осталось два места, где выбор не запоминался нигде. В сквозном режиме «Все команды» кнопки не было вовсе (условие показа содержало `!allTeams`): рассуждение §86.7 «преф хранится НА КОМАНДУ, а команды здесь нет» верно для хранения, но означало, что самый частый экран оператора с десятком команд каждый раз открывался с чужим горизонтом — дефолтом команды сессии — и поправить это было нечем. Вкладки узла «Обзор»/«Очередь» и монитор Kafka стартовали с системных 24ч (§71.1 вынес их вне scope явно). Ни таблиц, ни миграций, ни эндпоинтов не добавляется — хранилище §71 generic: два новых ключа `node.period` (обе вкладки узла, скоуп команды: горизонт наблюдения — свойство узла, а не вкладки) и `kafka.period` (**глобальный**: брокер один на инстанс и ни одной команде не принадлежит). Сквозной режим пишет `overview.period` с пустым `team_id`, то есть ГЛОБАЛЬНЫЙ преф, и читает его же — команды без своего дефолта берут это значение, команды со своим оставляют своё. Альтернатива «записать во все команды разом» отвергнута: одно нажатие уничтожало бы персональные настройки, сделанные раньше и осознанно; цена принятого решения названа явно — кнопка в сквозном режиме не выравнивает уже настроенные команды. Кнопка одна на все экраны (`DefaultPeriodButton`): сохраняет только пресет (произвольный диапазон дефолтом бессмыслен — завтра он уже прошлое), при совпадении с сохранённым гаснет, но не прячется (состояние «этот период и есть дефолт» должно быть видно), подсказка называет скоуп. Выбор пользователя живёт поверх префа и в преф не пишется — иначе взгляд «а что было за час» молча стал бы новым дефолтом. Пока префы не загружены — плейсхолдер вместо переключателя и запрос метрик не уходит (правило §71.5: показать 24ч и переключиться значило бы мигание плюс второй запрос в ClickHouse на каждый заход). Вкладка «Метрики» вне рамок намеренно: там §84.3 уже запоминает период и шаг автоматически, per-node, и вторая механика конкурировала бы с первой за один экран. Миграций нет

<a id="93"></a>

### §93 — Развёртывание без простоя: две реплики каждого сервиса

[93-ha-replicas.md](93-ha-replicas.md)

**Развёртывание без простоя: две реплики каждого сервиса** (закрывает обещание §9.1, опирается на §74/§70/§51/§27/§31). Каждый сервис жил в одном экземпляре, обновление шло через пересоздание контейнера, то есть простой давали и плановый выкат, и падение процесса. Точек отказа на пути синхронного запроса оказалось три подряд, и это неочевидно: Web не только панель — он реверс-прокси боевого `/api/v1/*` в Receiver (§17.1), поэтому дублировать только Receiver и Web бессмысленно, пока Sender один. §93.2 — оверлей `deploy/docker-compose.ha.yml`: пары именованных сервисов `web-1`/`web-2` вместо `deploy.replicas` (обновлять надо ПО ОДНОЙ реплике, а `--scale` пересоздаёт обе разом), общий сетевой алиас пары оставляет `config.yml` нетронутым (`receiver_url`, `sender_grpc.addr` резолвятся теперь в два адреса), `image:` задан явно — иначе compose назвал бы образ по сервису (`nexus-web-1`) и `images.sh` перестал бы находить образы для отката, молча. §93.3 — nginx в стеке, боевой `/api/v1/*` уходит СРАЗУ в Receiver мимо Web (снимает Web с горячего пути); POST боевого трафика намеренно НЕ повторяется на второй реплике — дубль доставки во внешнюю систему хуже одиночного 502, тогда как GET панели повторяется; состав upstream'ов генерируется при каждом старте, чтобы оборванный выкат не оставил реплику `down` навсегда. §93.4 — балансировок в gRPC-клиенте стало ДВЕ: пул `ClientConn` (параллелизм одного Receiver'а, §9.3) и `round_robin` внутри соединения (реплики Sender'а); при дефолтном `pick_first` весь пул из восьми соединений улёгся бы в одну реплику, и по метрикам Receiver'а это неотличимо от нормы. `healthCheckConfig` требует пустого импорта `grpc/health`, иначе настройка молча игнорируется. §93.5 — дренаж: `/ready` → 503 draining, у Sender'а ещё и gRPC-health в NOT_SERVING (балансировщика перед ним нет), пауза, затем остановка; секция `shutdown` (drain_sec 5, timeout_sec 30) заменила зашитую константу 30 с, рвавшую долгие sync-вызовы при таймауте узла до 600 с; `/health` остаётся 200, иначе docker счёл бы штатную остановку отказом. §93.6 — имя реплики (hostname) в консоли логов §51 и тегом Sentry: `instance` §70 не годится, у двух реплик ОДНОЙ ноды он одинаков; попутно выяснилось, что `instance` до интерфейса не доезжал вовсе — `domain.ServiceLogEntry` не разбирал это поле. §93.7 — локи цикла для уборки партиций CH и чистки аудита (ошибка Redis = запрет: fail-open включал бы двойную уборку ровно при больной инфраструктуре). §93.8 — узлы RabbitMQAsync арендуются одной репликой: дублей брокер и так не даст, но темп вычитки удвоился бы против настроенного `pull_batch_size` × `pull_interval_sec`; аренда продлевается reconcile-тиком и отдаётся при остановке, чтобы сосед подхватил сразу, а не через TTL. §93.9 — обе реплики в Prometheus поимённо: `static_configs` с одним именем в HA стал бы дефектом (два ряда счётчиков под одной меткой instance ломают `increase()`), плюс алерт «живых реплик меньше двух» отдельным файлом. §93.10 — `scripts/deploy/rolling.sh`: сохранить образы ДО сборки, дамп ДО миграций, сборка образов ПО ОДНОМУ (параллельная вешает слабый сервер на линкере web с вшитым SPA), миграции пока старые реплики ещё работают, затем по одной реплике; `docker image prune -a` запрещён комментарием в коде — снёс бы версионные образы вместе с быстрым откатом. Вне рамок явно: одиночные PostgreSQL/Redis/Kafka/ClickHouse, сам хост, сам nginx-контейнер, долгие sync-запросы на выводимой реплике. Миграций нет

<a id="94"></a>

### §94 — Журнал отказов на входе («Отказы»)

[94-rejected-requests.md](94-rejected-requests.md)

**Журнал отказов на входе («Отказы»)** (развивает §3/§40/§41/§51/§67/§72/§77). Запрос к несуществующему узлу или недопустимым методом получает `node not found` / `http method not allowed for this node`, и следов от него не остаётся: служебный лог пишет отказ только на `debug` (на бою уровень info, а включённый debug — это кольцо на ~2000 строк с EXPIRE 1 ч на все три сервиса), в ClickHouse писать некому (лог живёт в таблице УЗЛА, которого нет, и подключения к CH у Receiver вообще нет), а `nexus_requests_total` не знает клиента и при 404 кладёт в метку `node` сырой путь из URL — каждый мусорный путь навсегда создаёт отдельный ряд. Хранилище — PostgreSQL в АГРЕГИРОВАННОМ виде (группа `(team_slug, node_path, reason, http_method)` → клиенты → последние сэмплы): ключ схлопывает поток, поэтому скан на 1000 rps даёт один `count = count + N` раз в 10 секунд, а не миллион вставок, и вопрос «кто эти клиенты» отвечается без группировки на каждом чтении. Сбор — одним middleware после `c.Next()` в группе `/api/v1` (раскладывать по местам возврата ошибок нельзя: 413 и 429 до доменного слоя не доходят), запись неблокирующая с дропом по переполнению, PTR-имя — из готового `platform/rdns` §67. Причина (`reason`) — стабильный код, а не текст ответа, и её проставляет обработчик: иначе 404 «узла нет» и 404 «pull-узел без HTTP-входа» неразличимы. Срок хранения — в «Настройки → Общие», 0…365 дней при дефолте 30, где `0` = сбор выключен и накопленное удаляется; уменьшение срока применяется СРАЗУ, а не в следующем суточном цикле, поэтому чистка ходит раз в час под локом §93.7 и режет по `last_seen` (группа живая, пока в неё падают отказы). Интерфейс — вкладка внутри существующего раздела «Логи» (`/logs/services` и `/logs/rejected`), а не новый пункт меню: сайдбар несёт избранные команды, и каждый пункт отжимает их вниз; пункт «Логи» открывается operator+, вкладка «Сервисы» остаётся admin-only (гейт на сервере — `/api/logs` не меняется). 502 и обращения вне `/api/v1` в журнал не пишутся — только метрика. Миграция 0040 (аддитивная)

<a id="95"></a>

### §95 — Маскирование секретов в логах узлов по шаблонам

[95-log-secret-masking.md](95-log-secret-masking.md)

**Маскирование секретов в логах узлов по шаблонам** (развивает §22/§39/§48/§51/§64/§70, дополняет §94). При `path_passthrough` (§39) секрет приходит от клиента В ПУТИ и оседает открытым текстом в логе узла ClickHouse (`url` = `.../bot<ТОКЕН>/getUpdates`, `method` = `bot<ТОКЕН>/getUpdates`): `platform/sensitive` маскирует по именам полей, `redactURL` — только query, маскирование nginx §94 — только access-лог балансировщика, а этот сток ими не закрыт (найдено на бою nexus-kz, узлы telegram/green-whatsapp). Решение — справочник **regex-шаблонов** (RE2) в PostgreSQL, по которым Sender маскирует `url`/`method`/`parameters` ПЕРЕД записью в ClickHouse; замена поддерживает группы (`$1..$9`), чтобы не терять смысл (`(bot[0-9]+):[\w-]+` → `$1:***`). Шаблоны глобальные, применяются по `sort_order`. Маскирование — в ЕДИНОЙ точке `chlog.Writer.Write` (до буфера И до retry-топика Kafka §38, иначе сырой токен утёк бы через `nexus.logs.retry`); набор держит атомарный провайдер, сидится из PG на старте и обновляется hot-reload секции `masking` без рестарта. Управление — «Настройки → Маскирование логов» (admin-only, CRUD `/api/log-masks` + preview); мутации публикуют reload. Границы v1: тела `request`/`response` не маскируются (план на v2), только новые записи, RE2 без backref/lookaround. §95.9: не дубль nginx-маскировки §94 — два разных стока (ClickHouse-лог Sender'а vs access-лог nginx). Миграция 0041 (аддитивная)

<a id="96"></a>

### §96 — Повтор берёт тело из очереди, а не из журнала

[96-replay-body-from-queue.md](96-replay-body-from-queue.md)

**Повтор берёт тело из очереди, а не из журнала** (развивает §7.4.1/§36.11/§79.2/§85, опирается на §22.2/§43 и §36). Боевой инцидент 31.08.2026 (`support`/`it_upr-vika`): «Повторить все сейчас» отправлял в приёмник **журнальную копию** тела, усечённую по `max_body_size` (50 000 рун + маркер `…(truncated)`) → приёмник получал оборванный JSON и отвечал 500 → запись снова неудачная → её повторяли снова, и так бесконечно; при этом §79.2 удалял строки оригинала, а §36.11 отменял его в DLQ, уничтожая последний след полного тела. Причина: гейт `IsTruncatedLogBody` подключён ровно в одном месте (§85.3, повтор за период), а `replayOne` (одиночный и массовый повтор) идёт мимо него. Решение: **журнал — индекс записей, источник тела — очередь Kafka**. Конверт ищется в `nexus.async.dlq` (живой хвост от committed offset группы `-dlq-reprocess`, затем глубокий скан от offset по времени), потом в `nexus.async.paused` и `nexus.async`; из конверта берутся тело, `Content-Type` и `forward_headers`, но НЕ `auth_header` (креды Receiver подставит заново). Конверта нет → журнальная копия, и только если она целая; усечённая → отказ с новой причиной `original_unavailable`, при котором оригинал НЕ отменяется и НЕ вычищается. Окно повтора с полным телом = retention топика (7 суток) и показывается в интерфейсе. Миграций нет

<a id="97"></a>

### §97 — Настраиваемые лимиты размера тела: конфиг — потолок, интерфейс — рабочее значение

[97-configurable-body-limits.md](97-configurable-body-limits.md)

**Настраиваемые лимиты размера тела: конфиг — потолок, интерфейс — рабочее значение** (развивает §43 и §14.5). До 1.34.0 `receiver.max_body_bytes` был единственным и жёстким: изменить его можно было только выкатом, и любое изменение действовало на всю шину безальтернативно. Повод — боевой инцидент 02.09.2026 (`conv`/`dconv`): лимит подняли до 300 МиБ, но вместе с ним подняли и риск — право прислать такое тело получили все узлы. Решение: конфиг задаёт **потолок** (под него настроены nginx, gRPC, Kafka и память; меняется выкатом), а администратор в настройках задаёт **рабочий лимит** (по умолчанию 100 МиБ) отдельно для sync и async. Выше потолка задать нельзя, `async ≤ sync`; изменение применяется на всех репликах **без рестарта** через существующий Redis pub/sub (секция `general`). Пара лимитов хранится одним `atomic.Pointer` — раздельные атомики дали бы рассогласованную пару на ветке paused-узла (§3.6). Миграций нет

<a id="98"></a>

### §98 — Юзабилити интерфейса и настройки защиты узла

[98-ui-usability-and-node-protection.md](98-ui-usability-and-node-protection.md)

**Юзабилити интерфейса и настройки защиты узла** (развивает §5.5, §44.K, §81.3, §36.10/§79.2, §94.7, §90.3, §79.3). Семь замечаний по итогам эксплуатации, у которых общая природа: механика в бэкенде уже была, а интерфейс её не показывал либо упирался в потолок, поставленный ради производительности и с тех пор не пересмотренный. (1) Поле секрета сохранённого узла показывает «Установлен» — флаги `*_set` бэкенд отдавал с §5.5, форма их не читала; гейт по типу авторизации обязателен, иначе подсказка врёт и сервер молча сохраняет старый секрет. (2) Колонки «Узел» во вкладке Kafka стали ссылками на журнал узла в периоде экрана; резолв «путь → id» СЕРВЕРНЫЙ (метрика несёт путь без слога команды, а клиентские резолверы ходят по членствам смотрящего), неоднозначные пути и `<unresolved>` остаются текстом. (3) Карточка отказа получила адрес `?rejected=<id>` и кнопку «Поделиться» со слогом команды — маршрут внесён в белый список §76. (4) «Очистить все неудачные» чистит ВСЕ, а не первую тысячу: батчи повторяются до исчерпания, инвариант §79.2 держится внутри батча, конечность обеспечена ожиданием мутации (`mutations_sync`, а не `lightweight_deletes_sync` — последнюю старый сервер отверг бы). (5) Глобальная политика защиты узла выведена в «Настройки → Общие» и применяется БЕЗ рестарта: цепочка стала четырёхуровневой (узел → общие настройки → config.yml → дефолт), Sender впервые подписан на секцию `general`, пара (порог, пауза) подменяется целиком одним `atomic.Pointer`. (6) Журнал узла виртуализован, потолок накопления поднят 1000 → 50 000; единица виртуализации — `<tbody>` на запись, чтобы раскрытая строка §77.1 измерялась целиком. (7) Поля секретов невидимы для менеджера паролей: маскировка CSS вместо `type="password"` плюс приём §90.3; форма сброса СОБСТВЕННОГО пароля сохраняет прежнее поведение. Миграций нет

<a id="99"></a>

### §99 — Группировка узлов

[99-node-groups.md](99-node-groups.md)

**Группировка узлов** (развивает §7.3, §22.5, §54, §86.10, §26; устройство справочника — по §24). В команде накапливаются десятки узлов, а единственный порядок на экране задан кодом («проблемные первыми, внутри статуса — по трафику», §22.5) — связанные интеграции ничем не объединены. Вводится общий для инсталляции справочник `node_groups` (имя — свободный текст с `UNIQUE (lower(name))`, описание, `sort_order`: меньше — выше) и поле узла `group_id` (nullable FK, `ON DELETE RESTRICT`, не более одной группы на узел). Группы НЕ привязаны к командам: одна и та же прикладная группа встречается в разных командах, а в сквозном режиме §86 команднозависимый справочник дал бы на экране несколько одноимённых групп. Ссылка идёт по `id`, а не по имени (в отличие от §24), поэтому переименование разрешено всегда, а блокируется только удаление используемой группы — на кнопке, сервером (`409 node_group.in_use`) и СУБД. `usage_count` не хранится, считается on-read (хранимый требует триггера — класс ошибок рассинхронизации, §24.1). Экран «Узлы»: узлы без группы первыми и БЕЗ заголовка (как сегодня), ниже секции по `sort_order, name`, пустые не выводятся; порядок узлов не меняется — группировка стабильно разбивает УЖЕ отсортированный список, поэтому «проблемные первыми» действует внутри своей группы, а заморозка порядка §86.10 работает без изменений. Таблица остаётся одной `<table>` (секция — `<tbody>`), иначе колонки разъедутся. Счётчик в заголовке считает видимые после фильтров узлы; сворачивание — в `localStorage`, фильтр по группе — в URL с зеркалом `sessionStorage` (§54). Поле «Группа» — комбобокс в правой колонке формы под «Командой» (§65) с пунктом «— Без группы —» и созданием из списка; строка добавлена на вкладку «Конфиг». Управление — «Настройки → Группы» (роль `manager`, `GET` доступен любой сессии). Сдвиг порядка переприсваивает весь порядок `(позиция+1)*10`: у исторических записей `sort_order` совпадает (дефолт 0) и обмен двух значений был бы no-op. Миграция 0042 (аддитивная)

<a id="100"></a>

### §100 — Зоны клика и природа навигационных элементов

[100-click-targets.md](100-click-targets.md)

**Зоны клика и природа навигационных элементов** (развивает §7.3, §79.3, §89.3, §98.2, §98.3). Оператор на бою не смог открыть узел кликом по карточке, при этом правая кнопка «Открыть в новой вкладке» работала: кликабельной была только НАДПИСЬ — 158 px из ~400 px карточки и 135 px из 1033 px строки, хотя §7.3 обещает «клик по строке таблицы или по карточке открывает §7.4», а строка подсвечивается целиком. Аудит всех навигационных элементов нашёл тот же дефект в топах Kafka (кликалась 1 колонка из 3), пять мест, где адрес есть, а элемент кнопка (переходы между вкладками узла, строка журнала отказов с адресом §98.3), и шесть мест с кнопкой внутри ссылки. Правило раздела: есть адрес → ссылка, нет адреса → кнопка, зона равна подсветке, интерактив не вкладывается в интерактив, тест проверяет ПРИРОДУ элемента. Приём — растянутая ссылка (три константы в lib/stretchedLink.ts: опора, ссылка, поднятые соседи). Неочевидности: под растянутой ссылкой stopPropagation бессилен (клик перехватывается ДО цели, останавливать нечего — спасает только подъём); опора на ячейке вместо строки схлопывает зону обратно; отказ опоры на `<tr>` уводит псевдоэлементы к корню страницы, поэтому обёртка таблицы объявлена второй опорой. Юнит-тестами зона не доказуема (в jsdom нет раскладки) — охраняется контракт классов, пиксели проверяет стенд через elementFromPoint

<a id="101"></a>

### §101 — Команда в идентичности узла

[101-team-node-identity.md](101-team-node-identity.md)

**Команда в идентичности узла: метка `team`, Grafana, алерты, рантайм-ключи** (развивает §6, §18, §22, §27, §44.E, §46, §52, §69, §78, §81, §94.8, §98.2; закрывает follow-up §86.8). В топах Kafka строка `telegram` не была ссылкой: путь занят узлами двух команд, а метрики несли только `node=<path>` — ряды складывались, резолвер отказывался строить ссылку; та же склейка в Grafana и алертах. Разбор нашёл, что «узел = путь» заложено и в рантайме: Sender искал узел async-сообщения по пути (доставка с адресом, авторизацией и CH-таблицей чужой команды), ключи Redis статуса и breaker'а, pull-воркеры и `rmq:health` — по пути, «Очередь» фильтровала `key == path` и читала тело по координатам без проверки владельца; Receiver ставил метку `node` из адреса до резолва — на бою 31 ряд с токенами Telegram-ботов, а `/api/metrics/diagnostics` отдавал пути всех команд любому токену `metrics:read`. Модель: для людей и PromQL узел — пара (слог команды, путь), для рантайма — `node_id` (переживает переименование и перенос между командами). Метка `team` во всех 14 per-node метриках, значения только из резолвнутого узла (наблюдатель `RouteInput.OnNodeResolved`: резолв до чтения тела невозможен), выходы до резолва — пустые метки. Контракты: `SendRequest.team_slug`, конверт и заголовки Kafka несут `node_id`/`team`, ключ партиции прежний; старый конверт с неоднозначным путём — DLQ `node_ambiguous` и сброс с алертом. Ключи Redis и `rmq:health` — по `node_id` с префиксом `id:`, `last_error` переносится при старте Web. Web читает Prometheus `by (team, node)`, ряды до обновления приписываются только однозначным путям; диагностика — только текущая команда; топы Kafka — строка на пару с чипом команды. Grafana: переменная `team` с `allValue: ".*"`; алерты `by (team, node…)`; `make check-alerts` и job в CI. Миграций нет, порядок выката Sender → Receiver → Web

<a id="102"></a>

### §102 — Запросы по методам

[102-method-breakdown.md](102-method-breakdown.md)

**Запросы по методам: рейтинг подпутей на вкладке «Метрики»** (развивает §21, §33.4, §39, §48, §79.4/§79.5, §84.5, §100). У passthrough-узла §39 колонка `method` хранит хвост пути, один узел обслуживает десятки подпутей — а на странице узла нет ни одной цифры в этом разрезе: «Всего», график трафика и латентность суммарны, и «сколько пришло на конкретный метод» добывается перебором комбобокса в журнале по одному методу. Раздел добавляет под графиком «Запросы» карточку «Запросы по методам»: горизонтальный рейтинг (строка на метод, длина полосы ∝ числу запросов, синий сегмент — доставлено, красный — ошибки), топ-8 + «Показать ещё» до 20, остаток свёрнут в «Остальные». Стопка по времени и кольцо отклонены: первая отвечает на другой вопрос и дорожает до `GROUP BY (интервал, метод)`, второе не сравнивает близкие доли. Единица — ЗАПИСЬ (как KPI); разбивка — одна одностадийная агрегация тем же `uniqueExprs` и тем же `searchConds`, что у `NodeKPI`, поэтому `Σ(по методам) == kpi.total` и строку «Остальные» вычитает клиент из того же снимка (оттого и флаг `with_methods=1` на существующем эндпоинте, а не отдельный ресурс: два запроса дали бы два окна). Двухстадийная свёртка `GROUP BY ID` не нужна — интервалов нет, поэтому деградация §79.5.1 (`chart_unit=attempts`) на рейтинг не распространяется. Неочевидности: `methods_truncated` считается по `LIMIT limit+1`, иначе при ровно 20 методах объявляется несуществующий хвост; при Σ > total («внешняя таблица §64, HLL-режим, долив батч-писателя») строка «Остальные» не рисуется вовсе, а не показывает нули; имя сокращается в СЕРЕДИНЕ (методы различаются хвостом) и посимвольно, а не CSS — иначе сокращение нечем проверить в jsdom; строка — настоящая `<a href>` (§100), а «(без подпути)» ссылкой не делается, потому что пустой фильтр открыл бы журнал целиком. Попутно закрыта дыра §33.4: дип-линк в журнал получил ключи `method`/`q`/`q_case`/`q_word`/`q_regex`/`client_host`, иначе тултип обещает число, посчитанное под фильтрами, а журнал открывается без них. Миграций нет

<a id="103"></a>

### §103 — Поиск узла по комментарию

[103-node-search-comment.md](103-node-search-comment.md)

**Поиск узла по комментарию** (развивает §62, §29, §54, §86, §100). Интеграции различаются назначением, а не адресом: «где у нас СДЭК», номер тикета — всё это оператор пишет в комментарий узла, но поиск шёл только по `path` и `target_url` (§62.6 прямо выносил комментарий «вне scope»). Одно условие на три поля и один параметр — `path ILIKE $n OR target_url ILIKE $n OR comment ILIKE $n` в `NodeRepoPg.List`, поэтому правка разом действует в шапке, на «Узлах» и в сквозном режиме §86. `GET /api/search/nodes` отдаёт `comment`. Узел, попавший в выдачу только благодаря комментарию, получает сниппет: ±40 символов вокруг совпадения с подсветкой; в шапке — третьей строкой, в таблице — внутри ссылки пути над растянутым псевдоэлементом, в карточке — над адресом без подъёма (иначе мёртвая зона). При совпадении в пути сниппета нет — иначе при запросе «vika» каждая строка стала бы трёхстрочной. Неочевидности: регистр сворачивается по кодпоинтам с картой смещений (согласовано с посимвольным `lower()` PG, индексы держатся при смене длины `İ`), расхождение JS и PG гасит только подсказку; сниппет строится по строке, ушедшей на сервер, а не по полю ввода; регистронезависимость кириллицы зависит от `LC_CTYPE` базы. Миграций нет

<a id="104"></a>

### §104 — Узлы, использующие элемент справочника

[104-catalog-usage.md](104-catalog-usage.md)

**Узлы, использующие элемент справочника** (развивает §23, §24, §99, §62/§86, §100). Справочники хостов, заголовков и групп общие на инсталляцию, а в Настройках видно только «узлов: N» — кнопка удаления используемого элемента заблокирована, а кем, не узнать. Счётчик становится кнопкой, открывающей диалог со списком узлов. API — три маршрута `GET /api/{node-groups|headers|allowed-hosts}/{id}/nodes` (только сессия, любая роль) с ответом `{items, total, visible, hidden}`: `total` — все команды тем же предикатом, что `usage_count`, `items` — видимые по членствам (admin не расширяет, §86.9) до 500 строк, чужие команды — только числом `hidden`. Предикат «узел ссылается на элемент» вынесен в константу рядом со счётчиком, из неё строятся оба запроса; ответ — один SQL-оператор (`count … FILTER` + `LEFT JOIN LATERAL`), поэтому числа и строки из одного снимка. Отдельный порт `CatalogNodeLister`, а не поля `ListNodesFilter`: фейки NodeRepo фильтр игнорируют (ложно-зелёные тесты), `List` расшифровывает креды, а пустой `TeamIDs` там значит «одна команда», здесь — «видимых нет». Хост-привязка узла с `url_mode ≠ from_request` помечена «не действует»: Receiver её не проверяет, удаление паттерна она блокирует, а в форме узла её не видно. Строки — настоящие ссылки; для групп — «Показать на рабочем столе» (`/?team=*&group=<id>`). Попутно закрыто отставание счётчиков: привязка хоста, сохранение, удаление и копирование узла сбрасывают кеш справочников. §104.8 (найдено на стенде): все окна — настоящие модальные диалоги (`DialogFrame`: роль, имя по заголовку, фокус, Tab по кругу), страница входа стирает зеркала прежней сессии (фильтры §54, строка поиска §62, режим §86). Миграций нет

<a id="105"></a>

### §105 — Клиент запроса в логах: фильтр по IP

[105-log-client-filter.md](105-log-client-filter.md)

**Клиент запроса в логах: фильтр по IP** (развивает §67, §48, §72, §78.6, §79.4, §102.6). Разбор боя показал, что фильтр «Хост клиента» прячет клиентов без PTR-записи (`192.168.2.5` слал 61 запрос из 100 на `messengers/mts/traffic`, а в фильтре его не было), не знает периода и теряет записи, у которых имя не успело отрезолвиться. Новый фасет `GET /api/nodes/{id}/logs/clients?from=&to=` группирует записи по IP (`uniqExact(ID)`, та же единица, что у списка), подписывает их самым свежим именем за окно (`argMaxIf`) и по умолчанию смотрит последние 24 часа. Фильтр «Клиент» ставит существующий серверный параметр `ip` (он уже общий для списка, счётчика, стрима, KPI и рейтинга методов); значения без IP (внешние таблицы §64) — прежний `client_host`. `ip` попадает в адрес вкладки и в переход «метрики → журнал». Резолвер переходит на stale-while-revalidate: протухшая запись кеша отдаёт прежнее имя и обновляется в фоне, пустое имя остаётся только у первой записи нового IP. Клиент в самой записи лога по-прежнему не показывается. Миграций нет

<a id="106"></a>

### §106 — Имя клиента без PTR: NetBIOS-опрос и дозаполнение client_host

[106-netbios-client-host.md](106-netbios-client-host.md)

**Имя клиента без PTR: NetBIOS-опрос и дозаполнение client_host** (развивает §67, §105, §94, §42.10, §20, §70.4). Разбор боя показал, что 7 % записей `vika/dadata_suggestions` без имени клиента: в корпоративном DNS нет PTR-записей для подсетей 192.168.2/3/6 (A-записи есть), а хосты — Windows-машины домена, отвечающие на NetBIOS Node Status. Резолвер получает второй этап: PTR пуст → запрос NBSTAT на UDP/137 (пакет `platform/netbios`, чистый Go, фаззинг парсера), берётся уникальное имя `<00>` и дописывается DNS-суффикс из конфига. Этап выключен по умолчанию (`sender.rdns.netbios`, рестарт sender и receiver). Задача Sender'а по cron-расписанию из «Настройки → Общие» (`general.client_host_backfill_cron`, по умолчанию `0 * * * *` (раз в час), пусто — выключено, применяется без перезапуска) находит IP с пустым `client_host`, резолвит их полной цепочкой и дописывает имена одной мутацией `transform()` на таблицу; непустые имена не трогаются. Проба с боя: UDP/137 из контейнера проходит, но большинство хостов серверу шины не отвечают — главный объём закрывается регистрацией PTR. Миграций нет

<a id="107"></a>

### §107 — Потоковые подписки и медленные ответы: SSE на GET и таймауты вне breaker

[107-node-streams-and-slow-timeouts.md](107-node-streams-and-slow-timeouts.md)

**Потоковые подписки и медленные ответы** (развивает §40, §55, §80.5 п. 2, §81, §83, §94). Разбор команды `mcp`: MCP-клиент после подключения открывает GET-канал `text/event-stream`, а синхронный путь шины отдаёт ответ только целиком (`io.ReadAll` в Sender, unary gRPC) — канал висит до `timeout_ms`, пишет `upstream_timeout` на каждую сессию, а таймауты подряд открывают брейкер, и вызовы инструментов получают 503 (8–10 случаев на узел). Две настройки узла. «Не открывать поток (SSE) на GET» (`sse_decline`, только `request`): `IsSSESubscribe` (GET + `Accept` с `text/event-stream`, q≠0) проверяется в `checkNodeAcceptsSync` после `Disabled` и до паузы/метода/авторизации, Receiver отвечает `405` с `Allow` и помечает ответ `MarkProxiedResponse` — это не отказ §94, Sender не вызывается, виден только в `nexus_requests_total{status="405"}`; dry-run получает шаг `stream.declined`. «Не считать таймаут отказом защиты» (`breaker_ignore_timeouts`, все типы): `httpclient` по `httptrace.GotConn` помечает таймаут при установленном соединении `port.ErrResponseTimeout`, `classifyUpstream` при флаге даёт воздержание; отказ соединения, DNS, TLS и таймаут соединения по-прежнему открывают брейкер; статус узла не меняется. Флаг идёт в Sender полем proto `34` (sync) и из БД (async). Попутно: выборка узла Receiver из PostgreSQL теряла `incoming_auth_dynamic_*` — исправлено с тестом-сторожем полей. Миграция `0043`, выкат Receiver → Sender → Web


<a id="108"></a>

### §108 — Отмена изменения узла из журнала аудита

[108-audit-revert.md](108-audit-revert.md)

**Отмена изменения узла из журнала аудита** (развивает §7.13, §91, §63, §26/§87). Строка `node.update` журнала (полная правка и смена статуса) получает у администратора кнопку «Отменить изменение»: выбранные поля узла возвращаются к «Было», отмена пишется новой строкой `node.revert` того же формата (с `reverted_from`), которую тоже можно отменить. Журнал остаётся append-only — неактуальность строки (текущее значение хоть одного поля ≠ «Стало», или узел удалён) вычисляется на лету и подсвечивается чипом и фоном. Отменяются только 24 скалярных поля, которые `diffNodes` пишет со значениями; креды (`"changed"`) и сводка `async_ack_spec` не восстанавливаются, поля вне diff не трогаются. Диалог показывает по каждому полю «сейчас → станет»: перебитые позже поля и поля, связанные с изменёнными кредами, не отмечены по умолчанию. Применение идёт тем же конвейером, что форма узла, с проверкой «значения удержались» после нормализации; только статус — облегчённым путём `SetStatus`. Конфликт — по `updated_at` узла (409). Только роль admin и только браузерная сессия (`RequireSessionOnly`). Миграций нет, выкат только Web

<a id="109"></a>

### §109 — Устойчивость sync к рестарту Sender и шум Sentry

[109-sender-restart-resilience.md](109-sender-restart-resilience.md)

**Устойчивость sync к рестарту Sender и шум Sentry** (развивает §3, §4, §9.3, §14, §42.10, §93, §94, §101.13). Разбор Sentry за неделю: каждый выкат единственной реплики Sender'а давал 46–96 с полного отказа sync (до 441 запроса за окно, NEXUS-T/S), потому что порт gRPC открывался после полного прохода `BackfillBodySizes` по всем лог-таблицам, клиент Receiver'а переподключался с дефолтным backoff до 120 с, а вызов падал fail-fast с 502. Backfill уходит в фон после открытия порта (Sender и Web), старт пишет длительности фаз; клиент `grpcsender` переподключается с backoff 100 мс…2 с, берёт готовое соединение пула и ждёт готовности не дольше `sender_grpc.ready_wait_ms` (дефолт 15 с) — RPC не уходит до готовности транспорта, дублей нет; недоступный Sender → доменная `ErrSenderUnavailable` → 503 + `Retry-After: 5`, WARN, счётчик `nexus_sender_ready_wait_total`. Уход клиента: Receiver 499 + Debug без журнала отказов, Web — хелпер вместо `ErrorWithOp`. Путь с невалидным UTF-8 → 404 без обращения к хранилищу (раньше PostgreSQL 22021 → 502). Sentry маскирует `bot<id>:<secret>` в любом поле события. Integration-тесты берут образ ClickHouse из `NEXUS_TEST_CLICKHOUSE_IMAGE` — проверка кандидата на замену 24.10 с уплывшим трекером памяти (KZ). Миграций нет; ответ на недоступный Sender сменился с 502 на 503

<a id="110"></a>

### §110 — Резервная копия конфигурации: экспорт и импорт

[110-config-backup.md](110-config-backup.md)

**Резервная копия конфигурации** (развивает §5, §18, §19, §64, §70, §90, §26; закрывает часть §16). Вкладка «Настройки → Резервная копия» (только admin, только браузерная сессия): выгрузка всей конфигурации — команды, узлы с кредами (UUID сохраняются), группы, каталоги, шаблоны ClickHouse, маскирование, глобальные настройки кроме подключения к ClickHouse, пользователи с bcrypt-хешами и членством, API-токены (хеши), реестр инстансов, личные настройки — в один файл, зашифрованный паролем (Argon2id + AES-256-GCM, не зависит от `ENCRYPTION_KEY`). Восстановление — только на чистом экземпляре (нет узлов и команд кроме Default; тот же признак, что у гейта первого запуска §70.5, пересчитывается под `LOCK TABLE` в транзакции записи), с предпросмотром (dry-run записи в PostgreSQL с откатом), вводом адреса сервера и сверкой хеша предпросмотра. Имена баз ClickHouse пересчитываются по идентификатору целевой ноды; базы и таблицы логов создаются до записи в PostgreSQL, уже существующие доводятся до текущей схемы. Сид-строки сопоставляются по естественным ключам; узлы, не проходящие нынешнюю проверку, импортируются выключенными; узлы RabbitMQAsync по умолчанию на паузе. Логи ClickHouse, аудит и `instance_identity` не переносятся. Миграций нет, выкат только Web

<a id="111"></a>

### §111 — Устойчивый первый старт ноды с `instance.id`

[111-first-start-rebase.md](111-first-start-rebase.md)

**Устойчивый первый старт ноды с `instance.id`** (развивает §70.5, §93, §110). Пустая нода с непустым идентификатором могла навсегда перестать подниматься («team "default" is already bound to "nexus_default"»): право переименовать базу Default в `nexus_<id>_default` давал одноразовый факт «строку `instance_identity` вставил этот процесс». Его перехватывали оборванный первый старт Web (Redis, ClickHouse), Receiver или Sender, стартовавшие раньше, и соседняя реплика Web; старт без ClickHouse переименование пропускал вовсе. Теперь право определяется состоянием ноды — «свежий PostgreSQL и базы ClickHouse ещё не захватывались», тот же составной признак, что у гейта первого запуска, — и перепроверяется на каждом старте; сверка имён идёт до проверки доступности ClickHouse, запись условная (реплики не мешают друг другу). Вторая причина отказа одновременно стартующих реплик — в гейте ClickHouse: реплика, заставшая таблицу-маркер без строки (соседняя ещё захватывает базу), получала отказ гейта первого запуска на собственной базе; нода с идентификатором теперь ждёт запись маркера и решает по его содержимому, для ноды без идентификатора правило §70.5 прежнее. Отказы для ноды с узлами и для ноды, уже захватившей базы под старым именем, сохранены. Миграций, ключей конфига и изменений интерфейса нет, выкат только Web

<a id="112"></a>

### §112 — Ротация логов контейнеров Docker

[112-docker-log-rotation.md](112-docker-log-rotation.md)

**Ротация логов контейнеров Docker** (развивает §5.4 DEPLOYMENT, §93). Ни один compose-файл не задавал `logging:`, и Docker писал вывод контейнеров драйвером `json-file` без ограничения: на боевом srv-p-1c-bus лог nginx вырос до 1.2 ГБ за 4 недели (~15 ГБ в год), обнулялся только пересозданием. Теперь каждый сервис с `image:`/`build:` в каждом compose-файле объявляет `json-file` с `max-size`/`max-file` из `.env` (`DOCKER_LOG_MAX_SIZE`=50m, `DOCKER_LOG_MAX_FILE`=5 — потолок 250 МБ на контейнер) через якорь `x-logging`; оверлеи-заплатки наследуют. Выбрано compose, а не `daemon.json`: едет с тегом, не трогает чужие контейнеры хоста, не требует рестарта dockerd; драйвер остаётся `json-file` ради совместимости со сборщиками и `docker logs`. Применяется только пересозданием контейнера: посервисный выкат с `--no-deps` зависимости не трогает — Kafka/Redis/Prometheus/nginx пересоздаются отдельно. Тест-страж `tests/deploy` краснеет на сервисе без `logging` и на расхождении дефолтов между файлами. Миграций, ключей `config.yml` и изменений интерфейса нет

<a id="115"></a>

### §115 — Выгрузка логов узла в Excel и иконка вкладки

[115-logs-excel-export.md](115-logs-excel-export.md)

**Выгрузка логов узла в Excel и иконка вкладки** (развивает §7.4, §42, §48, §61, §64, §72, §77, §78.6, §95, §26). Кнопка «Выгрузить» рядом со «Сбросить» в расширенных фильтрах вкладки «Логи» открывает форму: фильтры вкладки (редактируемые), «строк не более» (до `max_rows`, 50 000), флажок тел, живая оценка (записи, объём по `request_size`/`response_size` без чтения тел). Файл `.xlsx` пишется собственным потоковым writer'ом на stdlib прямо в ответ: лист «Логи» — все 25 колонок ClickHouse под их именами, запись = новейший подходящий прогон по ID (как список), даты в поясе браузера, строки только текстом (без формул), тело ≤ 32 767 символов; лист «Параметры» — фильтры, лимиты и статус полноты (полная / ограничена строками / объёмом / НЕПОЛНАЯ). Чтение: top-N ключей по лёгким колонкам без `LIMIT 1 BY ID` (дедуп в Web), затем строки батчами по ID с голым `date_request BETWEEN` для отсечения гранул (иначе внешняя таблица §64 сканируется на каждый батч). Лимиты `web.logs_export.*` (строки, 100 МиБ текста, символов тела, 2 выгрузки на реплику, 5/мин на пользователя, таймаут запроса 60 с); все роли, только браузерная сессия; аудит `node.logs_export`. Иконка: `index.html` ссылался на несуществующий `/nexus.svg` — знак сайдбара выпускается Vite как хешированный ассет. Миграций нет, выкат только Web

<a id="116"></a>

### §116 — Go 1.27.4, обновление зависимостей и PostgreSQL 16.16

[116-go127-deps-pg16.md](116-go127-deps-pg16.md)

**Go 1.27.4, обновление зависимостей и PostgreSQL 16.16 — перенос боевого кластера в Docker** (развивает §5, §13, §74, §93). Go 1.26.8 → 1.27.4 (GO-2026-6859 в `net/http`), базовый образ сборки закреплён точным тегом `golang:1.27.4-alpine`, линтер в CI — golangci-lint v2.15.0 через `go install` (образ v2.12 не читает export data Go 1.27). Go-модули — до последних версий, npm `web-ui` — в пределах мажорных (мажоры React 19/Tailwind 4/Vite 8 и др. — отдельное ТЗ). PostgreSQL 16 — минимальная поддерживаемая версия (новые миграции могут использовать возможности 13–16); образ `postgres:16.16-alpine` закреплён во всех compose, integration-тестах и CI, страж `tests/deploy` краснеет на плавающем теге. Боевой нативный PostgreSQL 12 переносится в контейнер стека целиком — все базы и роли с паролями — скриптом `scripts/deploy/pg_migrate_native.sh` (`check`/`dump`/`restore`/`fence`/`verify`): клиент 16.16 по сокету хоста от UID `postgres`, том инициализируется от `postgres` с методом `md5` (хеши md5 из 12 иначе не входят) только для частных сетей, порт — на `127.0.0.1`; восстановление во временный контейнер без публикации порта, пока нативный ещё работает, с `ON_ERROR_STOP`; переносятся свойства `postgres`/`template1` и сеансовые настройки сервера (часовой пояс, форматы); сверка баз, ролей, настроек, строк и схемы; `dump`/`fence` ловят запись в источник после дампа. Нативный сервер выключается, но остаётся путём отката базы. Миграций схемы и ключей `config.yml` нет


<a id="117"></a>

### §117 — Переход к узлу из «Отказов»

[117-rejected-node-link.md](117-rejected-node-link.md)

**Переход к узлу из «Отказов»** (развивает §94, §78/§100, §79, §101.10, §39, §109.6/§95, §74). Отказы, причина которых относится к существующему узлу («узел выключен», «метод запрещён», «нет авторизации», «адрес запрещён», «адрес не того типа»), получают ссылку на узел: «↗ узел» в строке таблицы (настоящий `<a>` поверх растянутой ссылки строки) и блок «Узел» в карточке — текущий путь, команда, статус, «Открыть узел» и «Включить» (вкладка «Очередь») у выключенного. Узел **фиксируется в момент отказа**, а не ищется по пути на чтении: путь группы — это путь адреса, и у passthrough-хвоста, legacy-«чтения B» и переименованного узла он с путём узла не совпадает. Receiver передаёт ID узла из наблюдателя резолва (`ResolvedNode{TeamSlug, Path, ID}`) в журнал, колонка `rejected_groups.node_id` (0045, без FK, вне уникального ключа, `COALESCE` при UPSERT), Web отдаёт `node {id, path, status, team_slug, team_name}` по текущему состоянию узла или `node_deleted`. Попутно закрыта утечка: путь группы и сэмпла писался без `MaskBotTokens`, и секрет токена Telegram-бота passthrough-узла попадал в PostgreSQL, интерфейс и CSV; теперь `bot<id>:***`, а накопленные группы с секретом удаляют миграции 0044 (в пути) и 0046 (в слоге команды). Границы: отказы до резолва ссылки не получают; группы до §117 получают узел при следующем отказе; узел чужой команды (legacy-«чтение B») оператору не показывается, администратору открывается, если он участник.

<a id="118"></a>

### §118 — Дедупликация доставки: анализ, `X-Nexus-Id`, мягкая остановка Sender

[118-delivery-dedup.md](118-delivery-dedup.md)

**Дедупликация доставки: анализ, сквозной `X-Nexus-Id`, мягкая остановка Sender** (развивает §3.6, §27.4/§27.14, §16, §30, §36, §83, §85, §93, §109, §113, §114). Ответ на вопрос «дедуплицировать ли на уровне Nexus без доработок 1С». §3.6 обещал «идемпотентность на стороне приёмника — в конверте стабильный `id`», но конверт до получателя не доходил: ключа у 1С не было. Разобрано, где шина сама рождает повторы (остановка/деплой Sender рвал доставку посреди HTTP; падение между 2xx и commit; ребаланс; таймаут после отправки и любой не-2xx повторяются через DLQ до 24 ч; копии до commit; неидемпотентный producer Kafka; RabbitMQ без `message_id`) и как это решают SQS FIFO, Azure Service Bus, NATS, Camel/Spring/MuleSoft, Standard Webhooks, Stripe/IETF `Idempotency-Key`, Envoy. Граница: exactly-once на внешний HTTP со стороны отправителя невозможен — мейнстрим «стабильный ID доставки + не плодить своих повторов». Реализовано: **Д1** — заголовок `X-Nexus-Id` (= ID записи лога) в каждом исходящем запросе, одинаковый на всех повторах; не `Idempotency-Key`, потому что с ним `net/http` сам переотправляет POST. **Д2** — мягкая остановка: чтение на контексте приложения, доставка и commit — на отвязанном контексте, доигрывание под `shutdown.timeout_sec` параллельно с `GracefulStop`, `stop_grace_period` во всех compose. Попутно: исправлен двойной `msgID()` у RabbitMQAsync и ложь про «идемпотентный producer». Предложение (после замера на бою запросами 118.11): журнал доставленных (Д3) + флаг узла «получатель не идемпотентен» (Д4); дедупликация на входе по хешу (Д5) не рекомендуется — 1С шлёт растущие пакеты.

<a id="119"></a>

### §119 — Строка запроса без пересборки, ответ 500 вне защиты узла, ответ открытой защиты

[119-raw-query-and-breaker-500.md](119-raw-query-and-breaker-500.md)

**Строка запроса без пересборки, ответ 500 вне защиты узла, ответ открытой защиты** (развивает §3.4, §4, §9.5, §39, §41, §55, §78.7, §81, §85, §95, §107.3, §108). Повод — жалоба MCP-команды: OData-запросы к 1С с `$filter` получали 500, потому что Receiver раскладывал строку запроса в `url.Values` и собирал через `Encode()` — пробел `%20` доходил до 1С как `+`, а 1С читает `+` буквально; пять таких ответов подряд закрывали breaker всего узла, включая `/hs/mcp-1c`, и клиент получал пустой 503. **Строка запроса уходит побайтно** (порядок, кодирование, `?wsdl`, пары с `;`, query `target_url`); вырезаются только служебные `url_param_name` и поле динамической авторизации (по раскодированному имени), `__replay_of` и входящая query-креда остаются; единственная нормализация — percent-кодирование недопустимых в URI байтов (в т.ч. `#`). Та же строка — в async-конверте, повторе из журнала (без пересборки и в окне повтора) и dry-run (`%20`). **Флаг узла «Не считать ответ 500 отказом защиты»** (`breaker_ignore_internal_errors`, 0047, proto 35) — ответ ровно 500 даёт воздержание breaker'а; 502/503/504 и транспорт по-прежнему отказы; повторы, исход узла, журнал и ответ не меняются. **Ответ открытой защиты** — `503 {"error":"circuit breaker open"}` + `Retry-After` = остаток паузы (вверх, минимум 1), собирает Sender. Выкат Receiver → Sender → Web; откат — 1 миграция. Вне рамок: раскодированный хвост пути passthrough, повтор записей до выката (`+`), 429 без `Retry-After`.

---

## Как пользоваться

- Открывайте конкретный раздел, чтобы не загружать весь файл.
- Внутри файлов сохранены оригинальные номера подпунктов (`### 3.1`, `### 7.4.1` и т.д.).
- Для общего обзора есть таблица выше.
- Исходный сводный документ `nexus_spec.md` остаётся источником правды и обновляется при правках разделов (при изменении раздела не забывайте синхронизировать сводный файл, либо генерируйте его сборщиком).

## Что уже реализовано

Карта реализации по разделам ТЗ — в [../IMPLEMENTATION.md](../IMPLEMENTATION.md).
Там же — ссылки на ключевые файлы кода, архитектурные решения и список «куда копать дальше».
