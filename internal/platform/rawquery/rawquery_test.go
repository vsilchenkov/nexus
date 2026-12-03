package rawquery_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nexus/internal/platform/rawquery"
)

// Строки из боевой жалобы MCP 03.12.2026 (§119.1) и из таблицы §119.2.
const (
	// complaintQuery — запрос с меткой из жалобы: 1С отвечала 500, потому что
	// шина отправляла «Code+eq+…» вместо «Code%20eq%20…».
	complaintQuery = "$filter=Code%20eq%20'NEXUS-TEST-20261203-184127'&$select=Code&$format=json"
	// complaintTarget — адрес публикации 1С из жалобы (Catalog_Услуги).
	complaintTarget = "http://load.vz78.vozovoz.ru/vika_lrn/odata/standard.odata/" +
		"Catalog_%D0%A3%D1%81%D0%BB%D1%83%D0%B3%D0%B8"
	// guidTarget — путь со скобками и апострофами: такой 1С принимает (бой, 200).
	guidTarget = "http://load.vz78.vozovoz.ru/vika_lrn/odata/standard.odata/" +
		"Catalog_%D0%A0%D0%B5%D0%B9%D1%81%D1%8B%28guid%277333fb7f-ea5c-11f1-9030-9e69507ca4e5%27%29"
	// substringofQuery — отбор с кириллицей, запятой и пробелом (vika_dev5).
	substringofQuery = "$filter=substringof('%D0%9C%D0%BE%D1%82%D0%B8%D0%B2%D0%B0%D1%86%D0%B8%D1%8F_%D0%A1%D0%9F'," +
		"%20%D0%98%D0%BC%D1%8F)&$format=json"
)

// TestAppendTo_SpecTable — строки таблицы §119.2 «Строка клиента → Стало»:
// получатель видит строку клиента побайтно, query target_url — как в узле.
func TestAppendTo_SpecTable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target string
		raw    string
		want   string
	}{
		{"запрос из жалобы MCP", complaintTarget, complaintQuery, complaintTarget + "?" + complaintQuery},
		{"путь со скобками и апострофами", guidTarget, "$format=json", guidTarget + "?$format=json"},
		{"substringof с кириллицей", "http://dev.vz78.vozovoz.ru/vika_dev5/odata/standard.odata/Catalog_X",
			substringofQuery, "http://dev.vz78.vozovoz.ru/vika_dev5/odata/standard.odata/Catalog_X?" + substringofQuery},
		{"порядок параметров сохраняется", "http://h/p", "b=2&a=1", "http://h/p?b=2&a=1"},
		{"пара без значения (?wsdl)", "http://h/ws", "wsdl", "http://h/ws?wsdl"},
		{"$expand с «;» не теряется", "http://h/odata", "$expand=X($select=a;$top=1)",
			"http://h/odata?$expand=X($select=a;$top=1)"},
		{"query target_url сохраняется побайтно", "http://h/vika_lrn?$format=json", "a=1",
			"http://h/vika_lrn?$format=json&a=1"},
		{"кириллица без кодирования — как прежний Encode", "http://h/p", "q=Москва",
			"http://h/p?q=%D0%9C%D0%BE%D1%81%D0%BA%D0%B2%D0%B0"},
		{"плюс клиента остаётся плюсом", "http://h/p", "a=1+2", "http://h/p?a=1+2"},
		{"фрагмент target остаётся в конце", "http://h/p#frag", "a=1", "http://h/p?a=1#frag"},
		{"пустая строка — target как есть", "http://h/p?x=1", "", "http://h/p?x=1"},
		{"невалидный target — как есть", "http://[::1", "a=1", "http://[::1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, rawquery.AppendTo(tt.target, rawquery.Sanitize(tt.raw)))
		})
	}
}

// TestSanitize_CyrillicMatchesLegacyEncode — клиенты, присылающие кириллицу без
// кодирования, получают те же байты, что давал прежний url.Values.Encode.
func TestSanitize_CyrillicMatchesLegacyEncode(t *testing.T) {
	t.Parallel()
	assert.Equal(t, url.Values{"q": {"Москва"}}.Encode(), rawquery.Sanitize("q=Москва"))
}

func TestSanitize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"запрос из жалобы — без изменений", complaintQuery, complaintQuery},
		{"substringof — без изменений", substringofQuery, substringofQuery},
		{"пробел и решётка кодируются", "a=b c#d", "a=b%20c%23d"},
		{"битый процент остаётся", "a=100%", "a=100%"},
		{"«;», скобки, апостроф, доллар не трогаются", "$expand=X($select=a;$top=1)&f='x'",
			"$expand=X($select=a;$top=1)&f='x'"},
		{"управляющие байты и DEL", "a=\x01\x7f", "a=%01%7F"},
		{"запрещённые знаки", "a=\"<>\\^`{|}", "a=%22%3C%3E%5C%5E%60%7B%7C%7D"},
		{"пустая строка", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, rawquery.Sanitize(tt.raw))
		})
	}
}

func TestWithout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		keys []string
		want string
	}{
		{"служебный url_base вырезается, остальное побайтно",
			"$filter=Code%20eq%20'A'&url_base=https%3A%2F%2Fh%2Fp&$select=Code", []string{"url_base"},
			"$filter=Code%20eq%20'A'&$select=Code"},
		{"имя сравнивается раскодированным", "url%5Fbase=x&a=1", []string{"url_base"}, "a=1"},
		{"все вхождения", "token=1&a=2&token=3", []string{"token"}, "a=2"},
		{"пара без значения", "token&a=1", []string{"token"}, "a=1"},
		{"несколько ключей сразу", "url_base=x&token=y&a=1", []string{"url_base", "token"}, "a=1"},
		{"удалять нечего — та же строка с пустыми сегментами", "a=1&&b=2", []string{"x"}, "a=1&&b=2"},
		{"нераскодируемое имя остаётся", "%zz=1&token=2", []string{"token"}, "%zz=1"},
		{"значение с «;» у служебного имени вырезается", "token=a;b&x=1", []string{"token"}, "x=1"},
		{"всё вырезано — пусто", "token=1", []string{"token"}, ""},
		{"«+» в имени — пробел, как у ParseQuery", "url+base=x&a=1", []string{"url base"}, "a=1"},
		{"__replay_of не путается с похожим именем", "__replay_of=1&__replay_ofx=2", []string{"__replay_of"},
			"__replay_ofx=2"},
		{"без ключей — как есть", "a=1", nil, "a=1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, rawquery.Without(tt.raw, tt.keys...))
		})
	}
}

func TestWith(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		raw        string
		key, value string
		want       string
	}{
		{"прежний __replay_of заменяется, новый — в конце",
			"__replay_of=old&" + complaintQuery, "__replay_of", "new", complaintQuery + "&__replay_of=new"},
		{"пробел — %20, плюс — %2B", "", "token", "a b+c", "token=a%20b%2Bc"},
		{"добавление к непустой строке", "a=1", "key", "x", "a=1&key=x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, rawquery.With(tt.raw, tt.key, tt.value))
		})
	}
}

func TestJoin(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "a=1&b=2", rawquery.Join("a=1", "b=2"))
	assert.Equal(t, "b=2", rawquery.Join("", "b=2"))
	assert.Equal(t, "a=1", rawquery.Join("a=1", ""))
	assert.Empty(t, rawquery.Join("", ""))
}

func TestMaskValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"значение маскируется на месте", "token=secret&" + complaintQuery, "token=***&" + complaintQuery},
		{"все вхождения", "token=1&a=2&token=3", "token=***&a=2&token=***"},
		{"пары нет — та же строка", complaintQuery, complaintQuery},
		{"пустая строка", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, rawquery.MaskValues(tt.raw, "token", "***"))
		})
	}
}

func TestEncodeValues(t *testing.T) {
	t.Parallel()
	q := url.Values{"$filter": {"Code eq 'A'"}, "plus": {"a+b"}}
	assert.Equal(t, "%24filter=Code%20eq%20%27A%27&plus=a%2Bb", rawquery.EncodeValues(q))
	assert.Empty(t, rawquery.EncodeValues(nil))
}

// FuzzWithout — разобранный вид результата совпадает с разобранным видом
// входа без удалённого ключа: шаблон ответа §83 и получатель видят одни и те
// же параметры (§119.3).
func FuzzWithout(f *testing.F) {
	f.Add(complaintQuery+"&url_base=x", "url_base")
	f.Add("token=a;b&x=1", "token")
	f.Add("%zz=1&token=2&&", "token")
	f.Add("url%5Fbase=x&a=1+2", "url_base")
	f.Fuzz(func(t *testing.T, raw, key string) {
		out := rawquery.Without(raw, key)

		want, _ := url.ParseQuery(raw) // ошибка не важна: частичный разбор — семантика URL.Query()
		want.Del(key)
		got, _ := url.ParseQuery(out) // см. выше
		assert.Equal(t, want, got)
		if out != raw {
			assert.Less(t, len(out), len(raw), "Without только удаляет пары")
		}
	})
}

// FuzzSanitize — результат идемпотентен, не содержит недопустимых байтов,
// переживает url.Parse без усечения (нет фрагмента) и разбирается в те же
// пары, что и исходная строка.
func FuzzSanitize(f *testing.F) {
	f.Add(complaintQuery)
	f.Add(substringofQuery)
	f.Add("q=Москва&a=b c#d")
	f.Add("a=100%&\x01=\x7f&\"<>\\^`{|}")
	f.Fuzz(func(t *testing.T, raw string) {
		out := rawquery.Sanitize(raw)
		assert.Equal(t, out, rawquery.Sanitize(out), "Sanitize идемпотентна")
		for i := range len(out) {
			c := out[i]
			assert.Truef(t, c > ' ' && c < 0x7f && !strings.ContainsRune("\"#<>\\^`{|}", rune(c)),
				"байт %q не должен остаться после Sanitize", c)
		}

		u, err := url.Parse("http://h/p?" + out)
		require.NoError(t, err)
		assert.Equal(t, out, u.RawQuery)
		assert.Empty(t, u.Fragment)

		want, _ := url.ParseQuery(raw) // ошибка не важна: частичный разбор — семантика URL.Query()
		got, _ := url.ParseQuery(out)  // см. выше
		assert.Equal(t, want, got)
	})
}
