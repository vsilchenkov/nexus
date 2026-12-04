//go:build integration

package integration

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"nexus/internal/domain"
	"nexus/internal/platform/config"
	"nexus/internal/platform/crypto"
	"nexus/internal/platform/grpcsender"
	"nexus/internal/platform/logging"
	"nexus/internal/platform/metrics"
	rcvhttp "nexus/internal/receiver/adapter/in/http"
	rcv "nexus/internal/receiver/usecase"
	sendergrpc "nexus/internal/sender/adapter/in/grpc"
	"nexus/internal/sender/adapter/out/httpclient"
	"nexus/internal/sender/adapter/out/nodepg"
	senderuc "nexus/internal/sender/usecase"
	pgrepo "nexus/internal/web/adapter/out/postgres"
	senderv1 "nexus/proto/sender/v1"
)

// Адреса из боевой жалобы MCP 03.12.2026 (§119.1) и из таблицы §119.2.
const (
	qpComplaintQuery = "$filter=Code%20eq%20'NEXUS-TEST-20261203-184127'&$select=Code&$format=json"
	qpSubstringof    = "$filter=substringof('%D0%9C%D0%BE%D1%82%D0%B8%D0%B2%D0%B0%D1%86%D0%B8%D1%8F_%D0%A1%D0%9F'," +
		"%20%D0%98%D0%BC%D1%8F)&$format=json"
	qpCatalogPath = "/odata/standard.odata/Catalog_%D0%A3%D1%81%D0%BB%D1%83%D0%B3%D0%B8"
	qpGUIDPath    = "/odata/standard.odata/" +
		"Catalog_%D0%A0%D0%B5%D0%B9%D1%81%D1%8B%28guid%277333fb7f-ea5c-11f1-9030-9e69507ca4e5%27%29"
)

// qpRecorder — получатель, запоминающий request-target последнего запроса так,
// как он пришёл по сети: r.RequestURI не разбирается и не пересобирается.
type qpRecorder struct {
	mu   sync.Mutex
	last string
}

func (q *qpRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q.mu.Lock()
	q.last = r.RequestURI
	q.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// take возвращает запомненный request-target и сбрасывает его.
func (q *qpRecorder) take() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	got := q.last
	q.last = ""
	return got
}

// qpProducer — AsyncProducer, запоминающий последний конверт: его исполняет
// настоящий AsyncProcessor Sender'а, Kafka здесь не нужна.
type qpProducer struct {
	mu   sync.Mutex
	last []byte
}

func (p *qpProducer) Produce(_ context.Context, _, _ string, value []byte, _ map[string]string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.last = value
	return nil
}

func (p *qpProducer) take() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	got := p.last
	p.last = nil
	return got
}

// qpSender — настоящий Sender: SendUsecase с боевым httpclient'ом за
// gRPC-сервером, и клиент Receiver'а к нему.
func qpSender(t *testing.T, logger logging.Logger) (*senderuc.SendUsecase, *grpcsender.Client) {
	t.Helper()
	httpc := httpclient.New(&config.SenderHTTPClientConfig{
		TimeoutMs: 5000, MaxIdleConns: 10, MaxIdleConnsPerHost: 5,
		IdleConnTimeoutSec: 30, DialTimeoutMs: 1000, TLSHandshakeTimeoutMs: 1000,
	}, logger, 0)
	sendUC := senderuc.NewSendUsecase(httpc, scenarioLogWriter{}, nil, logger, 64<<20)

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := grpc.NewServer()
	senderv1.RegisterSenderServiceServer(srv, sendergrpc.NewServer(sendUC, metrics.New("sender"), nil, logger))
	go func() { _ = srv.Serve(lis) }() // ошибка Serve после Stop ожидаема
	t.Cleanup(srv.Stop)

	cl, err := grpcsender.New(&config.ReceiverSenderGRPCConfig{
		Addr: lis.Addr().String(), PoolSize: 1, KeepaliveTimeSec: 30, KeepaliveTimeoutSec: 10,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cl.Close() })
	return sendUC, cl
}

// TestReceiver_QueryPassthrough_E2E — §119.2 сквозь все слои шины: клиент шлёт
// HTTP-запрос в Receiver (тот же gin-роутер, что в бою), Receiver зовёт
// настоящий Sender по gRPC, Sender — получателя боевым httpclient'ом. Получатель
// видит строку запроса побайтно такой, какой её прислал клиент, кроме служебных
// параметров шины. Async-путь: конверт Receiver'а исполняет настоящий
// AsyncProcessor (узел перечитывается из PostgreSQL выборкой nodepg).
//
// Красный на коде до §119: Receiver пересобирал query через url.Values.Encode(),
// и получатель видел «%24filter=Code+eq+%27…%27&%24format=json&%24select=Code» —
// 1С на это отвечала 500.
func TestReceiver_QueryPassthrough_E2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	pool, cleanup := startPostgres(t, ctx)
	defer cleanup()
	cipher, _ := crypto.NewCipher(testEncryptionKey)
	logger := logging.NewNoop()

	upstream := &qpRecorder{}
	mock := httptest.NewServer(upstream)
	defer mock.Close()

	nodeRepo := pgrepo.NewNodeRepoPg(pool, cipher, logger)
	teamID := resolveDefaultTeamID(t, ctx, pool)
	mkNode := func(path string, root domain.RootMethod, mut func(*domain.Node)) {
		t.Helper()
		n := &domain.Node{Path: path, RootMethod: root, TargetURL: mock.URL + "/vika_lrn", TeamID: teamID}
		n.SetDefaults()
		n.IncomingMethod, n.OutgoingMethod = domain.HTTPMethodAny, domain.HTTPMethodAny
		n.PathPassthrough, n.TimeoutMs = true, 5000
		if mut != nil {
			mut(n)
		}
		require.NoError(t, nodeRepo.Create(ctx, n), "create node %s", path)
	}
	mkNode("vika_lrn", domain.RootMethodRequest, nil)
	mkNode("vika_lrn_async", domain.RootMethodRequestAsync, nil)
	mkNode("vika_fmt", domain.RootMethodRequest, func(n *domain.Node) {
		n.TargetURL, n.PathPassthrough = mock.URL+"/vika_lrn/odata/standard.odata/Catalog_X?$format=json", false
	})
	mkNode("svc_from_request", domain.RootMethodRequest, func(n *domain.Node) {
		n.URLMode, n.URLParamName, n.TargetURL, n.PathPassthrough =
			domain.URLModeFromRequest, "url_base", "https://example.com", false
	})
	mkNode("svc_dyn_auth", domain.RootMethodRequest, func(n *domain.Node) {
		n.AuthType, n.AuthDynamicSource, n.AuthDynamicField =
			domain.AuthTypeTokenFromRequest, domain.AuthDynSourceQuery, "Bearer"
	})

	sendUC, senderClient := qpSender(t, logger)
	reader := &fakeReader{repo: nodeRepo}
	producer := &qpProducer{}
	h := rcvhttp.New(
		rcv.NewRouteUsecase(reader, senderClient, 5, logger),
		rcv.NewRouteAsyncUsecase(reader, producer, "nexus.async", 5, logger),
		rcv.NewBodyLimitsProvider(1<<20, 1<<20, logger), metrics.New("receiver"), logger,
	)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h.Register(r)
	srv := httptest.NewServer(r)
	defer srv.Close()

	get := func(t *testing.T, target string) int {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+target, nil)
		require.NoError(t, err)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body) // тело ответа тесту не нужно
		return resp.StatusCode
	}

	syncCases := []struct{ name, target, want string }{
		{"запрос из жалобы MCP", "/api/v1/mcp/vika_lrn" + qpCatalogPath + "?" + qpComplaintQuery,
			"/vika_lrn" + qpCatalogPath + "?" + qpComplaintQuery},
		{"путь со скобками и апострофами",
			"/api/v1/mcp/vika_lrn/odata/standard.odata/" +
				"Catalog_%D0%A0%D0%B5%D0%B9%D1%81%D1%8B(guid'7333fb7f-ea5c-11f1-9030-9e69507ca4e5')?$format=json",
			"/vika_lrn" + qpGUIDPath + "?$format=json"},
		{"substringof с кириллицей", "/api/v1/mcp/vika_lrn/odata/standard.odata/Catalog_X?" + qpSubstringof,
			"/vika_lrn/odata/standard.odata/Catalog_X?" + qpSubstringof},
		{"порядок параметров сохраняется", "/api/v1/mcp/vika_lrn/hs/api?b=2&a=1", "/vika_lrn/hs/api?b=2&a=1"},
		{"?wsdl остаётся без «=»", "/api/v1/mcp/vika_lrn/ws/Service.1cws?wsdl", "/vika_lrn/ws/Service.1cws?wsdl"},
		{"$expand с «;» не теряется",
			"/api/v1/mcp/vika_lrn/odata/standard.odata/Catalog_X?$expand=X($select=a;$top=1)&$format=json",
			"/vika_lrn/odata/standard.odata/Catalog_X?$expand=X($select=a;$top=1)&$format=json"},
		{"плюс клиента остаётся плюсом", "/api/v1/mcp/vika_lrn/hs/api?a=1+2", "/vika_lrn/hs/api?a=1+2"},
		{"url_base и token у static-узла — параметры клиента", "/api/v1/mcp/vika_lrn/hs/api?token=abc&url_base=x",
			"/vika_lrn/hs/api?token=abc&url_base=x"},
		{"query target_url сохраняется побайтно", "/api/v1/mcp/vika_fmt?$top=1",
			"/vika_lrn/odata/standard.odata/Catalog_X?$format=json&$top=1"},
		{"from_request: url_base вырезан, остальное побайтно",
			"/api/v1/mcp/svc_from_request?url_base=" + url.QueryEscape(mock.URL+"/hook") + "&" + qpComplaintQuery,
			"/hook?" + qpComplaintQuery},
		{"динамическая авторизация из query вырезана, остальное побайтно",
			"/api/v1/mcp/svc_dyn_auth/odata?Bearer=Bearer%20eyJ.jwt&" + qpComplaintQuery,
			"/vika_lrn/odata?" + qpComplaintQuery},
	}
	for _, tt := range syncCases {
		t.Run("sync: "+tt.name, func(t *testing.T) {
			require.Equal(t, http.StatusOK, get(t, tt.target))
			assert.Equal(t, tt.want, upstream.take())
		})
	}

	t.Run("async: запрос из жалобы через конверт", func(t *testing.T) {
		require.Equal(t, http.StatusOK, get(t, "/api/v1/mcp/vika_lrn_async"+qpCatalogPath+"?"+qpComplaintQuery),
			"приём async-запроса — 200 с id (202 только у paused-узла, §3.6)")
		raw := producer.take()
		require.NotEmpty(t, raw, "конверт обязан уйти в Kafka")

		proc := senderuc.NewAsyncProcessor(nodepg.New(pool, cipher, logger), sendUC, nil, nil, nil, "nexus.dlq", nil, logger)
		require.Equal(t, senderuc.HandleAck, proc.Handle(ctx, raw, nil))
		assert.Equal(t, "/vika_lrn"+qpCatalogPath+"?"+qpComplaintQuery, upstream.take())
	})
}
