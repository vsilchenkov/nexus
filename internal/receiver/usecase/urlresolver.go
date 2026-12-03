package usecase

import (
	"fmt"
	"net/url"
	"strings"

	"nexus/internal/domain"
	"nexus/internal/platform/logging"
	"nexus/internal/platform/rawquery"
)

// ResolveURL вычисляет фактический URL отправки и возвращает его + query-string
// без служебных параметров шины (§3.4 ТЗ).
//
//	urlMode=static:       target = node.TargetURL; query as-is.
//	urlMode=from_request: target = значение query-параметра node.URLParamName;
//	                      сам параметр вырезан из query.
func ResolveURL(node *domain.Node, incomingQuery url.Values) (target string, cleanQuery url.Values, err error) {
	switch node.URLMode {
	case domain.URLModeStatic:
		return node.TargetURL, cloneValues(incomingQuery), nil

	case domain.URLModeFromRequest:
		param := node.URLParamName
		raw := incomingQuery.Get(param)
		if raw == "" {
			return "", nil, fmt.Errorf("%w: %s", domain.ErrURLParamRequired, param)
		}
		parsed, ok := domain.AbsoluteHTTPURL(raw)
		if !ok {
			return "", nil, fmt.Errorf("%w: %s", domain.ErrURLInvalid, raw)
		}
		if !domain.HostAllowed(parsed.Host, node.URLAllowedHosts) {
			return "", nil, fmt.Errorf("%w: %s", domain.ErrURLNotAllowed, parsed.Host)
		}
		// Вырезаем служебный параметр.
		clean := cloneValues(incomingQuery)
		clean.Del(param)
		return raw, clean, nil

	default:
		return "", nil, fmt.Errorf("%w: %q", domain.ErrNodeInvalidURLMode, node.URLMode)
	}
}

// ForwardQuery — строка запроса, которая уходит получателю (§119.2): строка
// клиента как пришла, без служебных параметров шины, с percent-кодированием
// только недопустимых в URI байтов (rawquery.Sanitize).
//
// Служебные — те же, что вырезались всегда (§78.7): url_param_name при
// from_request (§3.4) и поле исходящей динамической авторизации при источнике
// query (§41). __replay_of и входящая query-креда (§41.6) — параметры клиента,
// они остаются. Имена сравниваются в раскодированном виде, как их видит
// url.ParseQuery, поэтому разобранный вид результата совпадает с прежним
// cleanQuery — шаблон §83 и получатель видят одни и те же параметры.
//
// Одна функция для sync, async и dry-run: иначе тест конфига (§55) показывал бы
// не ту строку, что уходит боевому трафику.
func ForwardQuery(node *domain.Node, raw string) string {
	return rawquery.Sanitize(rawquery.Without(raw, serviceQueryParams(node)...))
}

// serviceQueryParams — имена служебных параметров узла в строке запроса.
func serviceQueryParams(node *domain.Node) []string {
	var names []string
	if node.URLMode == domain.URLModeFromRequest && node.URLParamName != "" {
		names = append(names, node.URLParamName)
	}
	if node.AuthType.IsDynamic() && node.AuthDynamicSource == domain.AuthDynSourceQuery && node.AuthDynamicField != "" {
		names = append(names, node.AuthDynamicField)
	}
	return names
}

// logForwardQuery — Debug о том, что строка запроса для получателя отличается
// от строки клиента (§119.2, §51.9): вырезан служебный параметр или
// закодированы недопустимые в URI байты. Молчит, когда строка ушла как пришла.
// Значений нет — в query бывают креды: только имена служебных параметров узла
// и длины строк.
func logForwardQuery(logger logging.Logger, op string, node *domain.Node, raw, fwd string) {
	if raw == fwd {
		return
	}
	logger.Debug(op+": client query adjusted for upstream",
		logger.Str("node", node.Path),
		logger.Str("node_id", node.ID),
		logger.Str("service_params", strings.Join(serviceQueryParams(node), ",")),
		logger.Int("client_len", len(raw)),
		logger.Int("forward_len", len(fwd)))
}

// AppendPathSuffix приклеивает remainder (хвост входящего пути, §39 path-passthrough)
// к целевому URL, сохраняя его query-часть. Использует (*url.URL).JoinPath:
// он корректно кодирует сегменты и резолвит «.»/«..» — клиент не может через
// «../» выйти за пределы базового пути target_url. Применяется и к static, и к
// from_request URL (хвост клеится к любому резолвнутому адресу).
func AppendPathSuffix(target, remainder string) string {
	if remainder == "" {
		return target
	}
	u, err := url.Parse(target)
	if err != nil {
		return target
	}
	return u.JoinPath(remainder).String()
}

func cloneValues(v url.Values) url.Values {
	out := make(url.Values, len(v))
	for k, vv := range v {
		out[k] = append([]string(nil), vv...)
	}
	return out
}
