// Package circuitbreaker — Redis-backed CB (§9.5 ТЗ).
//
// Состояние per-key (обычно key = node_path) с тремя положениями:
//
//	closed    — обычная работа;
//	open      — после consecutive failures >= threshold; запросы
//	            отбрасываются на cooldown секунд;
//	half_open — после cooldown ровно ОДИН пробный запрос; success → closed,
//	            failure → opens обратно. Остальные запросы в half_open
//	            отбрасываются, пока судьба пробного не решена.
//
// Реализация — Redis-hash per key: failures (int) + state (string)
// + opened_at (unix nanoseconds — нужны сабсекундные cooldown'ы, например
// в integration-тестах) + probe (счётчик пробных в half_open).
//
// Переходы open→half_open и выдача пробного делаются Lua-скриптом —
// атомарно относительно конкурентных Allow: без этого N запросов,
// одновременно заставших истёкший cooldown, прошли бы «пробными» все разом.
//
// Если процесс упал, не записав результат пробного (RecordSuccess/Failure),
// ключ самоочищается TTL'ом 10 минут — breaker вернётся в closed.
package circuitbreaker

import (
	"context"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"nexus/internal/domain"
)

type State string

const (
	StateClosed   State = "closed"
	StateOpen     State = "open"
	StateHalfOpen State = "half_open"
)

// keyPrefix/keyTTL — формат ключа и его время жизни.
const (
	keyPrefix = "circuit:"
	keyTTL    = 10 * time.Minute
)

// Поля hash'а. Неэкспортные: кодировка — внутреннее дело пакета, наружу она
// выходит только типизированным Snapshot (см. admin.go).
const (
	fState     = "state"
	fFailures  = "failures"
	fOpenedAt  = "opened_at" // unix nanoseconds
	fProbe     = "probe"     // счётчик пробных запросов в half_open
	fThreshold = "threshold" // §81.3: политика, применённая при открытии
	fCooldown  = "cooldown_ns"
)

// Key возвращает Redis-ключ состояния breaker'а узла (§81.1).
//
// Экспортно по той же причине, что и nodestatus.Key: состояние читает и
// сбрасывает ДРУГОЙ процесс (Web), и формат ключа обязан быть один на всех, а
// не продублирован литералом в каждом пакете.
func Key(nodeKey string) string { return keyPrefix + nodeKey }

// NodeKey — ключ breaker'а узла по его id (§101.6): аргумент Allow, Record* и
// Admin, в Redis ляжет как `circuit:id:<node_id>`. Breaker по пути делили бы
// одноимённые узлы разных команд, и отказы одного закрывали бы доставку
// другому. Двоеточие запрещено в пути узла — с ключом по пути NodeKey не
// совпадёт.
func NodeKey(nodeID string) string { return "id:" + nodeID }

// allowProbeScript — атомарная часть Allow для состояний open/half_open.
// KEYS[1] — hash ключа; ARGV[1] — now (unix ns); ARGV[2] — cooldown (ns).
// Возвращает 1 (пропустить запрос) или 0 (отбросить).
//
// goredis.Script неизменяем после создания (хранит только текст и SHA) —
// package-level var здесь эквивалентен константе.
// §81.3: cooldown берётся из самого состояния — его записал RecordFailure по
// политике узла. ARGV[2] (глобальная политика) остаётся запасным значением для
// ключей, созданных версией до §81.3.
var allowProbeScript = goredis.NewScript(`
local state = redis.call("HGET", KEYS[1], "state")
if state == "open" then
	local opened = tonumber(redis.call("HGET", KEYS[1], "opened_at") or "0")
	local cooldown = tonumber(redis.call("HGET", KEYS[1], "cooldown_ns") or "0")
	if cooldown <= 0 then
		cooldown = tonumber(ARGV[2])
	end
	if tonumber(ARGV[1]) - opened >= cooldown then
		redis.call("HSET", KEYS[1], "state", "half_open", "probe", 1)
		return 1
	end
	return 0
elseif state == "half_open" then
	if redis.call("HINCRBY", KEYS[1], "probe", 1) == 1 then
		return 1
	end
	return 0
end
return 1
`)

// closeHalfOpenScript — атомарная часть CloseHalfOpen: закрывает breaker,
// только если он половинчато открыт. KEYS[1] — hash ключа; ARGV[1] — TTL
// ключа (мс). Возвращает 1, если закрыл, иначе 0. Проверка и запись одним
// скриптом: иначе между HGET и HSET breaker мог открыться заново, и
// закрытие стёрло бы свежее открытие.
var closeHalfOpenScript = goredis.NewScript(`
if redis.call("HGET", KEYS[1], "state") ~= "half_open" then
	return 0
end
redis.call("HSET", KEYS[1], "state", "closed", "failures", 0)
redis.call("HDEL", KEYS[1], "opened_at", "probe")
redis.call("PEXPIRE", KEYS[1], ARGV[1])
return 1
`)

// PolicyProvider — держатель ГЛОБАЛЬНОЙ политики защиты (§98.5).
//
// До §98 глобальные порог и пауза были неизменяемым полем, заданным при старте
// из конфигурации: поменять их можно было только выкатом. Теперь их задаёт
// администратор в интерфейсе, а значение приезжает во все реплики событием
// (секция general шины nexus:config:reload), поэтому держатель обязан быть
// подменяемым на ходу.
//
// Пара (порог, пауза) хранится и подменяется ЦЕЛИКОМ, а не двумя независимыми
// атомиками: RecordFailure записывает обе величины в состояние breaker'а одним
// действием, и раздельные атомики позволили бы записать половину старой пары и
// половину новой — интерфейс показал бы «3 из 5 · проба через 60 с» при
// сохранённых 5/30. Тот же приём, что у BodyLimitsProvider (§97).
type PolicyProvider struct {
	cur atomic.Pointer[domain.BreakerPolicy]
}

// NewPolicyProvider создаёт держатель со стартовой политикой (обычно — из
// конфигурации; её же заменит первое событие настроек).
func NewPolicyProvider(p domain.BreakerPolicy) *PolicyProvider {
	pp := &PolicyProvider{}
	pp.Set(p)
	return pp
}

// Set подменяет действующую глобальную политику целиком.
func (p *PolicyProvider) Set(v domain.BreakerPolicy) { p.cur.Store(&v) }

// Policy возвращает действующую глобальную политику. Nil-safe: у breaker'а,
// собранного без провайдера, политика нулевая — это «значения неизвестны», и
// resolve оставит их такими же, как было до §98 с пустым конфигом.
func (p *PolicyProvider) Policy() domain.BreakerPolicy {
	if p == nil {
		return domain.BreakerPolicy{}
	}
	if v := p.cur.Load(); v != nil {
		return *v
	}
	return domain.BreakerPolicy{}
}

type Breaker struct {
	client *goredis.Client
	// Глобальная политика: стартово из конфигурации (sender.circuit_breaker),
	// далее — из настроек приложения без рестарта (§98.5). Применяется к узлам
	// без переопределения.
	global *PolicyProvider
}

// New создаёт breaker с НЕИЗМЕННОЙ глобальной политикой. Форма для случаев, где
// политика заведомо не меняется: тесты и любой вызывающий без шины настроек.
func New(client *goredis.Client, threshold int, cooldown time.Duration) *Breaker {
	return NewWithPolicy(client, NewPolicyProvider(domain.BreakerPolicy{
		Threshold: threshold, Cooldown: cooldown,
	}))
}

// NewWithPolicy создаёт breaker с ПОДМЕНЯЕМОЙ глобальной политикой (§98.5):
// администратор меняет её в интерфейсе, и значение приезжает во все реплики без
// рестарта. Провайдер может быть nil — тогда глобальных значений нет вовсе и
// действуют только переопределения узла.
func NewWithPolicy(client *goredis.Client, global *PolicyProvider) *Breaker {
	return &Breaker{client: client, global: global}
}

// resolve сводит политику узла с глобальной: нули означают «как задано выше».
func (b *Breaker) resolve(p domain.BreakerPolicy) domain.BreakerPolicy {
	g := b.global.Policy()
	if p.Threshold <= 0 {
		p.Threshold = g.Threshold
	}
	if p.Cooldown <= 0 {
		p.Cooldown = g.Cooldown
	}
	return p
}

// Allow возвращает true, если breaker разрешает запрос.
// open + cooldown ещё не истёк → false; cooldown истёк → ровно один
// запрос проходит пробным (half_open), остальные ждут его результата.
func (b *Breaker) Allow(ctx context.Context, key string) (bool, error) {
	k := Key(key)
	state, err := b.client.HGet(ctx, k, fState).Result()
	if err != nil {
		if err == goredis.Nil {
			return true, nil
		}
		// fail-open: считаем closed (§9.4 ТЗ)
		return true, err
	}
	if State(state) == "" || State(state) == StateClosed {
		return true, nil
	}
	res, err := allowProbeScript.Run(ctx, b.client, []string{k},
		time.Now().UnixNano(), b.global.Policy().Cooldown.Nanoseconds()).Int()
	if err != nil {
		// fail-open: считаем closed (§9.4 ТЗ)
		return true, err
	}
	return res == 1, nil
}

// RecordSuccess сбрасывает счётчик ошибок и устанавливает closed.
func (b *Breaker) RecordSuccess(ctx context.Context, key string) error {
	k := Key(key)
	pipe := b.client.TxPipeline()
	pipe.HSet(ctx, k, fState, string(StateClosed), fFailures, 0)
	pipe.HDel(ctx, k, fOpenedAt, fProbe)
	pipe.Expire(ctx, k, keyTTL) // авто-чистка
	_, err := pipe.Exec(ctx)
	return err
}

// CloseHalfOpen закрывает breaker, только если он половинчато открыт, и
// сообщает, закрыл ли (§119.4). Для исхода, который флаг узла прощает (ответ
// 500 §119.4, таймаут ответа §107.3): получатель на связи, поэтому пробный
// запрос с таким исходом закрывает защиту — иначе проба не разрешилась бы
// никогда, и breaker отбивал бы всё 503 до истечения ключа (10 минут). В
// закрытом и открытом состоянии ничего не меняет: счёт отказов такой исход не
// обнуляет (в отличие от RecordSuccess).
func (b *Breaker) CloseHalfOpen(ctx context.Context, key string) (bool, error) {
	res, err := closeHalfOpenScript.Run(ctx, b.client, []string{Key(key)}, keyTTL.Milliseconds()).Int()
	if err != nil {
		return false, fmt.Errorf("close half-open: %w", err)
	}
	return res == 1, nil
}

// RecordFailure инкрементирует счётчик, при достижении порога — open.
//
// Вместе со счётчиком в hash пишется применённая политика (threshold,
// cooldown) — §81.3. Иначе UI не сможет показать «3 из 5» и обратный отсчёт до
// пробы: поля Breaker'а неэкспортны, читающая сторона живёт в другом процессе,
// а после переопределения политики на узле глобальная конфигурация перестаёт
// быть источником истины. Цена нулевая: путь редкий, поля дописываются в уже
// существующий pipeline.
func (b *Breaker) RecordFailure(ctx context.Context, key string, p domain.BreakerPolicy) error {
	pol := b.resolve(p)
	k := Key(key)
	failures, err := b.client.HIncrBy(ctx, k, fFailures, 1).Result()
	if err != nil {
		return err
	}
	pipe := b.client.TxPipeline()
	pipe.HSet(ctx, k, fThreshold, pol.Threshold, fCooldown, pol.Cooldown.Nanoseconds())
	// state пишется ВСЕГДА, а не только при достижении порога: без него ключ с
	// накопленными отказами выглядит для читающей стороны как несуществующий
	// (Snapshot определяет Exists по state), и оператор не видит «3 из 5» —
	// ровно то, ради чего политика и легла в hash (§81.3.1).
	if int(failures) < pol.Threshold {
		pipe.HSet(ctx, k, fState, string(StateClosed))
	} else {
		pipe.HSet(ctx, k, fState, string(StateOpen),
			fOpenedAt, strconv.FormatInt(time.Now().UnixNano(), 10))
		pipe.HDel(ctx, k, fProbe)
	}
	pipe.Expire(ctx, k, keyTTL)
	_, err = pipe.Exec(ctx)
	return err
}

// IsOpen — read-only проверка: breaker открыт И cooldown ещё НЕ истёк
// (адрес считается мёртвым прямо сейчас). Открытый breaker с истёкшим cooldown
// → false: пусть следующий Allow выдаст half-open-пробу. half_open и closed →
// false. В отличие от Allow без побочных эффектов — не расходует half-open-пробу
// и не меняет состояние. Используется DLQ-репроцессором (§36.3 шаг5), чтобы не
// плодить fast-fail-churn, пока адрес мёртв.
func (b *Breaker) IsOpen(ctx context.Context, key string) (bool, error) {
	left, err := b.cooldownLeft(ctx, key)
	if err != nil {
		// fail-open: при ошибке Redis не считаем breaker открытым (§9.4).
		return false, err
	}
	return left > 0, nil
}

// RetryAfter — остаток паузы открытого breaker'а до пробного запроса
// (§119.5): сколько ждать клиенту, которого отбила защита. 0 — breaker закрыт,
// пауза уже истекла или проба уже выдана (half_open). Как и IsOpen, без
// побочных эффектов: half-open-пробу не расходует, состояние не меняет.
func (b *Breaker) RetryAfter(ctx context.Context, key string) (time.Duration, error) {
	return b.cooldownLeft(ctx, key)
}

// cooldownLeft — общее чтение для IsOpen и RetryAfter: остаток паузы, если
// breaker открыт, иначе 0. Источник один, поэтому «открыт ли» и «сколько
// ждать» не могут разойтись.
func (b *Breaker) cooldownLeft(ctx context.Context, key string) (time.Duration, error) {
	vals, err := b.client.HMGet(ctx, Key(key), fState, fOpenedAt, fCooldown).Result()
	if err != nil {
		return 0, fmt.Errorf("hmget: %w", err)
	}
	state, _ := vals[0].(string)
	if State(state) != StateOpen {
		return 0, nil
	}
	openedStr, _ := vals[1].(string)
	opened, _ := strconv.ParseInt(openedStr, 10, 64)
	// §81.3: cooldown узла записан вместе с состоянием; глобальный — запасной
	// для ключей, созданных до §81.3.
	cooldownStr, _ := vals[2].(string)
	cooldown, _ := strconv.ParseInt(cooldownStr, 10, 64)
	if cooldown <= 0 {
		cooldown = b.global.Policy().Cooldown.Nanoseconds()
	}
	return time.Duration(max(cooldown-(time.Now().UnixNano()-opened), 0)), nil
}

// State возвращает текущее состояние (для диагностики/UI).
func (b *Breaker) State(ctx context.Context, key string) (State, error) {
	v, err := b.client.HGet(ctx, Key(key), fState).Result()
	if err != nil {
		if err == goredis.Nil {
			return StateClosed, nil
		}
		return "", fmt.Errorf("hget: %w", err)
	}
	if v == "" {
		return StateClosed, nil
	}
	return State(v), nil
}
