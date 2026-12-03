package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nexus/internal/domain"
	"nexus/internal/platform/logging"
)

// Адреса из боевой жалобы MCP 03.12.2026 (§119.1) и из таблицы §119.2.
const (
	// specComplaintQuery — запрос с меткой из жалобы: 1С отвечала 500, потому
	// что шина отправляла «Code+eq+…» вместо «Code%20eq%20…».
	specComplaintQuery = "$filter=Code%20eq%20'NEXUS-TEST-20261203-184127'&$select=Code&$format=json"
	// specSubstringofQuery — отбор с кириллицей, запятой и пробелом (vika_dev5).
	specSubstringofQuery = "$filter=substringof('%D0%9C%D0%BE%D1%82%D0%B8%D0%B2%D0%B0%D1%86%D0%B8%D1%8F_%D0%A1%D0%9F'," +
		"%20%D0%98%D0%BC%D1%8F)&$format=json"
	// specLrnBase — target_url узла vika_lrn из жалобы.
	specLrnBase = "http://load.vz78.vozovoz.ru/vika_lrn"
	// specCatalogPath — хвост пути Catalog_Услуги так, как его кодирует шина.
	specCatalogPath = "/odata/standard.odata/Catalog_%D0%A3%D1%81%D0%BB%D1%83%D0%B3%D0%B8"
	// specGUIDPath — путь со скобками и апострофами: такой 1С принимает (бой, 200).
	specGUIDPath = "/odata/standard.odata/" +
		"Catalog_%D0%A0%D0%B5%D0%B9%D1%81%D1%8B%28guid%277333fb7f-ea5c-11f1-9030-9e69507ca4e5%27%29"
)

func TestForwardQuery(t *testing.T) {
	t.Parallel()

	static := &domain.Node{URLMode: domain.URLModeStatic}
	staticWithParam := &domain.Node{URLMode: domain.URLModeStatic, URLParamName: "url_base"}
	fromRequest := &domain.Node{URLMode: domain.URLModeFromRequest, URLParamName: "url_base"}
	dynQuery := &domain.Node{URLMode: domain.URLModeStatic, AuthType: domain.AuthTypeTokenFromRequest,
		AuthDynamicSource: domain.AuthDynSourceQuery, AuthDynamicField: "Bearer"}
	dynHeader := &domain.Node{URLMode: domain.URLModeStatic, AuthType: domain.AuthTypeTokenFromRequest,
		AuthDynamicSource: domain.AuthDynSourceHeader, AuthDynamicField: "Bearer"}
	incomingQuery := &domain.Node{URLMode: domain.URLModeStatic, IncomingAuthType: domain.IncomingAuthTypeToken,
		IncomingAuthDynamicSource: domain.IncomingAuthSourceQuery, IncomingAuthDynamicField: "access_token"}
	// Узел с умолчаниями: url_param_name=url_base и поле token заданы, но режимы
	// static и без динамической авторизации — оба параметра принадлежат клиенту.
	defaults := &domain.Node{}
	defaults.SetDefaults()

	tests := []struct {
		name string
		node *domain.Node
		raw  string
		want string
	}{
		{"запрос из жалобы — побайтно", static, specComplaintQuery, specComplaintQuery},
		{"substringof с кириллицей — побайтно", static, specSubstringofQuery, specSubstringofQuery},
		{"порядок параметров сохраняется", static, "b=2&a=1", "b=2&a=1"},
		{"?wsdl остаётся без «=»", static, "wsdl", "wsdl"},
		{"$expand с «;» не теряется", static, "$expand=X($select=a;$top=1)&$format=json",
			"$expand=X($select=a;$top=1)&$format=json"},
		{"плюс клиента остаётся плюсом", static, "a=1+2", "a=1+2"},
		{"кириллица без кодирования — как прежний Encode", static, "q=Москва",
			"q=%D0%9C%D0%BE%D1%81%D0%BA%D0%B2%D0%B0"},
		{"пробел и решётка кодируются", static, "a=b c#d", "a=b%20c%23d"},
		{"url_param_name вырезается при from_request", fromRequest,
			"url_base=https%3A%2F%2Fapi.partner.com%2Fhook&" + specComplaintQuery, specComplaintQuery},
		{"url_param_name при static — параметр клиента", staticWithParam, "url_base=x&a=1", "url_base=x&a=1"},
		{"поле динамической авторизации из query вырезается", dynQuery,
			"Bearer=Bearer%20eyJabc&" + specComplaintQuery, specComplaintQuery},
		{"поле динамической авторизации из заголовка — query не трогается", dynHeader,
			"Bearer=x&a=1", "Bearer=x&a=1"},
		{"входящая query-креда остаётся (§41.6)", incomingQuery, "access_token=s&a=1", "access_token=s&a=1"},
		{"__replay_of остаётся (§85.6)", static, "__replay_of=abc&a=1", "__replay_of=abc&a=1"},
		{"узел с умолчаниями: url_base и token — параметры клиента", defaults,
			"token=abc&url_base=x", "token=abc&url_base=x"},
		{"пустая строка", fromRequest, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ForwardQuery(tt.node, tt.raw))
		})
	}
}

// FuzzForwardQuery — разобранный вид строки для получателя совпадает с
// разобранным видом строки клиента без служебных параметров: поиск значений,
// шаблон ответа §83 и получатель видят одни и те же пары (§119.2).
func FuzzForwardQuery(f *testing.F) {
	f.Add(specComplaintQuery + "&url_base=x&Bearer=y")
	f.Add("url%5Fbase=x&Bearer=a;b&q=Москва&a=b c#d")
	f.Add("%zz=1&Bearer=2&&wsdl")
	node := &domain.Node{
		URLMode: domain.URLModeFromRequest, URLParamName: "url_base",
		AuthType: domain.AuthTypeTokenFromRequest, AuthDynamicSource: domain.AuthDynSourceQuery,
		AuthDynamicField: "Bearer",
	}
	f.Fuzz(func(t *testing.T, raw string) {
		want := parseQuery(raw)
		want.Del("url_base")
		want.Del("Bearer")
		assert.Equal(t, want, parseQuery(ForwardQuery(node, raw)))
	})
}

// specLrnNode — узел vika_lrn из жалобы: публикация 1С, хвост пути
// приклеивается к target_url (§39), методы любые. mut правит копию под строку
// таблицы.
func specLrnNode(root domain.RootMethod, mut func(*domain.Node)) *domain.Node {
	n := &domain.Node{
		Path: "vika_lrn", RootMethod: root,
		IncomingMethod: domain.HTTPMethodAny, OutgoingMethod: domain.HTTPMethodAny,
		URLMode: domain.URLModeStatic, TargetURL: specLrnBase, PathPassthrough: true,
		AuthType: domain.AuthTypeNone, IncomingAuthType: domain.IncomingAuthTypeNone,
		Status: domain.NodeStatusEnabled,
	}
	if mut != nil {
		mut(n)
	}
	return n
}

// specRouteCase — строка таблицы §119.2 на уровне маршрута: путь после слога
// команды (gin отдаёт его раскодированным), строка клиента и адрес, который
// уходит Sender'у.
type specRouteCase struct {
	name string
	mut  func(*domain.Node)
	path string
	raw  string
	want string
}

func specRouteCases() []specRouteCase {
	fromRequest := func(n *domain.Node) {
		n.URLMode, n.URLParamName, n.TargetURL, n.PathPassthrough = domain.URLModeFromRequest, "url_base", "", false
	}
	dynQuery := func(n *domain.Node) {
		n.AuthType, n.AuthDynamicSource, n.AuthDynamicField =
			domain.AuthTypeTokenFromRequest, domain.AuthDynSourceQuery, "Bearer"
	}
	ownQuery := func(n *domain.Node) {
		n.TargetURL, n.PathPassthrough = specLrnBase+"/odata/standard.odata/Catalog_X?$format=json", false
	}
	catalog := "vika_lrn/odata/standard.odata/Catalog_Услуги"
	return []specRouteCase{
		{"запрос из жалобы MCP", nil, catalog, specComplaintQuery,
			specLrnBase + specCatalogPath + "?" + specComplaintQuery},
		{"путь со скобками и апострофами",
			nil, "vika_lrn/odata/standard.odata/Catalog_Рейсы(guid'7333fb7f-ea5c-11f1-9030-9e69507ca4e5')",
			"$format=json", specLrnBase + specGUIDPath + "?$format=json"},
		{"substringof с кириллицей", nil, "vika_lrn/odata/standard.odata/Catalog_X", specSubstringofQuery,
			specLrnBase + "/odata/standard.odata/Catalog_X?" + specSubstringofQuery},
		{"порядок параметров сохраняется", nil, "vika_lrn/hs/api", "b=2&a=1", specLrnBase + "/hs/api?b=2&a=1"},
		{"?wsdl остаётся без «=»", nil, "vika_lrn/ws/Service.1cws", "wsdl", specLrnBase + "/ws/Service.1cws?wsdl"},
		{"$expand с «;» не теряется", nil, "vika_lrn/odata/standard.odata/Catalog_X",
			"$expand=X($select=a;$top=1)&$format=json",
			specLrnBase + "/odata/standard.odata/Catalog_X?$expand=X($select=a;$top=1)&$format=json"},
		{"плюс клиента остаётся плюсом", nil, "vika_lrn/hs/api", "a=1+2", specLrnBase + "/hs/api?a=1+2"},
		{"кириллица без кодирования", nil, "vika_lrn/hs/api", "q=Москва",
			specLrnBase + "/hs/api?q=%D0%9C%D0%BE%D1%81%D0%BA%D0%B2%D0%B0"},
		{"без строки запроса — без «?»", nil, catalog, "", specLrnBase + specCatalogPath},
		{"query target_url сохраняется побайтно", ownQuery, "vika_lrn", "$top=1",
			specLrnBase + "/odata/standard.odata/Catalog_X?$format=json&$top=1"},
		{"from_request: url_base вырезан, остальное побайтно", fromRequest, "vika_lrn",
			"url_base=http%3A%2F%2Fload.vz78.vozovoz.ru%2Fvika_lrn%2Fodata%2Fstandard.odata%2FCatalog_X&" +
				specComplaintQuery,
			specLrnBase + "/odata/standard.odata/Catalog_X?" + specComplaintQuery},
		{"динамическая авторизация из query вырезана, остальное побайтно", dynQuery, catalog,
			"Bearer=Bearer%20eyJabc&" + specComplaintQuery, specLrnBase + specCatalogPath + "?" + specComplaintQuery},
	}
}

// TestRoute_ForwardsClientQueryAsIs — §119.2 на sync-пути: строка клиента
// доходит до Sender'а побайтно. Красный на коде до §119: appendQuery
// пересобирал её url.Values.Encode() — «Code+eq+%27…%27», ключи по алфавиту,
// «wsdl=», без пары с «;».
func TestRoute_ForwardsClientQueryAsIs(t *testing.T) {
	t.Parallel()

	for _, tt := range specRouteCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sender := &capturingSender{}
			node := specLrnNode(domain.RootMethodRequest, tt.mut)
			reader := mapNodeReader{nodes: map[string]*domain.Node{"mcp/vika_lrn": node}}
			u := NewRouteUsecase(reader, sender, 5, logging.NewNoop())

			_, err := u.Route(context.Background(), RouteInput{
				TeamSlug: "mcp", NodePath: tt.path, Method: http.MethodGet, RawQuery: tt.raw,
			})

			require.NoError(t, err)
			require.NotNil(t, sender.last, "запрос обязан дойти до Sender'а")
			assert.Equal(t, tt.want, sender.last.GetTargetUrl())
		})
	}
}

// TestRouteAsync_ForwardsClientQueryAsIs — то же на async-пути: адрес в
// конверте Kafka несёт строку клиента побайтно (Sender берёт её из конверта
// как есть, resolveTargetURL).
func TestRouteAsync_ForwardsClientQueryAsIs(t *testing.T) {
	t.Parallel()

	for _, tt := range specRouteCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			producer := &capturingProducer{}
			node := specLrnNode(domain.RootMethodRequestAsync, tt.mut)
			reader := mapNodeReader{nodes: map[string]*domain.Node{"mcp/vika_lrn": node}}
			u := NewRouteAsyncUsecase(reader, producer, "nexus.async", 5, logging.NewNoop())

			_, err := u.RouteAsync(context.Background(), RouteInput{
				TeamSlug: "mcp", NodePath: tt.path, Method: http.MethodGet, RawQuery: tt.raw,
			})

			require.NoError(t, err)
			require.NotNil(t, producer.last, "конверт обязан уйти в Kafka")
			var env Envelope
			require.NoError(t, json.Unmarshal(producer.last, &env))
			assert.Equal(t, tt.want, env.TargetURL)
		})
	}
}

// TestRoute_DebugLogsAdjustedQuery — §51.9: когда строка для получателя
// отличается от строки клиента, Debug это фиксирует — без значений (в query
// бывают креды), с именами служебных параметров узла. Строка, ушедшая как
// пришла, следа не оставляет.
func TestRoute_DebugLogsAdjustedQuery(t *testing.T) {
	t.Parallel()

	const secret = "eyJhbGciOiJIUzI1NiJ9.c2VjcmV0"
	const msg = "route: client query adjusted for upstream"
	tests := []struct {
		name    string
		raw     string
		wantLog bool
	}{
		{"креда вырезана — строка есть, секрета нет", "Bearer=Bearer%20" + secret + "&" + specComplaintQuery, true},
		{"строка ушла как пришла — следа нет", specComplaintQuery, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			logger := logging.NewLogger(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
			node := specLrnNode(domain.RootMethodRequest, func(n *domain.Node) {
				n.AuthType, n.AuthDynamicSource, n.AuthDynamicField =
					domain.AuthTypeTokenFromRequest, domain.AuthDynSourceQuery, "Bearer"
			})
			reader := mapNodeReader{nodes: map[string]*domain.Node{"mcp/vika_lrn": node}}
			u := NewRouteUsecase(reader, &capturingSender{}, 5, logger)

			_, err := u.Route(context.Background(), RouteInput{
				TeamSlug: "mcp", NodePath: "vika_lrn", Method: http.MethodGet, RawQuery: tt.raw,
			})

			require.NoError(t, err)
			out := buf.String()
			assert.NotContains(t, out, secret, "значение параметра в журнал не попадает")
			if !tt.wantLog {
				assert.NotContains(t, out, msg)
				return
			}
			assert.Contains(t, out, msg)
			assert.Contains(t, out, `"service_params":"Bearer"`)
		})
	}
}
