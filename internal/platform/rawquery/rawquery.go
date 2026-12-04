// Package rawquery — операции над сырой строкой запроса (URL.RawQuery) без её
// пересборки (§119.2).
//
// url.Values.Encode() пересобирает строку целиком: сортирует ключи, кодирует
// пробел как «+», а «$», «'», «(», «)» — как %XX, превращает «?wsdl» в «wsdl=».
// Разбор url.ParseQuery вдобавок молча теряет пары с «;» и с битым «%». Часть
// получателей (1С) читает «+» буквально, и запрос клиента доходил до них другим
// (боевой инцидент MCP 03.12.2026, §119.1).
//
// Функции пакета меняют только то, что обязаны: удаляют или добавляют пары
// целиком и кодируют байты, которых не может быть в URI. Остальные байты строки
// остаются такими, какими их прислал клиент.
package rawquery

import (
	"net/url"
	"slices"
	"strings"
)

// upperhex — цифры percent-кодирования (RFC 3986 рекомендует верхний регистр,
// так же кодирует и net/url).
const upperhex = "0123456789ABCDEF"

// Without возвращает raw без пар, чьё раскодированное имя совпадает с одним из
// keys. Удаляются все вхождения — семантика url.Values.Del; имя сравнивается
// так же, как его увидел бы url.ParseQuery («url%5Fbase» — это «url_base»).
//
// Пара, имя которой не раскодировать, остаётся как есть: url.ParseQuery её тоже
// не видит, значит служебной она быть не может. Если удалять нечего,
// возвращается та же строка побайтно, включая пустые сегменты.
func Without(raw string, keys ...string) string {
	if raw == "" || len(keys) == 0 {
		return raw
	}
	kept := make([]string, 0, strings.Count(raw, "&")+1)
	dropped := false
	for seg := range strings.SplitSeq(raw, "&") {
		if nameIn(seg, keys) {
			dropped = true
			continue
		}
		kept = append(kept, seg)
	}
	if !dropped {
		return raw
	}
	return strings.Join(kept, "&")
}

// With возвращает raw, где пара key задана заново: прежние вхождения удаляются
// (Without), новая пара key=value добавляется в конец. Имя и значение
// кодируются по RFC 3986: пробел — %20, а не «+».
func With(raw, key, value string) string {
	return Join(Without(raw, key), escape(key)+"="+escape(value))
}

// Join склеивает две строки запроса через «&»; пустая сторона не даёт лишнего
// разделителя.
func Join(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "&" + b
}

// AppendTo добавляет raw к query целевого URL. Собственный query target
// сохраняется побайтно (§119.2: «$format=json» в target_url узла не становится
// «%24format=json»), raw идёт после него через «&».
//
// Пустая raw — target возвращается как есть. Невалидный target тоже
// возвращается как есть, как и у прежнего appendQuery: адрес узла валидируется
// при сохранении, а адрес from_request — в ResolveURL.
func AppendTo(target, raw string) string {
	if raw == "" {
		return target
	}
	u, err := url.Parse(target)
	if err != nil {
		return target
	}
	u.RawQuery = Join(u.RawQuery, raw)
	return u.String()
}

// Sanitize percent-кодирует байты, которых не может быть в query URI
// (RFC 3986): управляющие, пробел, не-ASCII и " # < > \ ^ ` { | }. Всё
// остальное, включая «%», «+», «'», «$», «;», «(», «)», не трогается — это
// выбор клиента, и получатель должен увидеть его как есть.
//
// «#» обязателен: Sender разбирает целевой URL через url.Parse, и сырой «#»
// обрезал бы строку как начало фрагмента. Не-ASCII кодируется так же, как его
// кодировал прежний url.Values.Encode (%D0%9C), — клиенты, присылающие
// кириллицу без кодирования, разницы не заметят. Функция идемпотентна; строка
// без таких байтов возвращается та же самая, без аллокаций.
func Sanitize(raw string) string {
	n := 0
	for i := range len(raw) {
		if mustEscape(raw[i]) {
			n++
		}
	}
	if n == 0 {
		return raw
	}
	var b strings.Builder
	b.Grow(len(raw) + 2*n)
	for i := range len(raw) {
		c := raw[i]
		if !mustEscape(c) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperhex[c>>4])
		b.WriteByte(upperhex[c&0x0f])
	}
	return b.String()
}

// MaskValues заменяет значение каждой пары key на mask, не трогая остальные
// байты строки: для показа URL, где креда видна быть не должна (§55.6). mask
// вставляется как есть.
func MaskValues(raw, key, mask string) string {
	if raw == "" {
		return raw
	}
	segs := strings.Split(raw, "&")
	changed := false
	for i, seg := range segs {
		if !nameIn(seg, []string{key}) {
			continue
		}
		name, _, _ := strings.Cut(seg, "=")
		segs[i] = name + "=" + mask
		changed = true
	}
	if !changed {
		return raw
	}
	return strings.Join(segs, "&")
}

// EncodeValues собирает строку из разобранных пар по RFC 3986: как
// url.Values.Encode (ключи по алфавиту), но пробел — %20, а не «+». Для мест,
// где у шины есть только пары, а не строка клиента (dry-run, §119.3).
//
// Замена «+» точна: Encode кодирует настоящий «+» как %2B, так что «+» в его
// выводе — всегда пробел.
func EncodeValues(q url.Values) string {
	return strings.ReplaceAll(q.Encode(), "+", "%20")
}

// nameIn — имя пары seg (до первого «=»), раскодированное как в
// url.ParseQuery, совпадает с одним из keys.
func nameIn(seg string, keys []string) bool {
	name, _, _ := strings.Cut(seg, "=")
	dec, err := url.QueryUnescape(name)
	if err != nil {
		return false
	}
	return slices.Contains(keys, dec)
}

// escape кодирует имя или значение по RFC 3986 (пробел — %20).
func escape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// mustEscape — байт недопустим в query URI и кодируется Sanitize.
func mustEscape(c byte) bool {
	if c <= ' ' || c >= 0x7f {
		return true
	}
	switch c {
	case '"', '#', '<', '>', '\\', '^', '`', '{', '|', '}':
		return true
	}
	return false
}
