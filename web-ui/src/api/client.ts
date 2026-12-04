import axios from "axios";

import { queryClient } from "../lib/queryClient";

// Глобальный axios-клиент: одноимённый origin (см. §17.1 — Web Service отдаёт
// и API, и SPA из одного бинаря), куки автоматически прикрепляются.
const axiosInstance = axios.create({
  withCredentials: true,
  timeout: 30_000,
  headers: { "Content-Type": "application/json" },
});

// На 401 редиректим на /login глобально (см. §17.6 ТЗ). Перед редиректом
// чистим react-query-кеш: следующий логин (возможно, другим пользователем
// или с другой текущей командой) не должен видеть прежние данные (Phase AUD.6).
axiosInstance.interceptors.response.use(
  (r) => r,
  (err) => {
    if (err?.response?.status === 401 && location.pathname !== "/login") {
      queryClient.clear();
      location.href = "/login";
    }
    return Promise.reject(err);
  },
);

// isNotFound — ошибка запроса означает 404. Узел/ресурс чужой команды (§18)
// неотличим от несуществующего by design (не утекает факт существования),
// поэтому UI разбирает именно 404.
export function isNotFound(error: unknown): boolean {
  return (error as { response?: { status?: number } })?.response?.status === 404;
}

// attachmentName — имя файла из Content-Disposition: attachment; filename="…".
export function attachmentName(header: unknown): string | undefined {
  if (typeof header !== "string") return undefined;
  const m = /filename="?([^";]+)"?/i.exec(header);
  return m?.[1];
}

// parseBlobError — с responseType "blob" axios и тело ошибки отдаёт blob'ом:
// разбираем его обратно в JSON, чтобы вызывающий читал response.data.error
// как у остальных запросов. Возвращает ту же ошибку для throw.
async function parseBlobError(e: unknown): Promise<unknown> {
  const res = (e as { response?: { data?: unknown } }).response;
  if (res?.data instanceof Blob) {
    try {
      res.data = JSON.parse(await res.data.text());
    } catch {
      // Не JSON (обрыв прокси, HTML-страница ошибки) — оставляем как есть,
      // вызывающий покажет общую ошибку.
    }
  }
  return e;
}

export const api = {
  // opts.signal — настоящая отмена HTTP-запроса (§77.3): react-query передаёт
  // AbortSignal в queryFn, и без проброса в axios отмена оставалась бы чисто
  // клиентской — ClickHouse продолжал бы молотить дорогой полнотекстовый
  // запрос. Разрыв соединения отменяет c.Request.Context() хендлера, и
  // clickhouse-go снимает запрос на сервере.
  async get<T>(
    url: string,
    params?: Record<string, unknown>,
    opts?: { signal?: AbortSignal },
  ): Promise<T> {
    const r = await axiosInstance.get<T>(url, { params, signal: opts?.signal });
    return r.data;
  },
  // opts.params — query-параметры POST-запроса. Нужны там, где фильтр приходит
  // теми же параметрами, что у соответствующего GET (§85: фильтр журнала
  // разбирает общий с ним logQueryFromContext), а в теле лежит только состояние
  // операции. opts.signal — настоящая отмена (кнопка «Остановить» цикла батчей).
  // opts.timeout — свой потолок вместо общих 30 с: восстановление §110 создаёт
  // сотни таблиц ClickHouse, и обрыв по таймауту клиента показал бы ошибку
  // там, где сервер ещё работает.
  async post<T>(
    url: string,
    body?: unknown,
    opts?: { params?: Record<string, unknown>; signal?: AbortSignal; timeout?: number },
  ): Promise<T> {
    const r = await axiosInstance.post<T>(url, body, {
      params: opts?.params,
      signal: opts?.signal,
      timeout: opts?.timeout,
    });
    return r.data;
  },
  // postBlob — POST с файлом в ответе (§110: выгрузка резервной копии).
  // Пароль уходит телом, поэтому обычная ссылка не годится. С responseType
  // "blob" axios и ошибку отдаёт blob'ом — разбираем её обратно в JSON, чтобы
  // вызывающий читал response.data.error/code как у остальных запросов.
  async postBlob(url: string, body?: unknown): Promise<{ blob: Blob; filename?: string }> {
    try {
      const r = await axiosInstance.post<Blob>(url, body, { responseType: "blob" });
      return { blob: r.data, filename: attachmentName(r.headers["content-disposition"]) };
    } catch (e) {
      throw await parseBlobError(e);
    }
  },
  // getBlob — GET с файлом в ответе (§115: выгрузка журнала в Excel). Файл
  // идёт потоком минутами, поэтому общий потолок 30 с снят (timeout: 0 —
  // без ограничения): каждый запрос в ClickHouse ограничен сервером, а
  // «Остановить» — opts.signal. onDownloadProgress — сколько байт уже пришло
  // (длины заранее нет: файл пишется по мере чтения журнала). opts.headers —
  // например Accept-Language: язык листов файла должен совпадать с языком
  // интерфейса, а не браузера.
  async getBlob(
    url: string,
    params?: Record<string, unknown>,
    opts?: {
      signal?: AbortSignal;
      headers?: Record<string, string>;
      onDownloadProgress?: (loaded: number) => void;
    },
  ): Promise<{ blob: Blob; filename?: string }> {
    const onProgress = opts?.onDownloadProgress;
    try {
      const r = await axiosInstance.get<Blob>(url, {
        params,
        signal: opts?.signal,
        headers: opts?.headers,
        responseType: "blob",
        timeout: 0,
        onDownloadProgress: onProgress ? (e) => onProgress(e.loaded) : undefined,
      });
      return { blob: r.data, filename: attachmentName(r.headers["content-disposition"]) };
    } catch (e) {
      throw await parseBlobError(e);
    }
  },
  async put<T>(url: string, body?: unknown): Promise<T> {
    const r = await axiosInstance.put<T>(url, body);
    return r.data;
  },
  async patch<T>(url: string, body?: unknown): Promise<T> {
    const r = await axiosInstance.patch<T>(url, body);
    return r.data;
  },
  async del(url: string): Promise<void> {
    await axiosInstance.delete(url);
  },
};

export type RootMethod = "request" | "requestAsync" | "RabbitMQAsync";
// §40: ANY — узел принимает любой метод (входящий) либо зеркалит входящий
// (исходящий). Сервер отдаёт его как есть, и без него тип врал бы.
export type HTTPMethod = "GET" | "POST" | "PUT" | "DELETE" | "ANY";

// §27: runtime-health Puller-воркера узла RabbitMQAsync (только для него).
export type RMQStatus = {
  degraded: boolean;
  reason?: string;
  connection_state: "down" | "connecting" | "up";
  queue_depth: number;
  consumer_count: number;
  attempts: number;
  since?: string;
};

export type Node = {
  id: string;
  // §18: команда-владелец узла (UUID). Имя резолвится по членствам
  // (GET /api/me/teams) — эндпоинт узла отдаёт только идентификатор.
  team_id: string;
  path: string;
  root_method: RootMethod;
  incoming_method?: HTTPMethod;
  outgoing_method?: HTTPMethod;
  url_mode: "static" | "from_request";
  target_url: string;
  // §39: path-passthrough — приклеивать хвост входящего пути к target URL.
  path_passthrough?: boolean;
  // §107.2: GET-подписка SSE получает 405 от Nexus (только request).
  sse_decline?: boolean;
  status: "enabled" | "disabled" | "paused";
  auth_type: string;
  // §41: динамическая авторизация (исходящая token/basic_from_request).
  auth_dynamic_source?: string;
  auth_dynamic_field?: string;
  auth_dynamic_strip_prefix?: string;
  // §41: динамическая авторизация на входе (источник+поле для token/basic).
  incoming_auth_dynamic_source?: string;
  incoming_auth_dynamic_field?: string;
  // §55.6: сами креды наружу не отдаются никогда — только признаки *_set.
  incoming_auth_type?: string;
  auth_credentials_set?: boolean;
  incoming_auth_credentials_set?: boolean;
  // Логин basic-кредов (часть до первого «:») — не секрет, в отличие от
  // пароля; отдаётся только при типе basic (prefill формы + просмотр узла).
  auth_login?: string;
  incoming_auth_login?: string;
  // §16: имя заголовка с HMAC-подписью (incoming_auth_type=webhook_signature).
  webhook_signature_header?: string;
  // Таймаут вызова target и ретраи — показываются в просмотре узла (ConfigTab).
  timeout_ms?: number;
  retry_count?: number;
  retry_backoff_ms?: number;
  clickhouse_table: string;
  clickhouse_template_id: string;
  // §64: таблицей логов управляет не Nexus (оператор или посторонний писатель).
  external_table: boolean;
  // §84.4: чем считается пустое «от» в произвольном периоде — старше этой
  // глубины записей физически нет, их удалил TTL.
  clickhouse_retention_days?: number;
  forward_headers: string[];
  log_request_body: boolean;
  log_response_body: boolean;
  log_headers: boolean;
  logging_enabled: boolean;
  max_body_size_enabled: boolean;
  max_body_size: number;
  // §36: авто-репроцессор DLQ — TTL повтора и минимальная задержка между повторами (сек).
  dlq_ttl_seconds?: number;
  dlq_retry_delay_seconds?: number;
  // §81.3: политика защиты узла. 0/отсутствие = «как в конфигурации сервиса».
  circuit_breaker_threshold?: number;
  circuit_breaker_cooldown_sec?: number;
  // §107.3: таймаут при установленном соединении не засчитывается защите.
  breaker_ignore_timeouts?: boolean;
  // §119.4: ответ получателя ровно 500 не засчитывается защите.
  breaker_ignore_internal_errors?: boolean;
  // §29: произвольный комментарий-описание узла.
  comment?: string;
  // §99: группа узла для группировки списка. Пусто/отсутствие = «без группы».
  group_id?: string;
  // §83: шаблон ответа приёма. null/отсутствие — шина отвечает как раньше.
  async_ack_spec?: AckSpec | null;
  // §27: RabbitMQAsync (пустые/нулевые для request/requestAsync).
  rmq_host?: string;
  rmq_port?: number;
  rmq_vhost?: string;
  rmq_user?: string;
  rmq_password_set?: boolean;
  rmq_queue?: string;
  rmq_use_tls?: boolean;
  pull_interval_sec?: number;
  pull_batch_size?: number;
  pull_prefetch?: number;
  rmq_status?: RMQStatus;
  created_at: string;
  updated_at: string;
  // §63: логин автора создания и последнего изменения узла. Пусто у узлов до
  // миграции 0026 (в UI показывается «—»).
  created_by?: string;
  updated_by?: string;
};

// §83: спека ответа приёма. status=0 — «как сейчас» (200, либо 202 у узла на
// паузе); допустимы только 2xx. Пустой content_type/on_error бэкенд заполняет
// дефолтами.
export type AckSpec = {
  version: number;
  status?: number;
  content_type: "application/json" | "text/plain";
  body: string;
  on_error: "default" | "error";
};

// §83: ответ POST /api/nodes/ack-preview. Провал подстановки приходит с
// HTTP 200 и ok=false — это результат проверки, а не ошибка запроса.
export type AckPreviewResult = {
  ok: boolean;
  status?: number;
  content_type?: string;
  body?: string;
  reason?: string;
  placeholder?: string;
  message?: string;
};

// §27: ответ POST /api/nodes/test-rmq.
export type RMQTestCheck = {
  ok: boolean;
  elapsed_ms: number;
  error?: string;
  message_count?: number;
  consumer_count?: number;
};
export type RMQTestResult = {
  ok: boolean;
  checks: { connect: RMQTestCheck; auth: RMQTestCheck; queue: RMQTestCheck };
};

// §23: каталог разрешённых хостов (см. /api/allowed-hosts/*).
export type HostKind = "exact" | "wildcard" | "regex";
export type HostAllowlistEntry = {
  id: string;
  pattern: string;
  kind: HostKind;
  description: string;
  usage_count: number;
  created_by: string;
  created_at: string;
  updated_at: string;
};

// §24: справочник заголовков (см. /api/headers).
export type HeaderCatalogEntry = {
  id: string;
  name: string;
  description: string;
  usage_count: number;
  created_by: string;
  created_at: string;
  updated_at: string;
};

// §99: справочник групп узлов (см. /api/node-groups). Справочник глобальный —
// не привязан к команде, поэтому его queryKey живёт в TEAM_INDEPENDENT_KEYS.
export type NodeGroup = {
  id: string;
  name: string;
  description: string;
  // Порядок вывода на экране «Узлы»: меньше — выше.
  sort_order: number;
  // Число узлов ВСЕЙ инсталляции в группе (включая чужие команды) — не путать
  // со счётчиком в заголовке секции на «Узлах», который считает видимые (§99.9).
  usage_count: number;
  created_by: string;
  updated_by: string;
  created_at: string;
  updated_at: string;
};

// §104: узел, использующий элемент справочника (строка диалога «узлы: N»).
export type CatalogNode = Pick<
  Node,
  "id" | "path" | "target_url" | "url_mode" | "root_method" | "status" | "team_id"
> & {
  team_slug: string;
  team_name: string;
};

// §104.3: GET /api/{node-groups|headers|allowed-hosts}/{id}/nodes.
// total — узлы всех команд (тот же предикат, что usage_count); visible — узлы
// команд пользователя, items — их первые 500; hidden — узлы чужих команд
// только числом.
export type CatalogNodesResp = {
  items: CatalogNode[];
  total: number;
  visible: number;
  hidden: number;
};

// §41: справочник полей запроса (см. /api/request-fields).
export type RequestFieldCatalogEntry = {
  id: string;
  name: string;
  description: string;
  usage_count: number;
  created_by: string;
  created_at: string;
  updated_at: string;
};

// §95: справочник маскирования логов узлов (см. /api/log-masks).
export type LogMaskEntry = {
  id: string;
  pattern: string;
  replacement: string;
  description: string;
  enabled: boolean;
  sort_order: number;
  created_by: string;
  updated_by: string;
  created_at: string;
  updated_at: string;
};

// §21: метрики панели (см. /api/metrics/*).
export type OverviewKPI = {
  incoming_24h: number;
  outgoing_24h: number;
  kafka_queue: number;
  errors_24h: number;
  error_rate: number;
  prometheus_available: boolean;
};
export type NodeThroughput = {
  // §86.7: строки сшиваются с узлами по node_id, а не по node (пути): путь
  // уникален лишь внутри команды, и в сквозном режиме два узла разных команд
  // могут иметь одинаковый. Поле может быть пустым у старого бэкенда.
  node_id?: string;
  node: string;
  in: number;
  out: number;
  errors: number;
  p95_ms: number;
  spark: number[];
  // Ошибки в тех же бакетах, что и spark (§52-доп): столбец спарклайна рисуется
  // двухцветным по доле ошибок. Пустой/отсутствующий ряд = разбивки нет
  // (старый бэкенд или Prometheus-fallback) — тогда столбец одноцветный.
  spark_err?: number[];
  // §41 (back-compat, = last_outcome != "ok"): UI использует last_outcome.
  last_error: boolean;
  // §52: исход последнего исходящего вызова узла — ok (2xx) / degraded
  // (ответил не-2xx <500) / down (транспортная ошибка или 5xx).
  last_outcome: "ok" | "degraded" | "down";
};
// §44.A: totals = СУММА строк items за выбранный период (CH, уникальные
// запросы). KPI шапки берёт incoming/outgoing/errors отсюда → шапка сходится
// с таблицей. error_rate = errors/incoming (0..1).
export type OverviewTotals = {
  incoming: number;
  outgoing: number;
  errors: number;
  error_rate: number;
};
export type NodesThroughputResp = {
  items: NodeThroughput[];
  totals: OverviewTotals;
  prometheus_available: boolean;
};
// §86.10: лёгкая строка среза — по ней строится порядок узлов и бейдж статуса
// ДО того, как доедут порционные метрики. Без p95 и спарклайна: срез приходит
// на ВСЕ узлы скоупа, и каждое лишнее поле умножается на их число.
export type NodeRank = {
  node_id: string;
  in: number;
  out: number;
  errors: number;
  last_outcome: "ok" | "degraded" | "down";
};
// §86.4: агрегат шапки отдельным запросом (GET /api/metrics/totals). Нужен
// сквозному режиму: там строки таблицы грузятся порционно, и шапка обязана
// считаться по всему скоупу, иначе её значение зависело бы от прокрутки.
// §86.10: тем же ответом едет срез nodes — он считается тем же проходом.
// Опционален: старый бэкенд поля не отдаёт, и рабочий стол обязан это пережить.
export type NodesTotalsResp = { totals: OverviewTotals; nodes?: NodeRank[] };
// §79.5: chart_unit — как посчитаны столбцы.
//   records  — запись в интервале своего прихода, «ошибка» по ИТОГОВОМУ статусу
//              (после успешного повтора красный сегмент исчезает сам);
//   attempts — деградация на больших окнах: запись в интервале своего прогона.
export type ChartUnit = "records" | "attempts";

export type LatencyPointResp = { ts: number; p50_ms: number; p95_ms: number; attempts: number };

export type NodeMetricsResp = {
  kpi: {
    total: number;
    delivered: number;
    errors: number;
    p95_ms: number;
    p99_ms: number;
    // §84.6: последняя активность В ОКНЕ и под текущими фильтрами (UnixMilli);
    // 0 = запросов не было. Опционально — старый бэкенд поля не отдаёт.
    last_seen_ms?: number;
  };
  series: { ts: number; count: number; errors: number }[];
  chart_available: boolean;
  range_ms: number;
  // §79.5: фактическая ширина столбца (может отличаться от запрошенного шага —
  // он согласуется с окном) и единица счёта столбцов.
  step_seconds?: number;
  chart_unit?: ChartUnit;
  // §84.5: ряд латентности по тем же интервалам. Оба поля опциональны —
  // совместимость в обе стороны: новый фронт со старым бэкендом их просто не
  // увидит, а не сломается.
  latency?: LatencyPointResp[];
  latency_available?: boolean;
  // §102: рейтинг подпутей (колонка method) за то же окно и под теми же
  // фильтрами. Приезжает только по флагу with_methods=1 — «Обзор» его не
  // просит. Все три поля опциональны: старый бэкенд их не отдаёт.
  //   methods           — до MethodsLimit строк, total DESC;
  //   methods_available — источник ответил (false = деградация карточки);
  //   methods_truncated — методов больше, чем влезло в лимит.
  methods?: MethodStatResp[];
  methods_available?: boolean;
  methods_truncated?: boolean;
};

// §102: строка рейтинга «Запросы по методам». Единица — ЗАПИСЬ (уникальный ID),
// как в kpi: именно поэтому Σ(total) сходится с kpi.total и строку «Остальные»
// можно вычесть на клиенте, не запрашивая отдельно.
export type MethodStatResp = { method: string; total: number; delivered: number };

// §19: шаблоны DDL для таблиц логов ClickHouse.
export type CHColumnOverride = { name: string; codec: string };
export type CHTemplateIndex = { name: string; expr: string; type: string; granularity: number };
export type CHTemplateSpec = {
  engine: string;
  partition_by: string;
  order_by: string[];
  column_overrides?: CHColumnOverride[];
  indexes?: CHTemplateIndex[];
  ttl_mode: "none" | "ttl_days";
};
export type CHTemplate = {
  id: string;
  name: string;
  description: string;
  spec: CHTemplateSpec;
  is_default: boolean;
  created_at: string;
  updated_at: string;
};

// §64: результат POST /api/ch-tables/verify — сверка структуры внешней таблицы
// логов с обязательной схемой. Лишние колонки допускаются, поэтому ok=false
// означает отсутствие таблицы либо непустые missing/mismatched.
export type CHColumnMismatch = { name: string; want: string; got: string };
export type CHTableVerifyResult = {
  ok: boolean;
  table: string;
  table_missing: boolean;
  missing: string[] | null;
  mismatched: CHColumnMismatch[] | null;
};

// Kafka monitoring (§4 spec, /api/kafka/*). Admin-only.
export type KafkaSeverity = "ok" | "warn" | "err";
export type KafkaOverview = {
  period: { from: string; to: string };
  summary: {
    produced_total: number;
    consumed_total: number;
    failed_produced: number;
    failed_consumed: number;
    // §113.7: current_lag — только основная группа (из брокера, при его
    // недоступности из Prometheus). paused_backlog — сообщения узлов на паузе
    // в nexus.async.paused: ждут по замыслу и в lag не входят.
    current_lag: number;
    in_flight_now: number;
    paused_backlog: number;
  };
  delta_vs_previous_period: { produced: number; consumed: number; has_delta: boolean };
  error_rate: number;
  broker_health: {
    brokers_total: number;
    brokers_online: number;
    under_replicated_partitions: number;
    offline_partitions: number;
  };
  health: { severity: KafkaSeverity; reason: string };
  prometheus_available: boolean;
  // §114.5: kafka_available — все чтения брокера удались (состояние брокеров,
  // lag основной группы и очереди паузы). paused_backlog_available=false —
  // очередь паузы настроена, но брокер не ответил: paused_backlog=0 там не
  // значит «пусто».
  kafka_available: boolean;
  paused_backlog_available: boolean;
  // §113.7: узлы на паузе (не больше 20, всего — paused_nodes_total). Заполнены
  // только при paused_backlog > 0 и paused_nodes_available: при false список не
  // прочитан, и утверждать «узлов на паузе нет» нельзя.
  lag_from_broker: boolean;
  paused_nodes: KafkaPausedNode[];
  paused_nodes_total: number;
  paused_nodes_available: boolean;
};
export type KafkaPausedNode = { id: string; team: string; path: string };
export type KafkaPoint = { t: number; v: number };
export type KafkaTimeseries = {
  step_seconds: number;
  series: Record<string, KafkaPoint[]>;
  prometheus_available: boolean;
};
// §113.7: role — роль группы Nexus; у посторонней группы её нет. Lag paused- и
// dlq-групп — сообщения, ждущие по замыслу, а не отставание обработки.
// §114.6: uncommitted_partitions — у посторонней группы партиций без
// сохранённой позиции; их lag в lag_total не входит.
export type KafkaGroupRole = "main" | "paused" | "dlq" | "retry";
export type KafkaTopicGroup = {
  group: string;
  lag_total: number;
  members: number;
  role?: KafkaGroupRole;
  uncommitted_partitions?: number;
};
export type KafkaTopic = {
  name: string;
  partitions: number;
  replication_factor: number;
  size_bytes: number;
  messages_estimate: number;
  retention_ms: number;
  consumer_groups: KafkaTopicGroup[];
  under_replicated: number;
  offline_partitions: number;
};
// sizes_available (§75): источник размеров (метрика kafka_log_log_size JMX-агента
// брокера) ответил. При false нули в size_bytes означают «источника нет», при
// true — «топик пуст».
// kafka_available=false (§114.5) — брокер не ответил: список не прочитан, а не пуст.
export type KafkaTopicsResp = {
  topics: KafkaTopic[];
  kafka_available: boolean;
  sizes_available: boolean;
};
export type KafkaByNode = {
  // §101.10: строка — пара (команда, путь); team — слог из метки ряда. Его нет у
  // заглушки <unresolved> (§94.8) и у рядов, собранных до разделения метрик по
  // командам, которые сервер не смог приписать узлу.
  //
  // §98.2: node_id отсутствует, если узла с этой парой нет (переименован, удалён,
  // перенесён), у строки нет команды или резолв недоступен — тогда строка
  // показывается текстом, а не ссылкой на журнал.
  top_producers: { node_path: string; team?: string; node_id?: string; produced: number; share: number }[];
  top_failures: { node_path: string; team?: string; node_id?: string; failed: number; rate: number }[];
  prometheus_available: boolean;
};
export type KafkaBrokerPing = { addr: string; elapsed_ms: number; ok: boolean; warn?: string };
export type KafkaTestResp = { ok: boolean; brokers: KafkaBrokerPing[]; kafka_available: boolean };
