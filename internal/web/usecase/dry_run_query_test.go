package usecase

import (
	"context"
	"encoding/json"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nexus/internal/domain"
	senderv1 "nexus/proto/sender/v1"
)

// TestDryRun_QueryLikeReceiver — §119.3: тест конфига собирает адрес тем же
// ForwardQuery, что боевой Receiver. Параметры приходят парами, поэтому строку
// собирает EncodeValues так, как её прислал бы аккуратный клиент: пробел — %20,
// а не «+», на который 1С отвечает 500 (жалоба MCP, §119.1). Красный на коде до
// §119: appendQueryToURL пересобирал строку url.Values.Encode().
func TestDryRun_QueryLikeReceiver(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		mut   func(*domain.Node)
		query url.Values
		want  string
	}{
		{"отбор OData из жалобы: пробел — %20", nil,
			url.Values{"$filter": {"Code eq 'NEXUS-TEST-20261203-184127'"}, "$format": {"json"}},
			"https://example.com/hook?%24filter=Code%20eq%20%27NEXUS-TEST-20261203-184127%27&%24format=json"},
		{"query target_url сохраняется побайтно", func(n *domain.Node) {
			n.TargetURL = "https://example.com/hook?$format=json"
		}, url.Values{"$top": {"1"}}, "https://example.com/hook?$format=json&%24top=1"},
		{"from_request: url_base вырезан", func(n *domain.Node) {
			n.URLMode, n.URLParamName = domain.URLModeFromRequest, "url_base"
		}, url.Values{"url_base": {"https://api.partner.com/hook"}, "q": {"a b"}},
			"https://api.partner.com/hook?q=a%20b"},
		{"динамическая авторизация из query вырезана", func(n *domain.Node) {
			n.AuthType, n.AuthDynamicSource, n.AuthDynamicField =
				domain.AuthTypeTokenFromRequest, domain.AuthDynSourceQuery, "Bearer"
		}, url.Values{"Bearer": {"eyJ.jwt"}, "q": {"a b"}}, "https://example.com/hook?q=a%20b"},
		{"без параметров — без «?»", nil, url.Values{}, "https://example.com/hook"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sender := &stubSender{resp: &senderv1.SendResponse{StatusCode: 200}}
			uc, _ := newDryRunUCWithSender(sender, nil)
			n := dryRunNode()
			if tt.mut != nil {
				tt.mut(n)
			}
			req := dryRunReq(n, false)
			req.Query = tt.query

			rep, err := uc.Run(context.Background(), SystemActor(), req)

			require.NoError(t, err)
			require.True(t, rep.OK, "steps=%+v", rep.Steps)
			assert.Equal(t, tt.want, stepOf(t, rep, "url.resolve").Message, "адрес в отчёте")
			require.NotNil(t, sender.got, "реальный режим обязан дойти до Sender'а")
			assert.Equal(t, tt.want, sender.got.GetTargetUrl(), "адрес реального вызова")
		})
	}
}

// TestDryRun_AutofilledQueryCredentialMaskedInPlace — §55.6 и §119.3: входящая
// креда, автоподставленная в query, в отчёте маскируется на месте, а остальная
// строка та же, что уходит получателю. В реальный вызов креда уходит как есть
// (§41.6: входящая query-креда — параметр клиента, шина её не вырезает).
func TestDryRun_AutofilledQueryCredentialMaskedInPlace(t *testing.T) {
	t.Parallel()

	const secret = "s3cr3t-token"
	sender := &stubSender{resp: &senderv1.SendResponse{StatusCode: 200}}
	uc, _ := newDryRunUCWithSender(sender, nil)
	n := dryRunNode()
	n.IncomingAuthType = domain.IncomingAuthTypeToken
	n.IncomingAuthCredentials = secret
	n.IncomingAuthDynamicSource = domain.IncomingAuthSourceQuery
	n.IncomingAuthDynamicField = "apikey"
	req := dryRunReq(n, false)
	req.Query = url.Values{"q": {"a b"}}

	rep, err := uc.Run(context.Background(), SystemActor(), req)

	require.NoError(t, err)
	require.True(t, rep.OK, "steps=%+v", rep.Steps)
	assert.Equal(t, "https://example.com/hook?apikey=***&q=a%20b", stepOf(t, rep, "url.resolve").Message)
	require.NotNil(t, sender.got)
	assert.Equal(t, "https://example.com/hook?apikey="+secret+"&q=a%20b", sender.got.GetTargetUrl())
	blob, err := json.Marshal(rep)
	require.NoError(t, err)
	assert.NotContains(t, string(blob), secret, "креда не утекает в отчёт")
}
