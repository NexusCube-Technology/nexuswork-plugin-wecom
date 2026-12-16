package wecom

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultTimeout       = 8 * time.Second
	maxResponseBodySize  = 64 * 1024
	maxMarkdownByteLimit = 3800 // 预留安全余量，避免超出企业微信 4096 字节上限
)

// Client 企业微信群机器人 HTTP 客户端
type Client struct {
	httpClient *http.Client
}

// NewClient 创建带显式超时的企业微信客户端
func NewClient(timeout time.Duration) *Client {
	if timeout <= 0 || timeout > 10*time.Second {
		timeout = defaultTimeout
	}
	return &Client{
		httpClient: &http.Client{Timeout: timeout},
	}
}

// SendOptions 单次推送选项
type SendOptions struct {
	WebhookURL          string
	Style               string   // markdown | template_card
	MentionedList       []string // 企业微信成员 userid 列表（支持 "@all"）
	MentionedMobileList []string // 企业微信绑定手机号列表（支持 "@all"）
	IsAtAll             bool     // 是否 @所有人
}

// KeyValue 模板卡片键值对展示项
type KeyValue struct {
	Key   string
	Value string
}

// Message 待发送的规范化通知消息
type Message struct {
	Title       string
	Subtitle    string
	BadgeText   string
	BadgeTone   string // info | warning | comment
	Markdown    string
	Summary     string
	ActionTitle string
	ActionURL   string
	Fields      []KeyValue
}

type wecomAPIResponse struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

// ValidateWebhookURL 校验企业微信群机器人 Webhook 地址
func ValidateWebhookURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("请先填写企业微信群机器人 Webhook 地址")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("企业微信 Webhook 地址格式无效，必须以 http:// 或 https:// 开头")
	}
	return parsed, nil
}

// RedactWebhookURL 对 Webhook 地址中的敏感 key 参数进行脱敏
func RedactWebhookURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "[INVALID_URL]"
	}
	q := parsed.Query()
	for _, k := range []string{"key", "token", "secret"} {
		if q.Has(k) {
			q.Set(k, "[REDACTED]")
		}
	}
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

// BuildPrimaryPayload 构造主消息载荷（markdown 或 template_card）
func BuildPrimaryPayload(opts SendOptions, msg Message) map[string]any {
	title := strings.TrimSpace(msg.Title)
	if title == "" {
		title = "NexusWork 协同通知"
	}
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	actionURL := strings.TrimSpace(msg.ActionURL)

	// template_card 模式且存在合法跳转链接时使用企业微信文本通知型模板卡片
	if style == "template_card" && actionURL != "" {
		card := map[string]any{
			"card_type": "text_notice",
			"source": map[string]any{
				"desc":       "NexusWork 人机协同",
				"desc_color": 0,
			},
			"main_title": map[string]any{
				"title": truncateRunes(title, 36),
				"desc":  truncateRunes(strings.TrimSpace(msg.Subtitle), 44),
			},
			"card_action": map[string]any{
				"type": 1,
				"url":  actionURL,
			},
		}
		if summary := strings.TrimSpace(msg.Summary); summary != "" {
			card["sub_title_text"] = truncateRunes(summary, 110)
		}
		if len(msg.Fields) > 0 {
			list := make([]map[string]any, 0, min(len(msg.Fields), 6))
			for _, f := range msg.Fields {
				if len(list) >= 6 {
					break
				}
				if strings.TrimSpace(f.Key) == "" || strings.TrimSpace(f.Value) == "" {
					continue
				}
				list = append(list, map[string]any{
					"keyname": truncateRunes(f.Key, 10),
					"value":   truncateRunes(f.Value, 32),
				})
			}
			if len(list) > 0 {
				card["horizontal_content_list"] = list
			}
		}
		btnTitle := strings.TrimSpace(msg.ActionTitle)
		if btnTitle == "" {
			btnTitle = "前往 NexusWork 查看"
		}
		card["jump_list"] = []map[string]any{
			{
				"type":  1,
				"title": truncateRunes(btnTitle, 18),
				"url":   actionURL,
			},
		}
		return map[string]any{
			"msgtype":       "template_card",
			"template_card": card,
		}
	}

	// 默认 Markdown 模式（支持企业微信原生色彩高亮与直达链接）
	var sb strings.Builder
	tone := strings.TrimSpace(msg.BadgeTone)
	if tone == "" {
		tone = "info"
	}
	if badge := strings.TrimSpace(msg.BadgeText); badge != "" {
		fmt.Fprintf(&sb, "### <font color=\"%s\">%s</font> %s\n", tone, badge, title)
	} else {
		fmt.Fprintf(&sb, "### %s\n", title)
	}
	if len(msg.Fields) > 0 {
		for _, f := range msg.Fields {
			if strings.TrimSpace(f.Key) != "" && strings.TrimSpace(f.Value) != "" {
				fmt.Fprintf(&sb, "> %s：<font color=\"comment\">%s</font>\n", f.Key, f.Value)
			}
		}
		sb.WriteString("\n")
	}
	if body := strings.TrimSpace(msg.Markdown); body != "" {
		sb.WriteString(body)
	}
	if actionURL != "" {
		btnTitle := strings.TrimSpace(msg.ActionTitle)
		if btnTitle == "" {
			btnTitle = "前往 NexusWork 查看"
		}
		fmt.Fprintf(&sb, "\n\n[%s](%s)", btnTitle, actionURL)
	}

	content := truncateUTF8Bytes(sb.String(), maxMarkdownByteLimit)
	return map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]any{
			"content": content,
		},
	}
}

// BuildMentionPayload 构造可选的 @ 提醒补充文本消息。
// 说明：企业微信群机器人仅 text 类型原生支持 mentioned_mobile_list 与 @all 强提醒。
func BuildMentionPayload(opts SendOptions, title string) (map[string]any, bool) {
	users := append([]string(nil), opts.MentionedList...)
	mobiles := append([]string(nil), opts.MentionedMobileList...)
	if opts.IsAtAll {
		if !containsFold(users, "@all") && !containsFold(mobiles, "@all") {
			users = append(users, "@all")
		}
	}
	if len(users) == 0 && len(mobiles) == 0 {
		return nil, false
	}
	textObj := map[string]any{
		"content": fmt.Sprintf("提醒关注：%s", truncateRunes(strings.TrimSpace(title), 60)),
	}
	if len(users) > 0 {
		textObj["mentioned_list"] = users
	}
	if len(mobiles) > 0 {
		textObj["mentioned_mobile_list"] = mobiles
	}
	return map[string]any{
		"msgtype": "text",
		"text":    textObj,
	}, true
}

// Send 向企业微信群机器人发送主消息，并在配置了定向 @ 提醒时自动发送提醒消息
func (c *Client) Send(ctx context.Context, opts SendOptions, msg Message) error {
	if _, err := ValidateWebhookURL(opts.WebhookURL); err != nil {
		return err
	}
	primary := BuildPrimaryPayload(opts, msg)
	if err := c.postJSON(ctx, opts.WebhookURL, primary); err != nil {
		return err
	}
	if mentionPayload, needMention := BuildMentionPayload(opts, msg.Title); needMention {
		if err := c.postJSON(ctx, opts.WebhookURL, mentionPayload); err != nil {
			return fmt.Errorf("主卡片已送达，但追加 @ 提醒失败：%w", err)
		}
	}
	return nil
}

func (c *Client) postJSON(ctx context.Context, webhookURL string, payload map[string]any) error {
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化企业微信消息失败：%w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(webhookURL), bytes.NewReader(rawBody))
	if err != nil {
		return fmt.Errorf("构建企业微信请求失败：%w", err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("调用企业微信 Webhook（%s）超时或网络不可达：%w", RedactWebhookURL(webhookURL), err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodySize))
	if err != nil {
		return fmt.Errorf("读取企业微信响应失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("企业微信 Webhook 返回异常 HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var apiResp wecomAPIResponse
	if err := json.Unmarshal(respBytes, &apiResp); err != nil {
		return fmt.Errorf("解析企业微信响应 JSON 失败：%w", err)
	}
	if apiResp.ErrCode != 0 {
		return fmt.Errorf("企业微信机器人拒绝消息（errcode=%d）：%s", apiResp.ErrCode, humanizeWeComError(apiResp.ErrCode, apiResp.ErrMsg))
	}
	return nil
}

func humanizeWeComError(code int, rawMsg string) string {
	switch code {
	case 93000:
		return fmt.Sprintf("Webhook key 无效或群机器人已被移除（原始信息：%s）", rawMsg)
	case 45009:
		return fmt.Sprintf("触发企业微信群机器人发送限流（每分钟上限 20 条，原始信息：%s）", rawMsg)
	case 40058:
		return fmt.Sprintf("消息正文超出企业微信长度限制或字段格式不合规（原始信息：%s）", rawMsg)
	default:
		return rawMsg
	}
}

func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-1]) + "…"
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	suffix := "\n\n> （正文过长，已自动截断，请点击链接查看完整内容）"
	limit := maxBytes - len(suffix)
	if limit <= 0 {
		return s[:maxBytes]
	}
	var out strings.Builder
	for _, r := range s {
		if out.Len()+len(string(r)) > limit {
			break
		}
		out.WriteRune(r)
	}
	return out.String() + suffix
}

func containsFold(list []string, target string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), target) {
			return true
		}
	}
	return false
}
