// Package config — единый конфиг для трёх сервисов (Receiver, Sender, Web).
//
// Структура соответствует §8.3 ТЗ. Каждый бинарь читает общие секции
// (logging, sentry, postgres, redis, clickhouse, kafka) и свою специфичную
// (receiver / sender / web).
package config

import "time"

// Config — корневая структура конфига.
type Config struct {
	Instance   InstanceSection   `yaml:"instance"`
	Build      BuildSection      `yaml:"build"`
	Shutdown   ShutdownSection   `yaml:"shutdown"`
	Logging    LoggingSection    `yaml:"logging"`
	Sentry     SentrySection     `yaml:"sentry"`
	Otel       OtelSection       `yaml:"otel"`
	Postgres   PostgresSection   `yaml:"postgres"`
	Redis      RedisSection      `yaml:"redis"`
	ClickHouse ClickHouseSection `yaml:"clickhouse"`
	Kafka      KafkaSection      `yaml:"kafka"`
	Prometheus PrometheusSection `yaml:"prometheus"`
	Receiver   ReceiverSection   `yaml:"receiver"`
	Sender     SenderSection     `yaml:"sender"`
	Web        WebSection        `yaml:"web"`
}

// InstanceSection — идентификация ноды (инстанса) Nexus, §70.1.
//
// Нода — самостоятельное развёртывание со своими PostgreSQL/Redis/Kafka,
// которое пишет логи в ОБЩИЙ с другими нодами ClickHouse. ID разводит имена
// БД (`nexus_<id>_<slug>` вместо `nexus_<slug>`) и служит тегом Sentry, меткой
// метрик и атрибутом логов.
//
// Пустой ID = нода, существовавшая до §70: имена БД и все сигналы прежние.
// Значение неизменяемо после первого запуска — сверяется с instance_identity
// в PostgreSQL (§70.5), потому что смена ID не переименовывает уже созданные БД.
//
// AdoptUnowned — аварийный обход гейта первого запуска: разрешает присвоить
// существующую в ClickHouse БД без маркера владения (например, если PostgreSQL
// пересоздали, а ClickHouse остался). Чужой маркер он не перебивает никогда.
type InstanceSection struct {
	ID           string `yaml:"id"`
	AdoptUnowned bool   `yaml:"adopt_unowned"`
}

// PrometheusSection — адрес Prometheus-сервера, который Web-сервис опрашивает
// для дашбордов метрик панели (§21, §6). Это НЕ scrape-эндпоинт /metrics
// самих сервисов, а источник для query/query_range.
//
// URL пуст → API метрик деградирует: глобальные KPI (входящие/исходящие за
// 24ч), очередь Kafka и per-node throughput недоступны; per-node счётчики и
// перцентили на странице узла продолжают считаться из ClickHouse.
type PrometheusSection struct {
	URL       string `yaml:"url"`
	TimeoutMs int    `yaml:"timeout_ms"`
}

// OtelSection — параметры OpenTelemetry distributed tracing (§16 ТЗ, Phase 8.2).
// При Enable=false весь tracing — no-op (глобальный TracerProvider не
// устанавливается, span'ы не создаются). При Enable=true span'ы
// экспортируются OTLP/HTTP в OtlpEndpoint (по умолчанию http://otel-collector:4318
// для docker-compose; localhost:4318 — для разработчика).
//
// SampleRate=0 → drop all; 1.0 → отправлять каждый. Между — head-based
// ratio-sampler.
type OtelSection struct {
	Enable       bool    `yaml:"enable"`
	OtlpEndpoint string  `yaml:"otlp_endpoint"`
	OtlpInsecure bool    `yaml:"otlp_insecure"`
	SampleRate   float64 `yaml:"sample_rate"`
	ServiceName  string  `yaml:"service_name"`
	Environment  string  `yaml:"environment"`
}

type BuildSection struct {
	ProjectName string `yaml:"project_name"`
	Version     string `yaml:"version"`
	// Commit / BuildDate — вшиваются ldflags'ом из git (см. Makefile) и
	// копируются из build.Option в bootstrap. Отдаются в GET /api/version (§34.3).
	Commit    string `yaml:"commit"`
	BuildDate string `yaml:"build_date"`
}

// ShutdownSection — как сервис уходит по SIGTERM (§93.5). Общая для всех трёх
// сервисов: остановка у них устроена одинаково, а разные значения на Receiver и
// Sender означали бы, что выкат рвёт запрос на полпути между ними.
type ShutdownSection struct {
	// DrainSec — сколько ждать между «я больше не готов» (/ready → 503) и
	// собственно остановкой HTTP/gRPC-сервера.
	//
	// Пауза нужна балансировщику: пока он не заметил 503 (или пока rolling.sh
	// не убрал реплику из upstream), он продолжает слать сюда новые запросы, и
	// остановка в этот момент отдала бы клиенту разрыв соединения.
	//
	// 0 означает «дефолт» (5 с), как и во всех остальных секциях конфига.
	// Чтобы ВЫКЛЮЧИТЬ дренаж и вернуть поведение до §93, задайте отрицательное
	// значение: yaml не отличает «не указано» от «указан ноль», а молча
	// игнорировать явный ноль было бы хуже, чем потребовать -1.
	DrainSec int `yaml:"drain_sec"`

	// TimeoutSec — потолок ожидания уже принятых запросов после начала
	// остановки.
	//
	// Раньше был зашит константой 30 с, и это рвало долгие синхронные вызовы:
	// таймаут внешнего узла у sync-запроса доходит до 600 с (§16), а такой
	// запрос на выводимой реплике просто обрывался на 30-й секунде — клиент
	// получал разрыв, в логах шины оставался done=false без внятной причины.
	// Значение подбирается под самый долгий узел: меньше — рвём, сильно
	// больше — выкат стоит и ждёт зависший вызов.
	TimeoutSec int `yaml:"timeout_sec"`
}

// Drain — пауза между «не готов» и остановкой сервера. Отрицательное значение
// в конфиге означает «дренаж выключен» и превращается здесь в ноль.
func (s ShutdownSection) Drain() time.Duration {
	if s.DrainSec <= 0 {
		return 0
	}
	return time.Duration(s.DrainSec) * time.Second
}

// Timeout — потолок ожидания уже принятых запросов при остановке.
func (s ShutdownSection) Timeout() time.Duration {
	return time.Duration(s.TimeoutSec) * time.Second
}

// LoggingSection — параметры логгера. Поля совпадают с
// github.com/vsilchenkov/logging.Config (см. §14.1 ТЗ).
type LoggingSection struct {
	Level        int    `yaml:"level"`
	OutputInFile bool   `yaml:"output_in_file"`
	Dir          string `yaml:"dir"`
	Debug        bool   `yaml:"debug"`
}

// SentrySection — параметры Sentry. Поля совпадают с
// github.com/vsilchenkov/logging.SentryConfig (см. §14.2 ТЗ).
type SentrySection struct {
	Use              bool    `yaml:"use"`
	Dsn              string  `yaml:"dsn"`
	Environment      string  `yaml:"environment"`
	Level            int     `yaml:"level"`
	AttachStacktrace bool    `yaml:"attach_stacktrace"`
	EnableTracing    bool    `yaml:"enable_tracing"`
	TracesSampleRate float64 `yaml:"traces_sample_rate"`
	Debug            bool    `yaml:"debug"`
}

type PostgresSection struct {
	Host               string `yaml:"host"`
	Port               int    `yaml:"port"`
	Database           string `yaml:"database"`
	User               string `yaml:"user"`
	Password           string `yaml:"password"`
	MaxOpenConns       int    `yaml:"max_open_conns"`
	MaxIdleConns       int    `yaml:"max_idle_conns"`
	ConnMaxLifetimeMin int    `yaml:"conn_max_lifetime_min"`
}

type RedisSection struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
	DB   int    `yaml:"db"`
	// Username — Redis ACL-пользователь (Redis 6+). Пустая строка =
	// дефолтный пользователь (обратная совместимость). Нужен, когда
	// сервер поднят с ACL и default-юзер выключен.
	Username           string `yaml:"username"`
	Password           string `yaml:"password"`
	PoolSize           int    `yaml:"pool_size"`
	MinIdleConns       int    `yaml:"min_idle_conns"`
	DialTimeoutMs      int    `yaml:"dial_timeout_ms"`
	ReadTimeoutMs      int    `yaml:"read_timeout_ms"`
	WriteTimeoutMs     int    `yaml:"write_timeout_ms"`
	NodeTTLSec         int    `yaml:"node_ttl_sec"`
	SessionTTLSec      int    `yaml:"session_ttl_sec"`
	RatelimitWindowSec int    `yaml:"ratelimit_window_sec"`
}

type ClickHouseSection struct {
	Host             string `yaml:"host"`
	Port             int    `yaml:"port"`
	Database         string `yaml:"database"`
	User             string `yaml:"user"`
	Password         string `yaml:"password"`
	BatchSize        int    `yaml:"batch_size"`
	FlushIntervalSec int    `yaml:"flush_interval_sec"`
	BufferMaxSize    int    `yaml:"buffer_max_size"`
	Workers          int    `yaml:"workers"`
}

type KafkaSection struct {
	Brokers    string `yaml:"brokers"`
	AsyncTopic string `yaml:"async_topic"`
	DLQTopic   string `yaml:"dlq_topic"`
	// RetryTopic — топик durable-буфера проваленных CH-батчей (§38). Sender
	// продьюсит сюда батч, который не удалось вставить в ClickHouse (CH лежит),
	// а отдельный consumer-group дренит его обратно в CH после восстановления.
	// Заменяет локальный NDJSON-fallback. Пусто → retry-через-Kafka выключен.
	RetryTopic string `yaml:"retry_topic"`
	// PausedTopic — delay-топик отложенных сообщений paused-узлов (§3.6).
	// Основной consumer переиздаёт сюда сообщение узла на паузе и коммитит
	// offset основного топика: партиция не блокируется бэклогом одного узла
	// (в одну партицию по хешу node_path попадают РАЗНЫЕ узлы). Отдельный
	// sweeper циркулирует топик и доставляет сообщения после снятия паузы.
	PausedTopic   string               `yaml:"paused_topic"`
	ConsumerGroup string               `yaml:"consumer_group"`
	Topic         KafkaTopicSection    `yaml:"topic"`
	Producer      KafkaProducerSection `yaml:"producer"`
	Consumer      KafkaConsumerSection `yaml:"consumer"`
}

// PausedGroupSuffix — суффикс consumer-group sweeper'а delay-топика (§3.6).
// Живёт здесь, потому что группу должны одинаково вычислять ДВА сервиса:
// Sender (читает топик) и Web (§35 peek считает от committed offset этой
// группы). Разъедутся — вкладка «Очередь» покажет неверный бэклог.
const PausedGroupSuffix = "-paused"

// PausedGroup возвращает имя consumer-group sweeper'а delay-топика.
func (k KafkaSection) PausedGroup() string { return k.ConsumerGroup + PausedGroupSuffix }

// DLQGroupSuffix — суффикс consumer-group авто-репроцессора DLQ (§36.2). Как и
// PausedGroupSuffix, живёт в конфиге, потому что группу вычисляют ДВА сервиса:
// Sender (репроцессор читает и коммитит DLQ) и Web (§96 ищет оригинальный
// конверт от committed offset этой группы — там стоят ещё не разобранные
// сообщения). Разъедутся — поиск конверта начнётся не с той позиции и повтор
// решит, что тела нет.
const DLQGroupSuffix = "-dlq-reprocess"

// DLQGroup возвращает имя consumer-group авто-репроцессора DLQ.
func (k KafkaSection) DLQGroup() string { return k.ConsumerGroup + DLQGroupSuffix }

// ClogRetryGroupSuffix — суффикс consumer-group повтора записи в ClickHouse
// (§38). Группу вычисляют Sender (читает retry_topic) и Web (§113.7: роль
// группы на экране Kafka).
const ClogRetryGroupSuffix = "-clog-retry"

// ClogRetryGroup возвращает имя consumer-group повтора записи в ClickHouse.
func (k KafkaSection) ClogRetryGroup() string { return k.ConsumerGroup + ClogRetryGroupSuffix }

type KafkaTopicSection struct {
	Partitions        int    `yaml:"partitions"`
	ReplicationFactor int    `yaml:"replication_factor"`
	MinInsyncReplicas int    `yaml:"min_insync_replicas"`
	RetentionMs       int64  `yaml:"retention_ms"`
	RetentionBytes    int64  `yaml:"retention_bytes"`
	SegmentMs         int64  `yaml:"segment_ms"`
	CleanupPolicy     string `yaml:"cleanup_policy"`
	CompressionType   string `yaml:"compression_type"`
	MaxMessageBytes   int    `yaml:"max_message_bytes"`
}

type KafkaProducerSection struct {
	Acks            string `yaml:"acks"`
	CompressionType string `yaml:"compression_type"`
	LingerMs        int    `yaml:"linger_ms"`
	BatchSize       int    `yaml:"batch_size"`
	BufferMemory    int    `yaml:"buffer_memory"`
	// Retries, DeliveryTimeoutMs, EnableIdempotence, MaxInFlightRequests —
	// разбираются, но НЕ применяются (§118.10): segmentio/kafka-go не умеет
	// идемпотентный producer и сам повторяет батч до 10 раз. Поля оставлены,
	// чтобы существующие config.yml продолжали разбираться без ошибок.
	Retries             int  `yaml:"retries"`
	DeliveryTimeoutMs   int  `yaml:"delivery_timeout_ms"`
	EnableIdempotence   bool `yaml:"enable_idempotence"`
	MaxInFlightRequests int  `yaml:"max_in_flight_requests"`
	RequestTimeoutMs    int  `yaml:"request_timeout_ms"`
}

type KafkaConsumerSection struct {
	AutoOffsetReset        string `yaml:"auto_offset_reset"`
	EnableAutoCommit       bool   `yaml:"enable_auto_commit"`
	FetchMinBytes          int    `yaml:"fetch_min_bytes"`
	FetchMaxBytes          int    `yaml:"fetch_max_bytes"`
	MaxPartitionFetchBytes int    `yaml:"max_partition_fetch_bytes"`
	SessionTimeoutMs       int    `yaml:"session_timeout_ms"`
	HeartbeatIntervalMs    int    `yaml:"heartbeat_interval_ms"`
	MaxPollRecords         int    `yaml:"max_poll_records"`
	MaxPollIntervalMs      int    `yaml:"max_poll_interval_ms"`
	IsolationLevel         string `yaml:"isolation_level"`
	Instances              int    `yaml:"instances"`
	// StallAfterSec — §113.6: порог сторожа зависшего reader'а Sender'а. Ключа
	// нет → 120 (defaults), 0 — сторож выключен. Указатель: иначе «ключа нет» и
	// «выключить» не различить.
	StallAfterSec *int `yaml:"stall_after_sec"`
}

// StallAfter — порог сторожа зависшего reader'а (§113.6); 0 — выключен.
func (k KafkaConsumerSection) StallAfter() time.Duration {
	if k.StallAfterSec == nil {
		return 0
	}
	return time.Duration(max(*k.StallAfterSec, 0)) * time.Second
}

type ReceiverSection struct {
	HTTPAddr       string `yaml:"http_addr"`
	ReadTimeoutMs  int    `yaml:"read_timeout_ms"`
	WriteTimeoutMs int    `yaml:"write_timeout_ms"`
	IdleTimeoutSec int    `yaml:"idle_timeout_sec"`
	MaxBodyBytes   int    `yaml:"max_body_bytes"`
	// MaxAsyncBodyBytes — лимит тела для АСИНХРОННОГО приёма
	// (/requestAsync, /callback и sync-запрос к paused-узлу, §3.6). Отдельный
	// от MaxBodyBytes, потому что путь другой: тело едет в Kafka-конверте в
	// base64 (+33%), и потолок здесь задаёт брокер, а не память Receiver'а.
	// Sync такого ограничения не имеет — его тело идёт напрямую по gRPC.
	// 0 → дефолт min(32 МиБ, MaxBodyBytes): у конфигов без этого ключа
	// поведение остаётся прежним (один лимит на оба пути).
	MaxAsyncBodyBytes int `yaml:"max_async_body_bytes"`
	MaxHeaderBytes    int `yaml:"max_header_bytes"`
	RateLimitPerNode  int `yaml:"rate_limit_per_node"`
	// MaxHops — лимит переходов запроса через шину (§32). Служебный заголовок
	// X-Nexus-Hops инкрементится на каждом проходе; при достижении лимита
	// запрос отклоняется (508 Loop Detected). 0 → дефолт 5; < 0 → защита выключена.
	MaxHops int `yaml:"max_hops"`
	// TrustedProxies — CIDR/IP, от которых принимается X-Forwarded-For
	// (Phase AUD.5): иначе любой клиент подделывает IP в логах/аудите.
	// Пустой список → дефолт: loopback + приватные сети (RFC1918/ULA) —
	// покрывает docker-compose (Web-proxy → Receiver). ["*"] не поддерживается.
	TrustedProxies []string                 `yaml:"trusted_proxies"`
	SenderGRPC     ReceiverSenderGRPCConfig `yaml:"sender_grpc"`
	SwaggerEnabled bool                     `yaml:"swagger_enabled"`
	L2Cache        ReceiverL2CacheConfig    `yaml:"l2_cache"`
	Puller         ReceiverPullerConfig     `yaml:"puller"`
	// RejectLog — журнал отказов на входе (§94).
	RejectLog ReceiverRejectLogConfig `yaml:"reject_log"`
}

// ReceiverRejectLogConfig — параметры сбора журнала отказов (§94.4).
//
// Здесь только ТЕМП и ПРЕДЕЛЫ буфера: включение сбора и срок хранения задаёт
// оператор в интерфейсе (§94.5), а не файл конфигурации — иначе одну и ту же
// вещь пришлось бы согласовывать в двух местах.
type ReceiverRejectLogConfig struct {
	// Disabled — аварийный выключатель сбора на уровне процесса. Обычный путь
	// выключения — срок хранения 0 в настройках; этот флаг нужен, когда
	// интерфейс недоступен (например, PostgreSQL перегружен и надо снять с
	// него запись немедленно).
	Disabled bool `yaml:"disabled"`
	// FlushIntervalSec — период сброса накопленного в PostgreSQL (default 10).
	FlushIntervalSec int `yaml:"flush_interval_sec"`
	// QueueSize — глубина очереди между обработчиком и агрегатором
	// (default 4096). Переполнение = дроп со счётчиком, а не задержка ответа.
	QueueSize int `yaml:"queue_size"`
	// MaxGroups — сколько разных групп держится в памяти между сбросами
	// (default 2000). Защита от сканера по случайным путям.
	MaxGroups int `yaml:"max_groups"`
}

// ReceiverPullerConfig — параметры Puller-воркеров RabbitMQAsync (§27.2).
// По умолчанию компонент включён (узлов RabbitMQAsync может не быть — тогда
// reconcile ничего не поднимает). Disabled=true полностью выключает поллинг.
// ReconcileSec — период сверки списка узлов с запущенными воркерами.
type ReceiverPullerConfig struct {
	Disabled     bool `yaml:"disabled"`
	ReconcileSec int  `yaml:"reconcile_sec"`
}

// ReceiverL2CacheConfig — параметры in-memory LRU L2-кеша поверх Redis+PG
// для конфига узлов (§9.2). При Enabled=false слой не подключается и
// чтение идёт напрямую через Redis/PG.
type ReceiverL2CacheConfig struct {
	Enabled    bool `yaml:"enabled"`
	Size       int  `yaml:"size"`
	TTLMs      int  `yaml:"ttl_ms"`
	StaleTTLMs int  `yaml:"stale_ttl_ms"`
}

type ReceiverSenderGRPCConfig struct {
	Addr     string `yaml:"addr"`
	PoolSize int    `yaml:"pool_size"`
	// TimeoutMs — НЕ ПРИМЕНЯЕТСЯ (мёртвый параметр, оставлен ради совместимости
	// формата конфига). `grpcsender.New/Send` дедлайн вызову не ставит: RPC
	// наследует контекст входящего HTTP-запроса, а реальный потолок задаёт
	// per-node `timeout_ms` внутри Sender'а. Менять значение бесполезно —
	// боевые обрывы им не лечатся и не вызываются (§4.39 IMPLEMENTATION.md).
	TimeoutMs           int `yaml:"timeout_ms"`
	KeepaliveTimeSec    int `yaml:"keepalive_time_sec"`
	KeepaliveTimeoutSec int `yaml:"keepalive_timeout_sec"`
	// MaxMessageBytes — лимит размера одного gRPC-сообщения для КЛИЕНТА Receiver→
	// Sender, оба направления (запрос с телом запроса и ответ с телом ответа).
	// Дефолт gRPC — 4 МиБ, чего мало для больших тел (ответ апстрима на десятки
	// МБ → ResourceExhausted). Должен быть ≥ `receiver.max_body_bytes` и
	// согласован с `sender.grpc_max_message_bytes`. 0 → дефолт 64 МиБ.
	MaxMessageBytes int `yaml:"max_message_bytes"`
	// ReadyWaitMs — §109.3: сколько вызов ждёт готовности транспорта к Sender'у,
	// если готового соединения в пуле нет (Sender перезапускается). RPC до
	// готовности не отправляется, поэтому дублей у получателя ожидание не
	// создаёт. 0 → дефолт 30000; <0 — ожидание выключено (прежний fail-fast).
	ReadyWaitMs int `yaml:"ready_wait_ms"`
}

type SenderSection struct {
	GRPCAddr                 string `yaml:"grpc_addr"`
	AdminHTTPAddr            string `yaml:"admin_http_addr"`
	GRPCMaxConcurrentStreams uint32 `yaml:"grpc_max_concurrent_streams"`
	// GRPCMaxMessageBytes — лимит размера одного gRPC-сообщения для СЕРВЕРА Sender,
	// оба направления (recv тела запроса от Receiver, send тела ответа обратно).
	// Дефолт gRPC recv — 4 МиБ, чего мало для больших тел. Должен совпадать с
	// `receiver.sender_grpc.max_message_bytes`. 0 → дефолт 64 МиБ.
	GRPCMaxMessageBytes int                     `yaml:"grpc_max_message_bytes"`
	HTTPClient          SenderHTTPClientConfig  `yaml:"http_client"`
	Workers             int                     `yaml:"workers"`
	Reprocessor         SenderReprocessorConfig `yaml:"reprocessor"`
	// PausedSweep — consumer delay-топика paused-узлов (§3.6).
	PausedSweep SenderPausedSweepConfig `yaml:"paused_sweep"`
	// RDNS — reverse-DNS резолв client_host для логов (§67).
	RDNS SenderRDNSConfig `yaml:"rdns"`
	// NodeDownThreshold — сколько «тяжёлых» отказов ПОДРЯД переводят узел в
	// статус down (§52-доп). Тяжёлый отказ — транспортная ошибка или 5xx;
	// ответ 4xx счётчик не трогает (это ответ приёмника, а не его отказ), а
	// любой успех обнуляет.
	//
	// Зачем порог: статус пишется по каждому вызову, и раньше первая же 500
	// красила узел в down. На потоке это давало ложную картину — бейдж срывался
	// от одиночной ошибки среди сотен успешных, причём выигрывал тот вызов,
	// который ЗАВЕРШИЛСЯ последним, а не начался (медленная 500 перебивала
	// быстрые 200 из той же секунды).
	//
	// 0 → дефолт 10. Значение 1 возвращает прежнее поведение «любая ошибка =
	// down». Работает только с Redis: счётчик хранится там же, где статус.
	NodeDownThreshold int `yaml:"node_down_threshold"`
	// CircuitBreaker — политика защиты узла (§81.3). Раньше порог и пауза были
	// литералами в коде.
	CircuitBreaker SenderCircuitBreakerConfig `yaml:"circuit_breaker"`
	// GRPCKeepalive — что gRPC-сервер Sender'а считает допустимым темпом
	// keepalive-ping'ов от клиентов (§82.1).
	GRPCKeepalive SenderGRPCKeepaliveConfig `yaml:"grpc_keepalive"`
}

// SenderGRPCKeepaliveConfig — enforcement-политика keepalive на gRPC-сервере
// Sender'а (§82.1).
//
// Зачем это вообще есть. Без объявленной политики grpc-go применяет дефолт
// `EnforcementPolicy.MinTime = 5 минут`, а клиенты Receiver'а и Web пингуют
// каждые `keepalive_time_sec` (30 с). Каждый такой ping сервер засчитывает
// нарушением, и на третьем шлёт `GOAWAY ENHANCE_YOUR_CALM / "too_many_pings"`,
// **закрывая всё соединение целиком** — вместе с идущими по нему вызовами.
// В unary-RPC сервер до самого ответа ничего не пишет, поэтому счётчик
// нарушений во время долгого вызова растёт беспрепятственно: замеренный потолок
// sync-запроса — от ~30 до 121 секунды (плавает, потому что ping-таймер
// привязан к соединению пула, а не к запросу), и `timeout_ms` узла на него не
// влияет никак.
//
// Поднимать вместо этого `keepalive_time_sec` бесполезно: потолок равен
// `4 × keepalive_time_sec`, то есть просто отодвинется, а обнаружение мёртвых
// соединений станет медленнее.
type SenderGRPCKeepaliveConfig struct {
	// EnforcementMinTimeSec — минимальный интервал между ping'ами клиента,
	// который сервер считает допустимым (default 5). Обязан быть НЕ БОЛЬШЕ
	// `receiver.sender_grpc.keepalive_time_sec` и `web.sender_grpc.keepalive_time_sec`,
	// иначе штатные ping'и клиентов снова станут нарушением; проверяется в
	// Validate.
	EnforcementMinTimeSec int `yaml:"enforcement_min_time_sec"`
	// DenyPingWithoutStream — запрещать ping по соединению без активных стримов
	// (default false → разрешено).
	//
	// Флаг инвертирован намеренно: нужное значение — «разрешать», а yaml не
	// отличает «не задано» от `false`, поэтому дефолт `true` было бы не выразить
	// без указателя (тот же приём, что у `Disabled` в RDNS и PausedSweep).
	// Запрет здесь опасен: простаивающее соединение начнёт копить нарушения
	// «в кредит» (порог для беспоточных ping'ов — 2 часа), и первый же долгий
	// запрос получит GOAWAY почти сразу. Включать только осознанно.
	DenyPingWithoutStream bool `yaml:"deny_ping_without_stream"`
}

// SenderCircuitBreakerConfig — глобальная политика circuit breaker'а (§81.3).
//
// Действует на все узлы, у которых не задано собственное значение
// (nodes.circuit_breaker_threshold / circuit_breaker_cooldown_sec). Отказом
// считается 5xx, истёкший timeout_ms узла или отказ транспорта; уход
// вызывающей стороны не считается ничем (§81.2). Флагами узла можно исключить
// таймаут ответа (§107.3) и ответ ровно 500 (§119.4).
type SenderCircuitBreakerConfig struct {
	// Threshold — сколько отказов подряд открывают breaker (default 5).
	Threshold int `yaml:"threshold"`
	// CooldownSec — пауза до половинчато-открытой пробы (default 30).
	CooldownSec int `yaml:"cooldown_sec"`
}

// SenderRDNSConfig — параметры reverse-DNS резолва PTR-имени клиента (§67):
// колонка client_host в CH-логах. Резолв полностью асинхронный (путь запроса
// никогда не ждёт DNS), кеш IP→hostname — Redis (общий для реплик, переживает
// рестарты) + L1 в памяти. По умолчанию включён (Disabled=false): фича
// fail-open и не влияет на латентность доставки.
type SenderRDNSConfig struct {
	Disabled       bool `yaml:"disabled"`         // §67: выключатель (default false → включён)
	TimeoutMs      int  `yaml:"timeout_ms"`       // §67: таймаут одного PTR-lookup (default 2000)
	CacheTTLSec    int  `yaml:"cache_ttl_sec"`    // §67: TTL позитивного кеша (default 3600)
	NegativeTTLSec int  `yaml:"negative_ttl_sec"` // §67: TTL негативного кеша — IP без PTR (default 600)
	// NetBIOS — второй этап резолва для IPv4-хостов без PTR (§106.2). Секция
	// общая для Sender'а и Receiver'а (журнал отказов §94) и не перечитывается
	// на лету: после правки нужен рестарт обоих сервисов.
	NetBIOS SenderRDNSNetBIOSConfig `yaml:"netbios"`
}

// SenderRDNSNetBIOSConfig — NetBIOS Node Status по UDP/137 (§106.2, §106.5).
// Этап opt-in: без открытого UDP/137 от контейнеров до клиентских подсетей
// каждый новый IP без PTR стоил бы таймаута, поэтому включается осознанно.
type SenderRDNSNetBIOSConfig struct {
	Enabled   bool   `yaml:"enabled"`    // §106.5: включить этап (default false)
	Port      int    `yaml:"port"`       // §106.5: UDP-порт NetBIOS Name Service (default 137)
	TimeoutMs int    `yaml:"timeout_ms"` // §106.5: таймаут одного запроса (default 1000)
	Suffix    string `yaml:"suffix"`     // §106.5: DNS-суффикс к короткому имени; "" — имя как есть
}

// SenderPausedSweepConfig — параметры sweeper'а delay-топика nexus.async.paused
// (§3.6). Sweeper делает периодические проходы: сообщение узла, всё ещё стоящего
// на паузе, переносится в ХВОСТ топика и коммитится, поэтому партиция никогда не
// блокируется бэклогом одного узла.
//
// Пауза именно МЕЖДУ проходами, а не после каждого сообщения: усыпив горутину
// партиции, мы вернули бы head-of-line blocking внутрь delay-топика (узел,
// снявший паузу, ждал бы бэклог долго-paused соседа). IntervalSec задаёт и
// максимальную задержку доставки после снятия паузы, и темп циркуляции.
//
// §113.3: тик interval_sec — это момент РЕШЕНИЯ, а не проход. Проход идёт, только
// когда судьба сообщений могла измениться (узлы, отмена, старт) — иначе очередь
// узла на паузе переписывалась бы каждые 30 с (бой 06.10.2026: 17 ГБ за 4 дня).
type SenderPausedSweepConfig struct {
	Disabled    bool `yaml:"disabled"`     // выключатель (default false → включён)
	IntervalSec int  `yaml:"interval_sec"` // период тика планировщика (default 30с)
	MaxScan     int  `yaml:"max_scan"`     // cap сообщений за проход (default 1000)
	// BackstopSec — страховочный раунд без события (§113.3, default 21600 = 6 ч).
	// Эффективно min(значение, retention топика / 4): сообщение на паузе
	// переписывается не реже раза в backstop и не должно протухнуть по retention.
	BackstopSec int `yaml:"backstop_sec"`
	// Continuous — аварийный выключатель планировщика (§113.3): проход на каждом
	// тике, как до §113. Без отката кода, если раунды по событию подведут.
	Continuous bool `yaml:"continuous"`
}

// SenderReprocessorConfig — глобальные параметры авто-репроцессора DLQ (§36).
// Sweeper живёт только в Sender (читает nexus.async.dlq отдельной группой).
// По умолчанию включён (Disabled=false, как у ReceiverPullerConfig) — узлов с
// неудачными доставками может не быть, тогда проход — почти no-op.
type SenderReprocessorConfig struct {
	Disabled    bool `yaml:"disabled"`     // §36: выключатель sweeper'а (default false → включён)
	IntervalSec int  `yaml:"interval_sec"` // §36: период прохода (default 60с — раз в минуту)
	MaxScan     int  `yaml:"max_scan"`     // §36: cap сообщений за проход (default 1000)
}

type SenderHTTPClientConfig struct {
	TimeoutMs             int `yaml:"timeout_ms"`
	MaxIdleConns          int `yaml:"max_idle_conns"`
	MaxIdleConnsPerHost   int `yaml:"max_idle_conns_per_host"`
	IdleConnTimeoutSec    int `yaml:"idle_conn_timeout_sec"`
	DialTimeoutMs         int `yaml:"dial_timeout_ms"`
	TLSHandshakeTimeoutMs int `yaml:"tls_handshake_timeout_ms"`
}

type WebSection struct {
	HTTPAddr string `yaml:"http_addr"`
	// IdleTimeoutSec — сколько держать простаивающее keep-alive соединение.
	// ЕДИНСТВЕННЫЙ таймаут HTTP-сервера Web: ReadTimeout/WriteTimeout здесь
	// намеренно не задаются (см. комментарий в web/app.go — SSE live-tail и
	// проксирование sync-запросов с таймаутом узла до 600 с). Без него
	// брошенные клиентами соединения жили бы до перезапуска процесса.
	IdleTimeoutSec               int    `yaml:"idle_timeout_sec"`
	SessionCookieName            string `yaml:"session_cookie_name"`
	SessionCookieSecure          bool   `yaml:"session_cookie_secure"`
	SessionCookieSamesite        string `yaml:"session_cookie_samesite"`
	AuditRetentionDays           int    `yaml:"audit_retention_days"`
	ReplayRateLimitPerUserPerMin int    `yaml:"replay_rate_limit_per_user_per_min"`
	// ReplayPeriodRateLimitPerUserPerMin — §85.9: лимит БАТЧЕЙ массового повтора
	// из логов за период. Отдельный счёт от одиночного replay: цикл батчей
	// крутит клиент, и общий лимит 10/мин остановил бы прогон после десятого.
	ReplayPeriodRateLimitPerUserPerMin int `yaml:"replay_period_rate_limit_per_user_per_min"`
	// MetricsExactChartMaxRecords — §79.5.1: до скольких записей в окне график
	// узла строится точной формой («столбец = записи по интервалу прихода,
	// статус итоговый»). Точная форма сворачивает строки в записи по всему окну
	// и держит строку на каждую запись, а приблизительный режим уникальных тут
	// не помогает. Сверх порога график считается по прогонам и помечается
	// chart_unit=attempts. 0 → значение по умолчанию (2 000 000).
	MetricsExactChartMaxRecords uint64 `yaml:"metrics_exact_chart_max_records"`
	NodesSoftLimit              int    `yaml:"nodes_soft_limit"`
	NodesHardLimit              int    `yaml:"nodes_hard_limit"`
	// NodeDefaultMaxBodySize — §64: значение «Макс. размер тела», которое форма
	// подставляет при СОЗДАНИИ узла (лимит там сразу включён). Влияет только на
	// новые узлы через UI; уже сохранённые и созданные по API не трогает.
	NodeDefaultMaxBodySize  int `yaml:"node_default_max_body_size"`
	APITokenRateLimitPerMin int `yaml:"api_token_rate_limit_per_min"`
	RMQTestRateLimitPerMin  int `yaml:"rmq_test_rate_limit_per_min"` // §27.8: лимит POST /api/nodes/test-rmq на пользователя
	// InstanceProbeTimeoutMs — §73: таймаут КАЖДОГО из двух запросов пробы
	// соседнего инстанса (GET /api/version и GET /ready). Держать небольшим:
	// вкладка «Инстансы» опрашивает весь реестр при открытии, и мёртвый сосед
	// не должен задерживать отрисовку.
	InstanceProbeTimeoutMs int `yaml:"instance_probe_timeout_ms"`
	// InstanceProbeRateLimitPerMin — §73: лимит проверок инстансов на
	// пользователя в минуту (POST /api/instances/{check,probe,:id/check}).
	InstanceProbeRateLimitPerMin int `yaml:"instance_probe_rate_limit_per_min"`
	// LoginRateLimitPerMin — анти-брутфорс /api/auth/login (Phase AUD.4):
	// столько попыток в минуту на IP и отдельно на login. -1 = выключить.
	LoginRateLimitPerMin int `yaml:"login_rate_limit_per_min"`
	// PasswordResetRateLimitPerMin — §88.4.4: лимит запросов восстановления
	// пароля. Три независимых ключа с одним значением: на IP, на ВВЕДЁННУЮ
	// строку (независимо от существования пользователя — иначе сам лимит стал
	// бы способом узнать ответ) и на IP при подтверждении. -1 = выключить.
	//
	// В YAML, а не в настройках БД: это параметр развёртывания, и админ не
	// должен снимать собственную защиту от перебора кликом в интерфейсе.
	PasswordResetRateLimitPerMin int `yaml:"password_reset_rate_limit_per_min"`
	// TrustedProxies — CIDR/IP, от которых принимается X-Forwarded-For
	// (Phase AUD.5). Пустой список → дефолт: loopback + приватные сети.
	TrustedProxies []string `yaml:"trusted_proxies"`
	SwaggerEnabled bool     `yaml:"swagger_enabled"`
	// AllowVersionOverride — гейт ручного override версии (§34.3). Дефолт false
	// (прод-безопасно): только в dev/staging-конфиге ставится true, разрешая
	// admin'у задать app_settings.general.version_override. В проде версия всегда
	// из git (ldflags), а запись override отклоняется (403).
	AllowVersionOverride bool `yaml:"allow_version_override"`
	// DevMode — установка тестовая (стенд), а не боевая. Дефолт false, поэтому
	// ОТСУТСТВИЕ ключа в боевом config.yml даёт боевое поведение — это важно:
	// config.yml выкатывается вручную, и забытый ключ обязан ошибаться в
	// безопасную сторону.
	//
	// Сейчас влияет на одно: форма входа подставляет логин `admin` только на
	// стенде. Отдельный ключ, а не переиспользование AllowVersionOverride:
	// тот — РАЗРЕШЕНИЕ на конкретную настройку §34.3, а не маркер среды. Свяжи
	// с ним второе поведение — и выключенный на стенде override версии молча
	// уносит подсказку логина, а включённый на боевой установке возвращает имя
	// привилегированного аккаунта на страницу входа. Гейт, вся ценность
	// которого в прод-безопасности, обязан означать ровно одно.
	DevMode bool `yaml:"dev_mode"`
	// ReceiverURL — base URL Receiver Service (e.g. "http://receiver:8080").
	// Используется для replay-запросов (§7.4.1): Web отправляет реплай через
	// реальный pipeline Receiver, а не через bypass.
	ReceiverURL string `yaml:"receiver_url"`
	// SelfIngressHosts — список «своих» authority (host или host:port) для
	// self-reference валидации target_url узла (§32.2): запрет указывать в
	// target_url адрес собственного ingress шины. Пустой список → при старте
	// заполняется хостом из ReceiverURL; если и он пуст — проверка пропускается.
	SelfIngressHosts []string `yaml:"self_ingress_hosts"`
	// KafkaMonitorRateLimitPerMin — лимит запросов к /api/kafka/* на пользователя
	// (дашборд Kafka-мониторинга, §9 spec). Защита от dashboard-флуда при
	// автообновлении раз в 10с. 0 = без ограничений.
	KafkaMonitorRateLimitPerMin int `yaml:"kafka_monitor_rate_limit_per_min"`
	// KafkaAlerts — пороги жёлтый/красный для health-banner и KPI экрана
	// Kafka-мониторинга (§6 spec). Вычисляются на каждом /api/kafka/overview.
	KafkaAlerts KafkaAlertsSection `yaml:"kafka_alerts_thresholds"`
	// SenderGRPC — адрес Sender Service для dry-run в реальном режиме (§55):
	// тестовый вызов идёт тем же путём и клиентом, что боевой трафик. Пустой
	// Addr → реальный режим недоступен (шаг «Response» вернёт skipped), mock
	// работает как прежде — Web не обязан знать про Sender ради базового
	// сценария. Тип общий с receiver.sender_grpc.
	SenderGRPC ReceiverSenderGRPCConfig `yaml:"sender_grpc"`
	// LogsExport — выгрузка журнала узла в Excel (§115.6).
	LogsExport LogsExportSection `yaml:"logs_export"`
}

// LogsExportSection — потолки выгрузки журнала узла в Excel (§115.6). Ноль
// поля → дефолт (defaults.go). Меняется только конфигом, нужен рестарт Web.
type LogsExportSection struct {
	// MaxRows — записей в файле (≤ 1 048 575 — строк листа Excel без шапки).
	MaxRows int `yaml:"max_rows"`
	// MaxBytes — бюджет текста ячеек, байт UTF-8: на исчерпании выгрузка
	// останавливается со статусом «ограничена объёмом».
	MaxBytes int64 `yaml:"max_bytes"`
	// MaxBodyChars — символов тела в ячейке (≤ 32 767 — предел ячейки Excel).
	MaxBodyChars int `yaml:"max_body_chars"`
	// MaxConcurrent — одновременных выгрузок на реплику Web.
	MaxConcurrent int `yaml:"max_concurrent"`
	// RateLimitPerUserPerMin — запусков выгрузки на пользователя в минуту.
	RateLimitPerUserPerMin int `yaml:"rate_limit_per_user_per_min"`
	// QueryTimeoutSec — таймаут шага в ClickHouse: отбор ключей целиком (все
	// раунды) и каждый батч строк.
	QueryTimeoutSec int `yaml:"query_timeout_sec"`
}

// KafkaAlertsSection — пороги индикации (жёлтый/красный) для экрана
// Kafka-мониторинга (§6 spec). Все значения настраиваемы; дефолты — в
// defaults.go. Используются usecase'ом для расчёта severity health-banner и
// цветовой подсветки KPI; в сам Kafka/Prometheus не пишутся.
type KafkaAlertsSection struct {
	// LagWarning / LagCritical — текущий consumer lag (сообщений).
	LagWarning  int64 `yaml:"lag_warning"`
	LagCritical int64 `yaml:"lag_critical"`
	// LagGrowthCriticalPerSec — прирост lag/сек, держащийся 5 минут → критично.
	LagGrowthCriticalPerSec float64 `yaml:"lag_growth_critical_per_sec"`
	// ErrorRateWarning / ErrorRateCritical — доля ошибок (produced+consumed)
	// за период, в долях единицы (0.001 = 0.1%).
	ErrorRateWarning  float64 `yaml:"error_rate_warning"`
	ErrorRateCritical float64 `yaml:"error_rate_critical"`
	// ProduceLatencyP95WarningMs / CriticalMs — p95 produce latency, мс.
	ProduceLatencyP95WarningMs  float64 `yaml:"produce_latency_p95_warning_ms"`
	ProduceLatencyP95CriticalMs float64 `yaml:"produce_latency_p95_critical_ms"`
}
