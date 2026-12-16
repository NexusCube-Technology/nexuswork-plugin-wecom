package protocol

import "strings"

const (
	PluginKey     = "wecom_notification"
	PluginVersion = "1.0.0"
)

// BuildManifest 构造符合 NexusWork HTTP Plugin Protocol v1 的完整插件清单
func BuildManifest(endpointURL string) Manifest {
	ep := strings.TrimRight(strings.TrimSpace(endpointURL), "/")
	if ep == "" {
		ep = "http://nexuswork-plugin-wecom:8080"
	}
	return Manifest{
		Key:           PluginKey,
		DisplayName:   "企业微信群机器人通知",
		Category:      "notification",
		CategoryLabel: "消息通知",
		Description:   "将待决策提醒、线上缺陷告警、发版上线喜报与人机接力事件实时推送至企业微信群，支持色彩 Markdown 与模板卡片双样式、定向 @ 成员/手机号提醒、手动播报与受控 AI MCP 工具。",
		Author:        "NexusWork Official",
		Version:       PluginVersion,
		HomepageURL:   "https://github.com/NexusCube-Technology/nexuswork-plugin-wecom",
		EndpointURL:   ep,
		Runtime: &RuntimeSpec{
			Type:        "container",
			Image:       "ghcr.io/nexuscube-technology/nexuswork-plugin-wecom:" + PluginVersion,
			Port:        8080,
			HealthPath:  "/healthz",
			CPULimit:    "200m",
			MemoryLimit: "128Mi",
		},
		Tags: []string{"企业微信", "WeCom", "群通知", "告警", "MCP"},
		Traits: []string{
			"notification",
			"action",
			"mcp_tool",
		},
		SupportsMultiInstance: true,
		ReadmeMarkdown: strings.TrimSpace(`
## 企业微信群机器人通知插件

将 NexusWork 的待决策提醒、决策超时告警、缺陷上报与上线喜报等关键事件实时推送到企业微信群聊，并支持在事项详情一键手动播报或按实例授权 AI 智能体发送阶段进展。

### 快速接入步骤
1. **添加企业微信群机器人**：在目标企业微信群右上角点击 **群设置 → 群机器人 → 添加机器人**，复制生成的 Webhook 地址（形如 ` + "`https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=...`" + `）。
2. **添加连接并测试**：在本插件管理页新增连接实例，填入 Webhook 地址与关注事件，点击 **「测试」** 确认群内收到测试消息即可生效。
3. **支持多群分流**：同一工作空间可添加多个企业微信机器人实例（如「开发告警群」「发版播报群」），分别按订阅事件与实体类型过滤推送。

### 高级能力与安全边界
- **双样式卡片**：默认使用带色彩高亮的 **Markdown**，也可在高级配置中切换为 **文本通知模板卡片（template_card）**。
- **定向 @ 强提醒**：配置 ` + "`mentionedMobileList`" + ` / ` + "`mentionedList`" + ` 或高优事件 ` + "`@all`" + ` 时，将在卡片送达后自动发送一条轻量提醒文本，确保企微客户端触发真实强提醒。
- **AI 受控播报**：` + "`send_group_notice`" + ` MCP 工具默认关闭，须管理员手动开启「允许智能体通过 MCP 向企微群发送播报」，且仅在实体处于 Agent 节点时放行。
`),
		ConfigSchema: []ConfigFieldSpec{
			{
				Key:         "webhookUrl",
				Label:       "企业微信群机器人 Webhook 地址",
				Type:        "url",
				Required:    true,
				Placeholder: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=xxxxxxxx",
				HelpText:    "在企业微信群设置 → 群机器人中获取（日志中自动脱敏 key 参数）",
			},
			{
				Key:          "subscribedEvents",
				Label:        "订阅通知事件（逗号分隔，* 表示全量）",
				Type:         "text",
				DefaultValue: "decision.raised,decision.overdue,bug.reported,entity.released",
				Placeholder:  "decision.raised,decision.overdue,bug.reported,entity.released",
				HelpText:     "仅向当前企业微信群推送命中列表的业务事件",
			},
			{
				Key:          "notifyAgentReportedBugs",
				Label:        "推送智能体测试/执行中上报的缺陷",
				Type:         "boolean",
				DefaultValue: "false",
				HelpText:     "默认关闭：仅推送人工或外部通道上报的缺陷，避免 AI 测试提报缺陷刷屏",
			},
			{
				Key:          "messageStyle",
				Label:        "消息卡片样式",
				Type:         "select",
				Advanced:     true,
				DefaultValue: "markdown",
				HelpText:     "Markdown 适合展示长文本摘要与色彩徽章；模板卡片适合紧凑的结构化通知（需消息带跳转链接）",
				Options: []ConfigFieldOption{
					{Value: "markdown", Label: "色彩 Markdown（推荐）"},
					{Value: "template_card", Label: "文本通知模板卡片（Template Card）"},
				},
			},
			{
				Key:         "entityTypeFilters",
				Label:       "限定实体类型（可选，逗号分隔，留空不限）",
				Type:        "text",
				Advanced:    true,
				Placeholder: "release,bug,requirement",
				HelpText:    "例如填 release 表示仅播报发布类事项的通知",
			},
			{
				Key:         "mentionedMobileList",
				Label:       "默认 @ 提醒手机号（可选，逗号分隔）",
				Type:        "text",
				Advanced:    true,
				Placeholder: "13800138000,13900139000",
				HelpText:    "推送消息后自动触发企微定向提醒（填企业微信成员绑定手机号）",
			},
			{
				Key:         "mentionedList",
				Label:       "默认 @ 提醒成员 UserID（可选，逗号分隔）",
				Type:        "text",
				Advanced:    true,
				Placeholder: "zhangsan,lisi",
				HelpText:    "企业微信通讯录成员账号（支持填 @all）",
			},
			{
				Key:         "atAllEvents",
				Label:       "触发 @所有人 的事件列表（可选，逗号分隔）",
				Type:        "text",
				Advanced:    true,
				Placeholder: "decision.overdue,entity.released",
				HelpText:    "仅命中列表内的关键事件时触发 @all，留空则从不 @所有人",
			},
			{
				Key:          "allowAgentNotify",
				Label:        "允许智能体通过 MCP 向企微群发送播报",
				Type:         "boolean",
				Advanced:     true,
				DefaultValue: "false",
				HelpText:     "默认关闭；开启后智能体可在 Agent 处理节点调用 send_group_notice 发送阶段性进展",
			},
			{
				Key:      "signingSecret",
				Label:    "插件通信签名密钥（可选）",
				Type:     "password",
				Secret:   true,
				Advanced: true,
				HelpText: "与插件服务环境变量 SIGNING_SECRET 保持一致以启用 NexusWork 宿主双向 HMAC-SHA256 验签",
			},
		},
		Actions: []ActionSpec{
			{
				ActionKey:   "push_entity_update",
				DisplayName: "推送当前进展到企微群",
				Description: "将当前事项编号、标题、所处阶段与可选附言即时播报到绑定的企业微信群",
				Danger:      false,
				Params: []ActionParamSpec{
					{
						Key:         "remark",
						Label:       "播报附言（可选）",
						Type:        "text",
						Placeholder: "例如：已完成预发验收，准备进入生产发布",
					},
					{
						Key:          "atAll",
						Label:        "是否 @所有人",
						Type:         "boolean",
						DefaultValue: "false",
					},
				},
			},
		},
		MCPTools: []MCPToolSpec{
			{
				Name:                "send_group_notice",
				Description:         "向当前工作空间关联的企业微信群发送结构化进展播报（自动标注 AI 协同播报来源与事项编号）",
				EntityScoped:        true,
				ReadOnly:            false,
				Danger:              true,
				AllowAgentConfigKey: "allowAgentNotify",
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"title", "content"},
					"properties": map[string]any{
						"title": map[string]any{
							"type":        "string",
							"description": "播报标题（建议简明扼要，不超过 36 字）",
						},
						"content": map[string]any{
							"type":        "string",
							"description": "Markdown 格式播报正文",
						},
						"mentioned_mobiles": map[string]any{
							"type":        "string",
							"description": "可选，需 @ 提醒的手机号列表（逗号分隔）",
						},
					},
				},
			},
		},
	}
}
