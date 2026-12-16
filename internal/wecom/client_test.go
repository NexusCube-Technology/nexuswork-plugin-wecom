package wecom

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRedactAndPayloadBuilders(t *testing.T) {
	redacted := RedactWebhookURL("https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=secret-key-999")
	if strings.Contains(redacted, "secret-key-999") {
		t.Fatalf("redacted url leaked key: %s", redacted)
	}

	// Markdown 模式应包含颜色标签与链接
	md := BuildPrimaryPayload(SendOptions{Style: "markdown"}, Message{
		Title:     "线上缺陷上报",
		BadgeText: "[缺陷告警]",
		BadgeTone: "warning",
		Markdown:  "支付接口偶发 502",
		ActionURL: "https://nexuswork.example.com/w/rd/entities/BUG-9",
		Fields:    []KeyValue{{Key: "工作空间", Value: "研发空间"}},
	})
	if md["msgtype"] != "markdown" {
		t.Fatalf("expected markdown, got %v", md["msgtype"])
	}
	content := md["markdown"].(map[string]any)["content"].(string)
	if !strings.Contains(content, `<font color="warning">[缺陷告警]</font>`) {
		t.Fatalf("expected warning badge in markdown: %s", content)
	}

	// template_card 模式应生成标准 text_notice 卡片
	tc := BuildPrimaryPayload(SendOptions{Style: "template_card"}, Message{
		Title:     "发布单上线成功",
		Subtitle:  "研发空间 · REL-20",
		Summary:   "所有环境已验证通过",
		ActionURL: "https://nexuswork.example.com/w/rd/entities/REL-20",
		Fields:    []KeyValue{{Key: "事项编号", Value: "REL-20"}},
	})
	if tc["msgtype"] != "template_card" {
		t.Fatalf("expected template_card, got %v", tc["msgtype"])
	}
	card := tc["template_card"].(map[string]any)
	if card["card_type"] != "text_notice" {
		t.Fatalf("expected text_notice card_type, got %v", card["card_type"])
	}
}

func TestClientSendWithMentionAndError(t *testing.T) {
	var payloads []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		payloads = append(payloads, body)
		if r.URL.Query().Get("fail") == "1" {
			_, _ = w.Write([]byte(`{"errcode":93000,"errmsg":"invalid webhook url"}`))
			return
		}
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	c := NewClient(5 * time.Second)
	err := c.Send(context.Background(), SendOptions{
		WebhookURL:          srv.URL + "?key=abc",
		Style:               "template_card",
		MentionedMobileList: []string{"13800138000"},
		IsAtAll:             true,
	}, Message{
		Title:     "审批超时提醒",
		Summary:   "请尽快审批",
		ActionURL: "https://nexuswork.example.com/w/rd/decisions",
	})
	if err != nil {
		t.Fatalf("expected send success, got %v", err)
	}
	if len(payloads) != 2 {
		t.Fatalf("expected 2 webhook calls (card + mention text), got %d", len(payloads))
	}
	if payloads[0]["msgtype"] != "template_card" || payloads[1]["msgtype"] != "text" {
		t.Fatalf("unexpected msgtypes: %v, %v", payloads[0]["msgtype"], payloads[1]["msgtype"])
	}

	err = c.Send(context.Background(), SendOptions{
		WebhookURL: srv.URL + "?key=bad&fail=1",
	}, Message{Title: "fail"})
	if err == nil || !strings.Contains(err.Error(), "Webhook key 无效") {
		t.Fatalf("expected humanized 93000 error, got %v", err)
	}
}
