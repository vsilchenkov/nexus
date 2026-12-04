// Операции над сырой строкой запроса без её пересборки (ТЗ §119.3).
//
// URLSearchParams.toString() пересобирает строку: пробел становится «+», «$»,
// «'», «(», «)» — %XX, «?wsdl» — «wsdl=». Часть получателей (1С) читает «+»
// буквально и отвечает 500, поэтому окно повтора показывает и отправляет
// параметры оригинала как есть. Алгоритм тот же, что у rawquery.Without на
// бэкенде (internal/platform/rawquery).

// decodeName — имя пары seg (до первого «=»), раскодированное так же, как его
// видит url.ParseQuery («+» — пробел); null, если имя не раскодировать.
function decodeName(seg: string): string | null {
  const eq = seg.indexOf("=");
  const name = eq < 0 ? seg : seg.slice(0, eq);
  try {
    return decodeURIComponent(name.replace(/\+/g, " "));
  } catch {
    return null;
  }
}

// withoutParam — строка raw без пар, чьё раскодированное имя равно key (все
// вхождения). Пара, имя которой не раскодировать, остаётся; если удалять
// нечего, возвращается та же строка побайтно, включая пустые сегменты.
export function withoutParam(raw: string, key: string): string {
  if (!raw) return raw;
  const segs = raw.split("&");
  const kept = segs.filter((seg) => decodeName(seg) !== key);
  return kept.length === segs.length ? raw : kept.join("&");
}
