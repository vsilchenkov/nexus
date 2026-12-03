package usecase

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"nexus/internal/domain"
	"nexus/internal/platform/circuitbreaker"
	"nexus/internal/sender/usecase/port"
)

// breakerVote — что исход вызова сообщает о здоровье ВНЕШНЕГО узла (§81.2).
type breakerVote int

const (
	voteHealthy   breakerVote = iota // узел ответил (статус < 500)
	voteUnhealthy                    // 5xx, наш таймаут, отказ транспорта
	voteAbstain                      // исход о здоровье узла не говорит ничего
	// voteExcused — исход прощён флагом узла (§107.3, §119.4): получатель на
	// связи, но ответил так, что строгий учёт счёл бы это отказом. Счёт отказов
	// не трогается (как у воздержания), а половинчато-открытая проба таким
	// исходом закрывается: иначе она не разрешилась бы никогда (§119.4).
	voteExcused
)

// breakerLeniency — флаги узла, по которым часть отказов получателя breaker НЕ
// засчитывает (воздерживается). По умолчанию (нулевое значение) — строгий
// учёт, как до флагов.
type breakerLeniency struct {
	// IgnoreTimeouts — §107.3: таймаут при установленном соединении.
	IgnoreTimeouts bool
	// IgnoreInternalErrors — §119.4: ответ ровно 500.
	IgnoreInternalErrors bool
}

// Пределы на записи, выполняемые ПОСЛЕ вызова на отвязанном контексте (§81.2).
// Небольшие: это best-effort записи в Redis, задерживать освобождение горутины
// ради них нельзя.
const (
	breakerBookkeepingTimeout = 2 * time.Second
	nodeStatusWriteTimeout    = 2 * time.Second
)

// breakerKey — ключ circuit breaker'а узла (§101.6): по id узла, потому что
// путь уникален лишь внутри команды и одноимённые узлы разных команд делили бы
// один breaker. Пустой id — ключ по пути, как до §101: защита не выключается,
// лишь остаётся общей у одноимённых узлов.
func breakerKey(nodeID, nodePath string) string {
	if nodeID == "" {
		return nodePath
	}
	return circuitbreaker.NodeKey(nodeID)
}

// classifyUpstream различает «приёмник не смог» и «ответа никто уже не ждёт».
//
// Воздержание — когда умер РОДИТЕЛЬСКИЙ контекст: ушёл клиент шины, останав-
// ливается сервис либо порвался транспорт Receiver→Sender (см. godoc
// domain.ReasonClientCanceled — исходов больше одного, «виноват клиент» из этой
// ветки не следует). Приёмник в этот момент может быть совершенно здоров — мы
// просто не дождались ответа. Засчитывать это отказом нельзя: боевой инцидент
// 06.08.2026 (§81.1) — приёмник отвечал 200 за 145 с, клиента обрывали на 50-й
// секунде, пять таких обрывов открывали breaker, а половинчато-открытая проба
// обрывалась ровно так же, и выхода из состояния не существовало.
//
// Дискриминатор — состояние РОДИТЕЛЬСКОГО контекста, а не текст ошибки:
// httpclient оборачивает вызов в собственный дедлайн узла, поэтому НАШ таймаут
// оставляет родителя живым (ctx.Err() == nil), а всё остальное его убивает — и
// неважно, Canceled это или чужой DeadlineExceeded. Разбор строк ошибок не нужен
// (CLAUDE.md §5). Плата за такую грубость — неразличимость исходов внутри ветки
// воздержания; она осознанная, см. godoc domain.ReasonClientCanceled.
//
// Порядок веток обязателен: живость родителя проверяется РАНЬШЕ признака
// истёкшего дедлайна, иначе чужой дедлайн, появившись выше по стеку, снова
// будет засчитан приёмнику.
//
// lenient — послабления узла (§107.3, §119.4): исходы, которые по флагу узла
// прощаются (voteExcused), а не считаются отказом. Успехом они не считаются
// намеренно: иначе обнуляли бы счёт настоящих отказов соединения.
func classifyUpstream(ctx context.Context, resp *port.HTTPResponse, lastErr error, lenient breakerLeniency) breakerVote {
	switch {
	case lastErr == nil && resp != nil && resp.StatusCode < 500:
		// ЛЮБОЙ ответ < 500 — узел жив и отвечает: 4xx это ошибка данных или
		// клиента (напр. 422 NotRegistered протухшего FCM-токена), по ней breaker
		// НЕ открывается — иначе серия 4xx от «плохих» адресатов блокировала бы
		// доставку валидных запросов 503-ми (боевой инцидент site/push, §50.4).
		// Oversize-политика (§43-rev) на здоровье тоже не влияет: статус берётся
		// фактический, а не синтезированный 502.
		return voteHealthy
	case lastErr == nil && resp != nil && resp.StatusCode == http.StatusInternalServerError && lenient.IgnoreInternalErrors:
		// §119.4: получатель ответил — он на связи; 500 у него означает ошибку в
		// запросе клиента (так отвечают, например, публикации 1С), а не
		// недоступность. 502/503/504 сюда не попадают: это признаки того, что
		// получателя за прокси нет или он перегружен, — их флаг не прощает.
		return voteExcused
	case lastErr == nil:
		return voteUnhealthy // 5xx
	case ctx.Err() != nil:
		return voteAbstain // родительский контекст умер: ответа уже не ждут
	case lenient.IgnoreTimeouts && errors.Is(lastErr, port.ErrResponseTimeout):
		// §107.3: узел медленный по природе — получатель на связи, просто не
		// уложился в срок. Таймаут соединения сюда не попадает (нет метки).
		return voteExcused
	case errors.Is(lastErr, context.DeadlineExceeded):
		// Наш per-node timeout_ms: узел не уложился в собственный срок — это счёт
		// к нему. Исключение по флагу узла — ветка выше (§107.3).
		return voteUnhealthy
	default:
		return voteUnhealthy // DNS, connection refused, TLS — адрес мёртв
	}
}

// voteBreaker учитывает исход вызова в circuit breaker'е узла (§81.2).
//
// Контекст здесь ОТВЯЗЫВАЕТСЯ от родительского намеренно. Учёт выполняется
// после вызова, и на обрыве клиента родитель уже мёртв, а go-redis отбрасывает
// команду с отменённым контекстом ещё в пуле соединений (`internal/pool.waitTurn`
// проверяет ctx.Done() до обращения к сокету) — то есть запись молча не
// выполнялась бы, а ошибка гасилась в «_». WithoutCancel, а не Background:
// сохраняем trace/log-значения запроса (CLAUDE.md §6).
func (u *SendUsecase) voteBreaker(ctx context.Context, in SendInput, resp *port.HTTPResponse, lastErr error, rec *domain.LogRecord) {
	if in.DryRun {
		// §55: тестовый вызов на здоровье узла не влияет — иначе серия dry-run по
		// мёртвому адресу открыла бы breaker и живой узел начал бы отдавать 503.
		u.logger.Debug("send: dry-run, breaker not touched",
			u.logger.Str("id", in.ID),
			u.logger.Int("status", int(rec.Status)))
		return
	}

	vote := classifyUpstream(ctx, resp, lastErr, breakerLeniency{
		IgnoreTimeouts:       in.BreakerIgnoreTimeouts,
		IgnoreInternalErrors: in.BreakerIgnoreInternalErrors,
	})
	if vote == voteAbstain {
		// Ни RecordFailure, ни RecordSuccess: поток обрывов не должен ни открывать
		// breaker живого приёмника, ни удерживать закрытым breaker мёртвого.
		u.logger.Debug("send: parent context died, breaker vote abstained",
			u.logger.Str("id", in.ID),
			u.logger.Str("node", in.NodePath),
			u.logger.Int("duration_ms", int(rec.Duration)),
			u.logger.Err(ctx.Err()))
		return
	}

	bookCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), breakerBookkeepingTimeout)
	defer cancel()

	if vote == voteExcused {
		u.excuseOutcome(bookCtx, in, lastErr, rec)
		return
	}
	if vote == voteHealthy {
		if err := u.cb.RecordSuccess(bookCtx, breakerKey(in.NodeID, in.NodePath)); err != nil {
			// §51.9: сбой учёта раньше гасился в «_» и был невидим полностью.
			u.logger.Debug("send: breaker success not recorded",
				u.logger.Str("id", in.ID),
				u.logger.Str("node", in.NodePath),
				u.logger.Err(err))
		}
		return
	}

	policy := domain.BreakerPolicy{
		Threshold: int(in.BreakerThreshold),
		Cooldown:  time.Duration(in.BreakerCooldownSec) * time.Second,
	}
	if err := u.cb.RecordFailure(bookCtx, breakerKey(in.NodeID, in.NodePath), policy); err != nil {
		u.logger.Debug("send: breaker failure not recorded",
			u.logger.Str("id", in.ID),
			u.logger.Str("node", in.NodePath),
			u.logger.Err(err))
	}
	// §51.9: незасчитанное здоровье узла (открытие breaker'а после серии) —
	// след решения на debug.
	u.logger.Debug("send: recorded upstream failure for breaker",
		u.logger.Str("id", in.ID),
		u.logger.Str("node", in.NodePath),
		u.logger.Int("status", int(rec.Status)),
		u.logger.Str("reason", rec.Reason))
}

// excuseOutcome — учёт исхода, прощённого флагом узла (voteExcused): счёт
// отказов не трогается, но если breaker половинчато открыт — закрывается
// (§119.4). Без этого пробный запрос с прощённым исходом не записывал ни успех,
// ни отказ, и breaker оставался в half_open, отбивая весь трафик узла 503 до
// истечения ключа — найдено на стенде §119: проба получила 500 от узла с флагом.
//
// Причины две и различаются однозначно: ответ пришёл (ошибки вызова нет) —
// это 500 по флагу §119.4; иначе — таймаут ответа по флагу §107.3.
func (u *SendUsecase) excuseOutcome(ctx context.Context, in SendInput, lastErr error, rec *domain.LogRecord) {
	what := "upstream 500"
	if lastErr != nil {
		what = "response timeout"
	}
	closed, err := u.cb.CloseHalfOpen(ctx, breakerKey(in.NodeID, in.NodePath))
	if err != nil {
		u.logger.Debug("send: "+what+" not counted by node setting, half-open check failed",
			u.logger.Str("id", in.ID),
			u.logger.Str("node", in.NodePath),
			u.logger.Err(err))
		return
	}
	u.logger.Debug("send: "+what+" not counted by node setting",
		u.logger.Str("id", in.ID),
		u.logger.Str("node", in.NodePath),
		u.logger.Int("status", int(rec.Status)),
		u.logger.Int("duration_ms", int(rec.Duration)),
		u.logger.Any("half_open_probe_closed", closed))
}

// breakerOpenBody — тело ответа клиенту, которого отбила открытая защита
// узла (§119.5). Текст совпадает с SendOutput.Error этой ветки.
const breakerOpenBody = `{"error":"circuit breaker open"}`

// breakerOpenHeaders — заголовки ответа открытой защиты (§119.5): JSON-тип тела
// и Retry-After — остаток паузы до пробного запроса. Не прочитали состояние
// (Redis) — тело остаётся, а Retry-After нет: выдуманное число хуже никакого.
func (u *SendUsecase) breakerOpenHeaders(ctx context.Context, in SendInput) map[string]string {
	h := map[string]string{"Content-Type": "application/json; charset=utf-8"}
	left, err := u.cb.RetryAfter(ctx, breakerKey(in.NodeID, in.NodePath))
	if err != nil {
		u.logger.Debug("send: breaker cooldown not read, Retry-After omitted",
			u.logger.Str("id", in.ID),
			u.logger.Str("node", in.NodePath),
			u.logger.Err(err))
		return h
	}
	secs := retryAfterSeconds(left)
	h["Retry-After"] = strconv.Itoa(secs)
	u.logger.Debug("send: circuit breaker open, Retry-After set",
		u.logger.Str("id", in.ID),
		u.logger.Str("node", in.NodePath),
		u.logger.Int("cooldown_left_ms", int(left.Milliseconds())),
		u.logger.Int("retry_after_sec", secs))
	return h
}

// retryAfterSeconds — остаток паузы в целых секундах для Retry-After:
// округление вверх (раньше срока проба не пройдёт), минимум 1 — пауза истекла
// или проба уже выдана, и повторять имеет смысл почти сразу, но не в ту же
// миллисекунду.
func retryAfterSeconds(left time.Duration) int {
	return max(int((left+time.Second-1)/time.Second), 1)
}

// failureReason — причина для лога и ответа клиенту, когда вызов не состоялся.
//
// Нормализуются два исхода (§81.2.1): смерть родительского контекста и
// собственный таймаут узла. Остальное возвращается текстом ошибки КАК ЕСТЬ.
//
// Важно понимать границу: этот текст — *url.Error от net/http, и он содержит
// адрес запроса («Post "https://host/path?query": dial tcp …»). У узлов с
// динамическим URL хвост собран из входящего запроса, то есть кусок входа всё
// ещё попадает в журнал. §81 нормализует только два самых частых исхода;
// сплошная санитизация текстов stdlib — отдельная работа, и до неё считать
// сырой текст безопасным нельзя.
//
// waitedMs — сколько фактически ждали; для отменённого вызова это единственная
// величина, которая что-то значит (сам таймаут узла к обрыву отношения не имеет).
func failureReason(ctx context.Context, err error, timeoutMs, waitedMs int32) string {
	switch {
	case ctx.Err() != nil:
		return domain.ReasonClientCanceled + ": waited " + itoa32(waitedMs) + " ms, no response"
	case errors.Is(err, context.DeadlineExceeded):
		return domain.ReasonUpstreamTimeout + ": " + itoa32(timeoutMs) + " ms"
	default:
		return err.Error()
	}
}

// itoa32 — форматирование без fmt: функция зовётся на каждую попытку.
//
// Через int64: у int32 отрицание MinInt32 остаётся отрицательным (переполнение),
// и наивный вариант вернул бы "-" вместо числа.
func itoa32(v int32) string {
	if v == 0 {
		return "0"
	}
	n := int64(v)
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
