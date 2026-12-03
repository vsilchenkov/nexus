//go:build integration

package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nexus/internal/domain"
	"nexus/internal/platform/circuitbreaker"
	"nexus/internal/platform/config"
	"nexus/internal/sender/adapter/out/httpclient"
	"nexus/internal/sender/adapter/out/nodepg"
	senderuc "nexus/internal/sender/usecase"
)

// TestCircuitBreaker_IgnoreInternalErrors_E2E — §119.4 сквозь настоящие слои
// Sender'а: флаг узла прочитан из PostgreSQL выборкой nodepg, вызов идёт
// настоящим httpclient'ом, исход учитывает настоящий breaker в Redis.
//
// Повод — боевая жалоба 03.12.2026: публикация 1С отвечала 500 на ошибку в
// запросе клиента, пять таких ответов подряд открыли защиту всего узла, и минуту
// отбивались и правильные запросы. С флагом ответы 500 сверх порога защиту не
// открывают; без флага открывают, как прежде; 503 открывает и с флагом.
func TestCircuitBreaker_IgnoreInternalErrors_E2E(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	fx, pgCleanup := newIdentityFixture(t, ctx)
	defer pgCleanup()
	rdb, redisCleanup := startRedis(t, ctx)
	defer redisCleanup()

	status := func(code int) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(`{"#value":"error"}`)) // ответ теста; ошибка записи не важна
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	internal, unavailable := status(http.StatusInternalServerError), status(http.StatusServiceUnavailable)

	team := fx.mkTeam("mcp")
	mk := func(path, target string) *domain.Node {
		return fx.mkNode(&domain.Node{
			Path: path, RootMethod: domain.RootMethodRequest,
			IncomingMethod: domain.HTTPMethodAny, OutgoingMethod: domain.HTTPMethodAny,
			URLMode: domain.URLModeStatic, TargetURL: target, TeamID: team.ID,
			CircuitBreakerThreshold: 2, BreakerIgnoreInternalErrors: true,
		})
	}
	odata := mk("vika_lrn", internal.URL+"/lrn/odata/standard.odata/Catalog_X")
	proxy := mk("vika_proxy", unavailable.URL+"/lrn/hs/mcp-1c")

	reader := nodepg.New(fx.pool, fx.cipher, fx.logger)
	cb := circuitbreaker.New(rdb, 5, time.Minute)
	httpc := httpclient.New(&config.SenderHTTPClientConfig{
		TimeoutMs: 2000, MaxIdleConns: 10, MaxIdleConnsPerHost: 5,
		IdleConnTimeoutSec: 30, DialTimeoutMs: 1000, TLSHandshakeTimeoutMs: 1000,
	}, fx.logger, 0)
	uc := senderuc.NewSendUsecase(httpc, scenarioLogWriter{}, cb, fx.logger, 64<<20)

	// Как async-путь и повтор из DLQ: узел из PG на каждый вызов.
	send := func(id string, times, wantStatus int) {
		t.Helper()
		n, err := reader.GetByID(ctx, id)
		require.NoError(t, err)
		for range times {
			out := uc.Send(ctx, senderuc.SendInput{
				ID: "req-" + id, NodeID: n.ID, NodePath: n.Path, RootMethod: domain.RootMethodRequest,
				TargetURL: n.TargetURL, Method: http.MethodGet, TimeoutMs: 1000,
				BreakerThreshold:            n.CircuitBreakerThreshold,
				BreakerCooldownSec:          n.CircuitBreakerCooldownSec,
				BreakerIgnoreTimeouts:       n.BreakerIgnoreTimeouts,
				BreakerIgnoreInternalErrors: n.BreakerIgnoreInternalErrors,
			})
			require.Equal(t, wantStatus, int(out.StatusCode), "клиент получает статус получателя")
		}
	}
	state := func(n *domain.Node) circuitbreaker.State {
		t.Helper()
		st, err := cb.State(ctx, circuitbreaker.NodeKey(n.ID))
		require.NoError(t, err)
		return st
	}

	send(odata.ID, 5, http.StatusInternalServerError)
	assert.Equal(t, circuitbreaker.StateClosed, state(odata),
		"5 ответов 500 при пороге 2 — защита закрыта по флагу узла")

	_, err := fx.pool.Exec(ctx, `UPDATE nodes SET breaker_ignore_internal_errors = false WHERE id = $1`, odata.ID)
	require.NoError(t, err)
	send(odata.ID, 2, http.StatusInternalServerError)
	assert.Equal(t, circuitbreaker.StateOpen, state(odata), "без флага 500 открывают защиту, как до §119")

	// §119.5: отбитый защитой запрос получает тело и Retry-After из настоящего
	// состояния в Redis — пауза узла не задана, действует глобальная (минута).
	n, err := reader.GetByID(ctx, odata.ID)
	require.NoError(t, err)
	out := uc.Send(ctx, senderuc.SendInput{
		ID: "req-open", NodeID: n.ID, NodePath: n.Path, RootMethod: domain.RootMethodRequest,
		TargetURL: n.TargetURL, Method: http.MethodGet, TimeoutMs: 1000,
	})
	require.Equal(t, http.StatusServiceUnavailable, int(out.StatusCode))
	assert.JSONEq(t, `{"error":"circuit breaker open"}`, string(out.Body))
	assert.Equal(t, "application/json; charset=utf-8", out.Headers["Content-Type"])
	assert.Contains(t, []string{"59", "60"}, out.Headers["Retry-After"], "остаток минутной паузы")

	// Сценарий, найденный на стенде §119: защита уже открыта (500 до включения
	// флага или 502/503), флаг включили, пауза истекла. Проба получает 500 —
	// получатель на связи, проба обязана закрыть защиту. До исправления
	// воздержание не записывало исход, breaker оставался half_open и отбивал
	// весь трафик 503 до истечения ключа (10 минут).
	_, err = fx.pool.Exec(ctx, `UPDATE nodes SET breaker_ignore_internal_errors = true WHERE id = $1`, odata.ID)
	require.NoError(t, err)
	require.NoError(t, rdb.HSet(ctx, circuitbreaker.Key(circuitbreaker.NodeKey(odata.ID)), "opened_at", "0").Err())
	send(odata.ID, 1, http.StatusInternalServerError) // проба
	assert.Equal(t, circuitbreaker.StateClosed, state(odata), "проба с ответом 500 по флагу закрывает защиту")
	send(odata.ID, 3, http.StatusInternalServerError) // трафик идёт, 503 нет

	send(proxy.ID, 2, http.StatusServiceUnavailable)
	assert.Equal(t, circuitbreaker.StateOpen, state(proxy), "503 открывает защиту и с флагом 500")
}
