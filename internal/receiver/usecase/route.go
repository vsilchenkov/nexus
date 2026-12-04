// Package usecase — бизнес-логика Receiver Service.
//
// RouteSyncUsecase — центральная функция /v1/request/*: лукап узла,
// проверка авторизации, резолв URL, сборка outgoing-заголовков,
// вызов Sender по gRPC, маппинг ответа.
package usecase

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"nexus/internal/domain"
	"nexus/internal/platform/logging"
	"nexus/internal/platform/rawquery"
	"nexus/internal/platform/sensitive"
	"nexus/internal/receiver/usecase/port"
	senderv1 "nexus/proto/sender/v1"
)

// SenderClient — интерфейс, который реализует grpcsender.Client.
// Объявлен здесь, чтобы usecase не зависел от конкретного adapter'а
// (см. §17.2 — accept interfaces, return structs).
type SenderClient interface {
	Send(ctx context.Context, req *senderv1.SendRequest) (*senderv1.SendResponse, error)
}

// RouteInput — параметры входящего sync-запроса.
type RouteInput struct {
	// TeamSlug — slug команды, под которую был адресован запрос. Из URL
	// /v1/request/<team_slug>/<path> (Phase 10.E.1). Пустая строка =
	// legacy URL без слога; NodeReader подставит DefaultTeamSlug.
	TeamSlug string
	NodePath string
	Method   string
	Header   http.Header
	// RawQuery — строка запроса клиента как пришла (URL.RawQuery, §119.2).
	// Единственный источник: получателю она уходит побайтно (ForwardQuery), а
	// разобранный вид для поиска значений даёт query().
	RawQuery string
	Body     []byte
	ClientIP string
	// RequireCallback включается для POST /v1/callback/{path} (§16 ТЗ).
	// RouteAsync отклоняет такой запрос, если у узла IncomingAuthType !=
	// webhook_signature — чтобы случайный клиент не пробрасывал произвольное
	// тело через callback-маршрут на узел с обычной авторизацией.
	RequireCallback bool
	// ExternalAsync — запрос пришёл во ВНЕШНИЙ async-эндпоинт
	// /api/v1/requestAsync/{path} (§82.3). Только по этому признаку RouteAsync
	// требует, чтобы root_method узла был requestAsync.
	//
	// Флаг существует, потому что RouteAsync зовут ещё двумя путями, и обоим
	// требование противопоказано: §3.6 (sync-запрос к paused-узлу уходит в
	// очередь — там root_method как раз request) и §16 (callback, у которого
	// свой гейт — обязательная HMAC-подпись).
	ExternalAsync bool
	// OnNodeResolved (§101.3) — наблюдатель резолва: usecase сообщает ему
	// найденный узел сразу после резолва — до проверок, способных отказать.
	// Handler ставит по нему метки метрик и узел журнала отказов (§117.3): из
	// адреса их брать нельзя (хвост passthrough-адреса несёт секреты, а слог в
	// legacy-адресе может оказаться частью пути). nil — не вызывается.
	OnNodeResolved func(ResolvedNode)
}

// ResolvedNode — что usecase сообщает наблюдателю резолва (§101.3, §117.3).
//
// Структура, а не позиционные строки: три параметра одного типа подряд легко
// перепутать местами, и компилятор этого не заметит.
type ResolvedNode struct {
	// TeamSlug — слог команды, в которой узел НАЙДЕН (в legacy-адресе может
	// отличаться от слога из URL).
	TeamSlug string
	// Path — путь узла, без хвоста passthrough-адреса.
	Path string
	// ID — идентификатор узла: по нему журнал отказов ведёт на узел (§117).
	ID string
}

// resolvedOf собирает ResolvedNode найденного узла.
func resolvedOf(teamSlug string, node *domain.Node) ResolvedNode {
	return ResolvedNode{TeamSlug: teamSlug, Path: node.Path, ID: node.ID}
}

// query — разобранный вид строки запроса клиента для поиска значений:
// входящая и исходящая динамическая авторизация, url_param_name.
func (in RouteInput) query() url.Values {
	return parseQuery(in.RawQuery)
}

// parseQuery — разобранный вид строки запроса. Ошибка разбора не важна: пары,
// которые не разобрать (с «;», с битым «%»), пропускаются — ровно так вёл себя
// прежний URL.Query(). Получателю они всё равно уходят как есть (ForwardQuery).
func parseQuery(raw string) url.Values {
	q, _ := url.ParseQuery(raw)
	return q
}

// notifyResolved зовёт наблюдатель резолва, если он задан.
func (in RouteInput) notifyResolved(teamSlug string, node *domain.Node) {
	if in.OnNodeResolved != nil {
		in.OnNodeResolved(resolvedOf(teamSlug, node))
	}
}

// RouteOutput — что Receiver вернёт клиенту.
type RouteOutput struct {
	StatusCode int
	Headers    map[string]string
	Body       []byte
}

// RouteUsecase — sync-роутер.
type RouteUsecase struct {
	nodes   port.NodeReader
	sender  SenderClient
	maxHops int
	logger  logging.Logger
}

// NewRouteUsecase создаёт sync-роутер. maxHops — лимит переходов запроса через
// шину (§32, X-Nexus-Hops); <= 0 выключает защиту от зацикливания.
func NewRouteUsecase(nodes port.NodeReader, sender SenderClient, maxHops int, logger logging.Logger) *RouteUsecase {
	return &RouteUsecase{nodes: nodes, sender: sender, maxHops: maxHops, logger: logger}
}

// Route — sync-обработка (POST /v1/request/{path}).
func (u *RouteUsecase) Route(ctx context.Context, in RouteInput) (*RouteOutput, error) {
	// §32: защита от зацикливания. Считаем переходы запроса через шину по
	// служебному заголовку X-Nexus-Hops; превышение лимита — петля.
	hop, loop := nextHop(in.Header, u.maxHops)
	if loop {
		return nil, domain.ErrLoopDetected
	}

	node, remainder, teamSlug, err := resolveNode(ctx, u.nodes, in.TeamSlug, in.NodePath)
	if err != nil {
		return nil, err
	}
	in.notifyResolved(teamSlug, node)
	// §51.9: маршрутизация невосстановима постфактум — на debug видно, какой
	// узел выбран и какой хвост пути уйдёт дальше.
	// Путь и хвост задал клиент: у passthrough-адреса в хвосте токен бота.
	u.logger.Debug("route: node resolved",
		u.logger.Str("team", in.TeamSlug),
		u.logger.Str("path", sensitive.MaskBotTokens(in.NodePath)),
		u.logger.Str("node", node.Path),
		u.logger.Str("node_team", teamSlug),
		u.logger.Str("node_id", node.ID),
		u.logger.Str("remainder", sensitive.MaskBotTokens(remainder)),
		u.logger.Str("status", string(node.Status)),
		u.logger.Int("hop", hop))

	if err := checkNodeAcceptsSync(node, in); err != nil {
		return nil, err
	}

	req, err := u.buildSendRequest(node, in, teamSlug, remainder, hop)
	if err != nil {
		return nil, err
	}
	return u.callSender(ctx, node, req)
}

// NodeRootMethod сообщает корневой метод узла, адресованного коротким URL
// §78.1 (`/api/v1/<team_slug>/<node_path>` — без сегмента request/requestAsync).
// Синхронность узла — свойство конфигурации, а не запроса, поэтому handler
// сначала спрашивает её здесь, а затем ведёт запрос в ту же ветку, что и
// legacy-URL.
//
// Отключённый узел неотличим от несуществующего (ErrNodeNotFound): факт
// существования наружу не раскрываем. Статус paused здесь НЕ обрабатывается —
// его разбирает выбранная ветка (§3.6: sync на paused → async).
//
// Резолв тот же и с тем же порядком интерпретаций, что у Route/RouteAsync,
// поэтому повторный вызов внутри выбранной ветки бьёт в L1/Redis-кеш узла.
//
// onResolved — наблюдатель резолва (см. RouteInput.OnNodeResolved), nil допустим.
// Зовётся и для выключенного узла: отказ по нему метится путём узла так же, как
// по legacy-адресу.
func (u *RouteUsecase) NodeRootMethod(ctx context.Context, teamSlug, nodePath string, onResolved func(ResolvedNode)) (domain.RootMethod, error) {
	node, _, foundIn, err := resolveNode(ctx, u.nodes, teamSlug, nodePath)
	if err != nil {
		return "", err
	}
	if onResolved != nil {
		onResolved(resolvedOf(foundIn, node))
	}
	if node.Status == domain.NodeStatusDisabled {
		// Наружу — «узла нет» (см. checkNodeAcceptsSync), но ошибка несёт
		// настоящую причину: журнал отказов §94 показывает оператору, что узел
		// существует и выключен, а не потерян.
		return "", domain.ErrNodeDisabled
	}
	u.logger.Debug("route: root method resolved for short url",
		u.logger.Str("team", teamSlug),
		u.logger.Str("path", sensitive.MaskBotTokens(nodePath)),
		u.logger.Str("node", node.Path),
		u.logger.Str("node_id", node.ID),
		u.logger.Str("root_method", string(node.RootMethod)),
		u.logger.Str("status", string(node.Status)))
	return node.RootMethod, nil
}

// checkNodeAcceptsSync — допуск запроса к узлу: статус, отказ от SSE-подписки,
// тип узла, входящий метод и входящая авторизация. Отдельно от сборки запроса:
// здесь только «пускать или нет», без единого побочного эффекта.
func checkNodeAcceptsSync(node *domain.Node, in RouteInput) error {
	if node.Status == domain.NodeStatusDisabled {
		// Клиенту отвечаем «узла нет» — факт существования выключенного узла
		// наружу не раскрываем. Отдельная ошибка нужна журналу §94: там видно
		// «узел выключен», иначе оператор ищет потерянный узел вместо того,
		// чтобы его включить.
		return domain.ErrNodeDisabled
	}

	// §107.2: подписка на поток событий у узла с отказом от SSE. Проверка стоит
	// ДО паузы — подписка не превращается в сообщение очереди, на котором потом
	// повис бы Sender, — и ДО метода и авторизации: 405 не зовёт получателя и
	// раскрывает не больше, чем 401 включённого узла. Цена — клиент без токена
	// получает 405, а не 401, и в журнал отказов не попадает (граница §107.2).
	if err := node.DeclineStream(in.Method, in.Header); err != nil {
		return err
	}

	switch node.Status {
	case domain.NodeStatusPaused:
		// §3.6: sync на paused-узел превращается в async — handler
		// переключается на RouteAsync и отвечает 202 + queued:true.
		return domain.ErrNodePaused
	}

	if node.RootMethod != domain.RootMethodRequest {
		return fmt.Errorf("%w: node is %s, not request", domain.ErrNodeNotFound, node.RootMethod)
	}

	// §3.2 (#5): узел принимает только сконфигурированный входящий метод.
	if !MethodMatches(in.Method, node.IncomingMethod) {
		return domain.ErrNodeMethodNotAllowed
	}

	return CheckIncomingAuth(node, in.Header, in.query(), in.Body)
}

// buildSendRequest собирает gRPC-запрос к Sender: исходящая авторизация,
// целевой URL с хвостом path-passthrough и query, forward-заголовки.
// teamSlug — слог команды, в которой узел найден (§101.4).
func (u *RouteUsecase) buildSendRequest(
	node *domain.Node,
	in RouteInput,
	teamSlug string,
	remainder string,
	hop int,
) (*senderv1.SendRequest, error) {
	// Динамическая авторизация: извлекаем и удаляем служебные значения
	// из headers/body ДО pickForwardHeaders, чтобы очищенные данные ушли
	// внешнему узлу (§3.5 «Исключение»). Query получателю чистит ForwardQuery
	// (§119.2), а разобранный вид здесь — только для поиска url_param_name.
	effHeader := in.Header
	effQuery := in.query()
	effBody := in.Body
	var authHeader string

	if node.AuthType.IsDynamic() {
		dyn, err := BuildDynamicOutgoingAuth(node, in.Header, effQuery, in.Body)
		if err != nil {
			return nil, err
		}
		authHeader = dyn.Header
		effHeader = dyn.Headers
		effQuery = dyn.Query
		effBody = dyn.Body
	} else {
		var err error
		authHeader, err = BuildOutgoingAuth(node)
		if err != nil {
			return nil, err
		}
	}

	targetURL, err := ResolveURL(node, effQuery)
	if err != nil {
		return nil, err
	}
	// §39: при path-passthrough приклеиваем хвост входящего пути к целевому URL.
	targetURL = AppendPathSuffix(targetURL, remainder)
	// §119.2: строка клиента уходит побайтно, без служебных параметров.
	fwdQuery := ForwardQuery(node, in.RawQuery)
	logForwardQuery(u.logger, "route", node, in.RawQuery, fwdQuery)
	finalURL := rawquery.AppendTo(targetURL, fwdQuery)

	headers := pickForwardHeaders(effHeader, node.ForwardHeaders)
	if ct := effHeader.Get("Content-Type"); ct != "" {
		headers["Content-Type"] = ct
	}
	// §32: служебный hop-счётчик в обход allowlist узла.
	if u.maxHops > 0 {
		headers[HeaderHops] = strconv.Itoa(hop)
	}

	return &senderv1.SendRequest{
		Id:                 uuid.NewString(),
		NodePath:           node.Path,
		NodeId:             node.ID,
		TeamSlug:           teamSlug, // §101.4: sync-путь узел в Sender не ищет — слог несёт запрос
		TargetUrl:          finalURL,
		Method:             EffectiveOutgoingMethod(node, in.Method),
		RequestPath:        remainder,
		Auth:               &senderv1.AuthConfig{AuthorizationHeader: authHeader},
		Headers:            headers,
		Body:               effBody,
		TimeoutMs:          node.TimeoutMs,
		RetryCount:         node.RetryCount,
		RetryBackoffMs:     node.RetryBackoffMs,
		ClickhouseTable:    node.ClickHouseTable,
		LogRequestBody:     node.LogRequestBody,
		LogResponseBody:    node.LogResponseBody,
		LogHeaders:         node.LogHeaders,
		ClientIp:           in.ClientIP,
		LoggingEnabled:     node.LoggingEnabled,
		MaxBodySizeEnabled: node.MaxBodySizeEnabled,
		MaxBodySize:        node.MaxBodySize,
		// §81.3: политика breaker'а узла (0 = глобальная из конфига Sender'а).
		// Sync-путь узел из БД не читает — политику несёт запрос.
		CircuitBreakerThreshold:   node.CircuitBreakerThreshold,
		CircuitBreakerCooldownSec: node.CircuitBreakerCooldownSec,
		BreakerIgnoreTimeouts:     node.BreakerIgnoreTimeouts,
		// §119.4: ответ 500 вне breaker'а — тоже политика узла в составе запроса.
		BreakerIgnoreInternalErrors: node.BreakerIgnoreInternalErrors,
	}, nil
}

// callSender выполняет вызов и превращает ответ Sender'а в ответ клиенту.
func (u *RouteUsecase) callSender(
	ctx context.Context,
	node *domain.Node,
	req *senderv1.SendRequest,
) (*RouteOutput, error) {
	// §51.9: параметры исходящего вызова (URL без query — там могут быть
	// токены; тело/заголовки не логируем).
	u.logger.Debug("route: forwarding to sender",
		u.logger.Str("id", req.GetId()),
		u.logger.Str("node", node.Path),
		u.logger.Str("method", req.GetMethod()),
		u.logger.Str("target", redactURLString(req.GetTargetUrl())),
		u.logger.Int("body_len", len(req.GetBody())),
		u.logger.Int("timeout_ms", int(node.TimeoutMs)),
		u.logger.Int("retry_count", int(node.RetryCount)))

	start := time.Now()
	resp, err := u.sender.Send(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("sender.Send: %w", err)
	}
	// §51.9: итог вызова — статус, попытки и длительности (внешняя + полная).
	u.logger.Debug("route: sender responded",
		u.logger.Str("id", req.GetId()),
		u.logger.Str("node", node.Path),
		u.logger.Int("status", int(resp.GetStatusCode())),
		u.logger.Int("attempts", int(resp.GetAttempts())),
		u.logger.Int("upstream_ms", int(resp.GetDurationMs())),
		u.logger.Int("total_ms", int(time.Since(start).Milliseconds())))

	out := &RouteOutput{
		StatusCode: int(resp.GetStatusCode()),
		Headers:    resp.GetHeaders(),
		Body:       resp.GetBody(),
	}
	if out.StatusCode == 0 {
		// Sender не получил ответ от внешнего узла (timeout, dns, conn refused).
		// 504 отдаём именно на таймаут: для клиента это повод повторить, а отказ
		// соединения — нет. Признак приходит от Sender'а полем timeout, а не
		// разбором текста ошибки (proto SendResponse.timeout).
		out.StatusCode = http.StatusBadGateway
		if resp.GetTimeout() {
			out.StatusCode = http.StatusGatewayTimeout
		}
		if out.Body == nil {
			out.Body = []byte(`{"error":"upstream unavailable"}`)
			// §119.5: тело JSON — и тип JSON; Handler берёт его из Headers.
			if out.Headers == nil {
				out.Headers = make(map[string]string, 1)
			}
			out.Headers["Content-Type"] = "application/json; charset=utf-8"
		}
	}
	return out, nil
}

// redactURLString отрезает query/fragment от URL для логов (§51.9): в query
// могут быть токены динамической авторизации. Невалидный URL — как есть без
// части после «?». Токен бота маскируется и в пути (§109.6): у passthrough-узла
// целевой URL — это target_url плюс хвост адреса клиента, а в хвосте Telegram
// Bot API передаёт токен (`/bot<id>:<secret>/getUpdates`).
func redactURLString(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		if before, _, ok := strings.Cut(raw, "?"); ok {
			return sensitive.MaskBotTokens(before)
		}
		return sensitive.MaskBotTokens(raw)
	}
	u.RawQuery = ""
	u.Fragment = ""
	return sensitive.MaskBotTokens(u.String())
}

// methodMatches сравнивает фактический HTTP-метод входящего запроса с
// сконфигурированным методом узла (§3.2, #5), без учёта регистра. Пустой
// want трактуется как POST (дефолт), чтобы узлы, созданные до миграции 0015 и
// переживший её L1/Redis-кеш без поля, не отклоняли трафик.
func MethodMatches(got string, want domain.HTTPMethod) bool {
	// §40: ANY — узел принимает запрос с любым входящим методом.
	if want == domain.HTTPMethodAny {
		return true
	}
	if want == "" {
		want = domain.HTTPMethodPOST
	}
	return strings.EqualFold(got, string(want))
}

// effectiveOutgoingMethod вычисляет HTTP-метод исходящего вызова получателя.
// §40: OutgoingMethod=ANY → зеркалит метод входящего запроса (incomingMethod);
// пустой incoming → POST. Иначе — сконфигурированный метод узла (пустой → POST,
// как трактует БД-дефолт и старое поведение).
func EffectiveOutgoingMethod(node *domain.Node, incomingMethod string) string {
	if node.OutgoingMethod == domain.HTTPMethodAny {
		if m := strings.ToUpper(strings.TrimSpace(incomingMethod)); m != "" {
			return m
		}
		return string(domain.HTTPMethodPOST)
	}
	if node.OutgoingMethod == "" {
		return string(domain.HTTPMethodPOST)
	}
	return string(node.OutgoingMethod)
}

// pickForwardHeaders собирает map по списку имён (case-insensitive).
func pickForwardHeaders(in http.Header, names []string) map[string]string {
	if len(names) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(names))
	for _, name := range names {
		v := in.Get(name)
		if v != "" {
			out[http.CanonicalHeaderKey(name)] = v
		}
	}
	return out
}
