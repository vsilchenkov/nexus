package circuitbreaker_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nexus/internal/domain"
	"nexus/internal/platform/circuitbreaker"
)

// Unit-тесты breaker'а поверх miniredis. Half-open-проба живёт в Lua-скрипте
// (атомарность обязательна: иначе пробных запросов проходит больше одного) —
// miniredis исполняет его встроенным gopher-lua, поэтому проверка возможна без
// настоящего Redis. Сценарии с несколькими инстансами Sender остаются в
// integration-тестах.
func newBreaker(t *testing.T, threshold int, cooldown time.Duration) (*circuitbreaker.Breaker, *miniredis.Miniredis) {
	t.Helper()

	srv := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: srv.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	return circuitbreaker.New(client, threshold, cooldown), srv
}

func TestAllow_ClosedByDefault(t *testing.T) {
	t.Parallel()

	b, _ := newBreaker(t, 3, time.Minute)
	ok, err := b.Allow(context.Background(), "node/a")
	require.NoError(t, err)
	assert.True(t, ok, "незнакомый ключ = closed")
}

func TestOpensAtThreshold(t *testing.T) {
	t.Parallel()

	b, _ := newBreaker(t, 3, time.Minute)
	ctx := context.Background()

	// Две ошибки порога не достигают.
	require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
	require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
	ok, err := b.Allow(ctx, "node/a")
	require.NoError(t, err)
	assert.True(t, ok, "ниже порога breaker закрыт")

	// Третья открывает.
	require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
	ok, err = b.Allow(ctx, "node/a")
	require.NoError(t, err)
	assert.False(t, ok, "на пороге breaker открывается и режет запросы")

	open, err := b.IsOpen(ctx, "node/a")
	require.NoError(t, err)
	assert.True(t, open)
}

func TestRecordSuccessCloses(t *testing.T) {
	t.Parallel()

	b, _ := newBreaker(t, 2, time.Minute)
	ctx := context.Background()

	require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
	require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
	require.NoError(t, b.RecordSuccess(ctx, "node/a"))

	ok, err := b.Allow(ctx, "node/a")
	require.NoError(t, err)
	assert.True(t, ok)

	open, err := b.IsOpen(ctx, "node/a")
	require.NoError(t, err)
	assert.False(t, open)
}

// Ключевое свойство: после cooldown проходит РОВНО ОДИН пробный запрос.
// Пропусти скрипт двоих — на мёртвый адрес полетит лавина ретраев.
func TestHalfOpenLetsExactlyOneProbe(t *testing.T) {
	t.Parallel()

	const cooldown = time.Minute
	b, srv := newBreaker(t, 1, cooldown)
	ctx := context.Background()

	require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
	ok, err := b.Allow(ctx, "node/a")
	require.NoError(t, err)
	require.False(t, ok)

	// Cooldown ещё не истёк — по-прежнему закрыто наглухо.
	srv.FastForward(cooldown / 2)
	ok, err = b.Allow(ctx, "node/a")
	require.NoError(t, err)
	assert.False(t, ok, "до истечения cooldown пробы нет")

	// miniredis двигает только своё время; breaker сравнивает time.Now() с
	// opened_at, поэтому «истечение» эмулируем самим значением opened_at.
	srv.HSet("circuit:node/a", "opened_at", "0")

	ok, err = b.Allow(ctx, "node/a")
	require.NoError(t, err)
	assert.True(t, ok, "первый запрос после cooldown идёт пробным")

	for i := range 5 {
		ok, err = b.Allow(ctx, "node/a")
		require.NoError(t, err)
		assert.False(t, ok, "запрос %d после пробы обязан ждать её результата", i+2)
	}

	// IsOpen в half_open отвечает false: адрес не «мёртв прямо сейчас».
	open, err := b.IsOpen(ctx, "node/a")
	require.NoError(t, err)
	assert.False(t, open)
}

// §9.4: сбой Redis не должен резать трафик — breaker fail-open, но ошибку
// возвращает (её учитывают вызывающие).
func TestFailOpenOnRedisDown(t *testing.T) {
	t.Parallel()

	b, srv := newBreaker(t, 1, time.Minute)
	ctx := context.Background()
	require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
	srv.Close()

	ok, err := b.Allow(ctx, "node/a")
	assert.True(t, ok, "при недоступном Redis запросы проходят")
	assert.Error(t, err)

	open, err := b.IsOpen(ctx, "node/a")
	assert.False(t, open, "недоступный Redis не считается открытым breaker'ом")
	assert.Error(t, err)
}

// TestRetryAfter — §119.5: остаток паузы для Retry-After отбитого клиента.
// Источник тот же, что у IsOpen, поэтому «открыт» и «сколько ждать» не
// расходятся: положительный остаток ровно тогда, когда IsOpen == true.
func TestRetryAfter(t *testing.T) {
	t.Parallel()

	const cooldown = time.Minute
	ctx := context.Background()
	nowNs := func(d time.Duration) string { return strconv.FormatInt(time.Now().Add(d).UnixNano(), 10) }

	tests := []struct {
		name    string
		prepare func(t *testing.T, b *circuitbreaker.Breaker, srv *miniredis.Miniredis)
		wantMin time.Duration
		wantMax time.Duration
	}{
		{"закрытый ключ — 0", func(*testing.T, *circuitbreaker.Breaker, *miniredis.Miniredis) {}, 0, 0},
		{"только что открыт — почти вся пауза узла", func(t *testing.T, b *circuitbreaker.Breaker, _ *miniredis.Miniredis) {
			require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{Cooldown: 20 * time.Second}))
		}, 19 * time.Second, 20 * time.Second},
		{"открыт 37 с назад при паузе 60 с — около 23 с", func(t *testing.T, b *circuitbreaker.Breaker, srv *miniredis.Miniredis) {
			require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
			srv.HSet("circuit:node/a", "opened_at", nowNs(-37*time.Second))
		}, 22 * time.Second, 23 * time.Second},
		{"пауза истекла — 0", func(t *testing.T, b *circuitbreaker.Breaker, srv *miniredis.Miniredis) {
			require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
			srv.HSet("circuit:node/a", "opened_at", "0")
		}, 0, 0},
		{"проба выдана (half_open) — 0", func(t *testing.T, b *circuitbreaker.Breaker, srv *miniredis.Miniredis) {
			require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
			srv.HSet("circuit:node/a", "opened_at", "0")
			ok, err := b.Allow(ctx, "node/a")
			require.NoError(t, err)
			require.True(t, ok, "первый запрос после паузы — проба")
		}, 0, 0},
		{"ключ до §81.3 без cooldown_ns — глобальная пауза", func(_ *testing.T, _ *circuitbreaker.Breaker, srv *miniredis.Miniredis) {
			srv.HSet("circuit:node/a", "state", "open", "opened_at", nowNs(-10*time.Second))
		}, 49 * time.Second, 50 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b, srv := newBreaker(t, 1, cooldown)
			tt.prepare(t, b, srv)

			left, err := b.RetryAfter(ctx, "node/a")
			require.NoError(t, err)
			assert.GreaterOrEqual(t, left, tt.wantMin)
			assert.LessOrEqual(t, left, tt.wantMax)

			open, err := b.IsOpen(ctx, "node/a")
			require.NoError(t, err)
			assert.Equal(t, left > 0, open, "RetryAfter и IsOpen читают одно и то же")
		})
	}
}

// Сбой Redis: RetryAfter возвращает ошибку, а не выдуманный ноль — Sender по
// ней опускает Retry-After (§119.5).
func TestRetryAfter_RedisDown(t *testing.T) {
	t.Parallel()

	b, srv := newBreaker(t, 1, time.Minute)
	ctx := context.Background()
	require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
	srv.Close()

	_, err := b.RetryAfter(ctx, "node/a")
	assert.Error(t, err)
}

// TestCloseHalfOpen — §119.4: исход, прощённый флагом узла, разрешает
// половинчато-открытую пробу, но счёт отказов закрытого breaker'а не обнуляет
// и открытый breaker не закрывает. Повод — стенд §119: проба получила 500 от
// узла с флагом, воздержание не записало ни успех, ни отказ, и breaker
// отбивал весь трафик 503 до истечения ключа.
func TestCloseHalfOpen(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	tests := []struct {
		name         string
		prepare      func(t *testing.T, b *circuitbreaker.Breaker, srv *miniredis.Miniredis)
		wantClosed   bool
		wantState    circuitbreaker.State
		wantFailures string
	}{
		{"закрытый с отказом — счёт не трогается", func(t *testing.T, b *circuitbreaker.Breaker, _ *miniredis.Miniredis) {
			require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
		}, false, circuitbreaker.StateClosed, "1"},
		{"открытый — остаётся открытым", func(t *testing.T, b *circuitbreaker.Breaker, _ *miniredis.Miniredis) {
			require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
			require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
		}, false, circuitbreaker.StateOpen, "2"},
		{"половинчато открытый — закрывается", func(t *testing.T, b *circuitbreaker.Breaker, srv *miniredis.Miniredis) {
			require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
			require.NoError(t, b.RecordFailure(ctx, "node/a", domain.BreakerPolicy{}))
			srv.HSet("circuit:node/a", "opened_at", "0")
			ok, err := b.Allow(ctx, "node/a")
			require.NoError(t, err)
			require.True(t, ok, "первый запрос после паузы — проба")
		}, true, circuitbreaker.StateClosed, "0"},
		{"незнакомый ключ — ничего не создаёт", func(*testing.T, *circuitbreaker.Breaker, *miniredis.Miniredis) {}, false, circuitbreaker.StateClosed, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b, srv := newBreaker(t, 2, time.Minute)
			tt.prepare(t, b, srv)

			closed, err := b.CloseHalfOpen(ctx, "node/a")
			require.NoError(t, err)
			assert.Equal(t, tt.wantClosed, closed)

			st, err := b.State(ctx, "node/a")
			require.NoError(t, err)
			assert.Equal(t, tt.wantState, st)
			if tt.wantFailures == "" {
				assert.False(t, srv.Exists("circuit:node/a"), "ключ не появляется")
				return
			}
			assert.Equal(t, tt.wantFailures, srv.HGet("circuit:node/a", "failures"))
			if tt.wantClosed {
				ok, err := b.Allow(ctx, "node/a")
				require.NoError(t, err)
				assert.True(t, ok, "после закрытия трафик идёт")
				assert.Empty(t, srv.HGet("circuit:node/a", "probe"), "счётчик пробы снят")
			}
		})
	}
}
