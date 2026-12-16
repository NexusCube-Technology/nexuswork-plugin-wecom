# 企业微信群机器人通知插件（`wecom_notification`）

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

面向 NexusWork 人机协同平台的官方 **企业微信群机器人通知与协同插件**（遵循 NexusWork HTTP Plugin Protocol v1，纯 Go 标准库零第三方依赖）。

## 一、核心能力

| 插件切面 | 落地功能 |
| :--- | :--- |
| **`notification`** | 订阅待决策提醒、决策超时、缺陷上报、上线喜报等业务事件，支持色彩 `markdown` 与文本通知型 `template_card` 双样式、事件/实体过滤、AI 测试缺陷防刷屏、定向 `@` 成员/手机号强提醒与高优事件 `@all` |
| **`action`** | 在事项详情页提供「推送当前进展到企微群」快捷动作，支持附加说明与临时 `@所有人` |
| **`mcp_tool`** | 暴露受控写工具 `send_group_notice`（默认关闭，须管理员按实例开启 `allowAgentNotify` 开关，且仅在实体处于 Agent 处理节点时放行） |

## 二、安全与稳定性设计

- **敏感 key 自动脱敏**：错误日志与排障回执中自动隐藏企业微信 Webhook 的 `key` 参数；
- **超长正文自动截断保护**：自动控制 Markdown 字节数与模板卡片字数在企业微信官方限制之内，避免触发 `40058` 拒收；
- **定向 `@` 强提醒保障**：由于企业微信仅 `text` 类型原生支持手机号与 `@all` 强提醒，插件在主卡片送达后自动追加一条轻量提醒消息，确保移动端与桌面端真实弹窗提醒；
- **宿主双向 HMAC-SHA256 验签**：设置环境变量 `SIGNING_SECRET` 后强制校验 NexusWork 宿主请求签名。

## 三、在 NexusWork 中安装使用

### 方式 1：从开源社区插件市场一键容器部署（推荐）
1. 进入 NexusWork 管理中心 → **插件中心 → 插件市场**；
2. 搜索 **「企业微信群机器人通知」** 并点击 **「安装」**，平台容器运行时将自动拉取公开镜像 `ghcr.io/nexuscube-technology/nexuswork-plugin-wecom:1.0.0` 并完成探活接入；
3. 切换到 **「已安装」** 添加连接实例，填入企业微信群机器人 Webhook 地址，点击 **「测试」** 验证群内收到测试消息即可。

### 方式 2：自行运行容器或预编译二进制
```bash
podman run -d --name nexuswork-plugin-wecom \
  -p 8080:8080 \
  -e PUBLIC_BASE_URL=http://<你的可访问地址>:8080 \
  ghcr.io/nexuscube-technology/nexuswork-plugin-wecom:1.0.0
```
然后在 NexusWork 插件中心点击 **「从 URL 安装插件」**，填入 `http://<你的可访问地址>:8080/manifest.json` 即可。

## 四、本地开发与测试

```bash
make vet
make test
PORT=8080 PUBLIC_BASE_URL=http://127.0.0.1:8080 go run ./cmd/wecom-plugin
```

## 五、开源协议

本项目基于 [Apache License 2.0](LICENSE) 开源。
