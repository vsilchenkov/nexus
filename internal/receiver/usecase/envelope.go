package usecase

import (
	"net/http"
	"time"

	"nexus/internal/domain"
	"nexus/internal/platform/rawquery"
)

// Envelope — формат сообщения в nexus.async.
// Содержит всё, что нужно Sender-consumer'у для повторного выполнения
// запроса: фактический target URL (уже разрешённый), готовый заголовок
// Authorization (если был), отфильтрованные forward-headers, тело.
//
// Узел в момент обработки на стороне Sender может уже измениться (status,
// timeout и т.п.) — поэтому consumer перечитывает actual node-конфиг
// и применяет его поверх envelope. Resolved URL/Auth — фиксированный
// факт момента приёма, чтобы повторная отправка дала тот же эффект.
type Envelope struct {
	ID         string            `json:"id"`
	NodePath   string            `json:"node_path"`
	Method     string            `json:"method"`
	TargetURL  string            `json:"target_url"`
	AuthHeader string            `json:"auth_header,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       []byte            `json:"body,omitempty"`
	ClientIP   string            `json:"client_ip,omitempty"`
	ReceivedAt time.Time         `json:"received_at"`
	// RequestPath — §39: подпуть запроса (хвост path-passthrough), для колонки
	// `method` лог-таблицы. Пусто у обычных узлов. ВАЖНО: держать синхронным с
	// Sender-копией Envelope (internal/sender/usecase/async_envelope.go).
	RequestPath string `json:"request_path,omitempty"`

	// NodeID и Team — §101.4: какой узел принял сообщение. Sender ищет узел по
	// NodeID: путь уникален лишь внутри команды, а NodeUsecase.Move меняет
	// команду при том же id. Team — слог на момент приёма, для заголовков и
	// диагностики. Пусты у конвертов, записанных до §101 (см. §101.5).
	NodeID string `json:"node_id,omitempty"`
	Team   string `json:"team,omitempty"`

	// IngressMethod — §83.7: root_method узла В МОМЕНТ ПРИЁМА. По нему consumer
	// отличает сообщение, принятое как async, от сообщения sync-узла, которое
	// попало в очередь по §3.6 (узел был на паузе). Первое после перевода узла
	// в sync доставлять нельзя, второе — обязательно нужно, и без этого поля
	// они неразличимы. Пусто у сообщений, принятых до §83, и у pull-узлов §27
	// (Puller строит Envelope сам): и те и другие доставляются как раньше —
	// fail-open, выкат ничего не теряет.
	IngressMethod string `json:"ingress_method,omitempty"`

	// RMQ — служебный блок для узлов RabbitMQAsync (§27.3). nil для
	// request/requestAsync. Sender обрабатывает envelope одинаково; блок несёт
	// происхождение сообщения для трассировки/диагностики.
	RMQ *RMQMeta `json:"rmq,omitempty"`
}

// RMQMeta — происхождение сообщения из RabbitMQ (§27.3).
type RMQMeta struct {
	Exchange    string    `json:"exchange,omitempty"`
	RoutingKey  string    `json:"routing_key,omitempty"`
	DeliveryTag uint64    `json:"delivery_tag,omitempty"`
	MessageID   string    `json:"message_id,omitempty"`
	Timestamp   time.Time `json:"timestamp"`
}

// BuildEnvelope формирует Envelope из входящего запроса узла,
// уже прошедшего incoming-auth + resolveURL + dynamic-auth.
// teamSlug — слог команды, в которой узел найден (§101.4).
// rawQuery — строка запроса для получателя, уже без служебных параметров
// (ForwardQuery, §119.2): она приклеивается к targetURL побайтно.
func BuildEnvelope(
	id string,
	node *domain.Node,
	teamSlug string,
	method, targetURL, authHeader, clientIP, requestPath string,
	headers http.Header,
	rawQuery string,
	body []byte,
) *Envelope {
	finalURL := rawquery.AppendTo(targetURL, rawQuery)
	picked := pickForwardHeaders(headers, node.ForwardHeaders)
	if ct := headers.Get("Content-Type"); ct != "" {
		picked["Content-Type"] = ct
	}
	return &Envelope{
		ID:            id,
		NodePath:      node.Path,
		NodeID:        node.ID,
		Team:          teamSlug,
		Method:        method,
		TargetURL:     finalURL,
		AuthHeader:    authHeader,
		Headers:       picked,
		Body:          body,
		ClientIP:      clientIP,
		ReceivedAt:    time.Now().UTC(),
		RequestPath:   requestPath,
		IngressMethod: string(node.RootMethod),
	}
}
