package protocol

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func signRequest(req *http.Request, secret string, body []byte) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	req.Header.Set("X-NexusWork-Timestamp", ts)
	req.Header.Set("X-NexusWork-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
}

func TestManifestAndLiveness(t *testing.T) {
	srv := NewServer(ServerOptions{PublicBaseURL: "https://wecom-plugin.example.com"})

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/manifest.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /manifest.json, got %d", rec.Code)
	}
	var mf Manifest
	if err := json.Unmarshal(rec.Body.Bytes(), &mf); err != nil {
		t.Fatalf("unmarshal manifest failed: %v", err)
	}
	if mf.Key != PluginKey || mf.Runtime == nil || mf.Runtime.Type != "container" {
		t.Fatalf("unexpected manifest: %+v", mf)
	}
}

func TestHMACVerification(t *testing.T) {
	srv := NewServer(ServerOptions{SigningSecret: "my-secret"})
	body := []byte(`{"pluginKey":"wecom_notification","workspace":"rd","config":{}}`)

	req := httptest.NewRequest(http.MethodPost, "/health", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without signature, got %d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/health", bytes.NewReader(body))
	signRequest(req2, "my-secret", body)
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid signature, got %d: %s", rec2.Code, rec2.Body.String())
	}
}

func TestNotifyFiltersActionAndMCP(t *testing.T) {
	var sentCount atomic.Int32
	var receivedTypes []string
	mockWeCom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sentCount.Add(1)
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if mt, ok := payload["msgtype"].(string); ok {
			receivedTypes = append(receivedTypes, mt)
		}
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer mockWeCom.Close()

	srv := NewServer(ServerOptions{})

	// 1. /health 应触发 1 次测试消息
	healthBody, _ := json.Marshal(HealthRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		Instance:  "告警群",
		Config:    map[string]string{"webhookUrl": mockWeCom.URL + "?key=k1"},
	})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/health", bytes.NewReader(healthBody)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("unexpected health response: %d %s", rec.Code, rec.Body.String())
	}
	if sentCount.Load() != 1 {
		t.Fatalf("expected 1 webhook call after /health, got %d", sentCount.Load())
	}

	// 2. /notify 实体类型过滤未命中时跳过
	skipBody, _ := json.Marshal(NotifyRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		Message: NotifyMessage{
			EventType: "entity.released",
			Title:     "需求变更",
			Body:      "detail",
			Meta:      map[string]any{"entityTypeKey": "requirement"},
		},
		Config: map[string]string{
			"webhookUrl":        mockWeCom.URL + "?key=k1",
			"subscribedEvents":  "entity.released",
			"entityTypeFilters": "release",
		},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(skipBody)))
	if !strings.Contains(rec.Body.String(), "skipped_by_filter") || sentCount.Load() != 1 {
		t.Fatalf("expected skipped_by_filter, got %s (calls=%d)", rec.Body.String(), sentCount.Load())
	}

	// 3. /notify 命中 template_card + atAllEvents 应触发主卡片 + text 强提醒共 2 次请求
	sendBody, _ := json.Marshal(NotifyRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		Message: NotifyMessage{
			EventType:  "entity.released",
			EntityCode: "REL-100",
			Title:      "核心服务 v2.0 上线",
			Body:       "全量发布成功",
			URL:        "https://nexuswork.example.com/w/rd/entities/REL-100",
			Meta:       map[string]any{"entityTypeKey": "release"},
		},
		Config: map[string]string{
			"webhookUrl":        mockWeCom.URL + "?key=k1",
			"subscribedEvents":  "entity.released",
			"entityTypeFilters": "release",
			"messageStyle":      "template_card",
			"atAllEvents":       "entity.released",
		},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/notify", bytes.NewReader(sendBody)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"sent"`) || sentCount.Load() != 3 {
		t.Fatalf("expected sent with card+mention, got %d %s (calls=%d)", rec.Code, rec.Body.String(), sentCount.Load())
	}
	if len(receivedTypes) < 3 || receivedTypes[1] != "template_card" || receivedTypes[2] != "text" {
		t.Fatalf("unexpected msgtype sequence: %v", receivedTypes)
	}

	// 4. /action 手动播报进展
	actionBody, _ := json.Marshal(ActionRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		ActionKey: "push_entity_update",
		Entity: EntityContext{
			EntityCode:    "BUG-42",
			Title:         "修复回调超时",
			CurrentNodeID: "verifying",
			WebURL:        "https://nexuswork.example.com/w/rd/entities/BUG-42",
		},
		Params: map[string]string{"remark": "待测试回归"},
		Config: map[string]string{"webhookUrl": mockWeCom.URL + "?key=k1"},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/action", bytes.NewReader(actionBody)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) || sentCount.Load() != 4 {
		t.Fatalf("expected action ok, got %d %s (calls=%d)", rec.Code, rec.Body.String(), sentCount.Load())
	}

	// 5. /mcp-tool 权限开关保护
	mcpDenied, _ := json.Marshal(MCPToolRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		ToolName:  "send_group_notice",
		Entity:    EntityContext{EntityCode: "BUG-42"},
		Arguments: map[string]any{"title": "AI 修复播报", "content": "已提交修复补丁"},
		Config:    map[string]string{"webhookUrl": mockWeCom.URL + "?key=k1", "allowAgentNotify": "false"},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp-tool", bytes.NewReader(mcpDenied)))
	if !strings.Contains(rec.Body.String(), `"isError":true`) || sentCount.Load() != 4 {
		t.Fatalf("expected mcp denied, got %s", rec.Body.String())
	}

	mcpAllowed, _ := json.Marshal(MCPToolRequest{
		PluginKey: PluginKey,
		Workspace: "rd_default",
		ToolName:  "send_group_notice",
		Entity:    EntityContext{EntityCode: "BUG-42"},
		Arguments: map[string]any{"title": "AI 修复播报", "content": "已提交修复补丁", "mentioned_mobiles": "13900139000"},
		Config:    map[string]string{"webhookUrl": mockWeCom.URL + "?key=k1", "allowAgentNotify": "true"},
	})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp-tool", bytes.NewReader(mcpAllowed)))
	if !strings.Contains(rec.Body.String(), `"ok":true`) || sentCount.Load() != 6 {
		t.Fatalf("expected mcp allowed with mention, got %s (calls=%d)", rec.Body.String(), sentCount.Load())
	}
}
