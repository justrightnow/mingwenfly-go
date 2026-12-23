# mingwenfly-go

[![Go](https://github.com/justrightnow/mingwenfly-go/actions/workflows/ci.yml/badge.svg)](https://github.com/justrightnow/mingwenfly-go/actions/workflows/ci.yml)

[English README](README.en.md)

一个使用 Go 重写的轻量级、自托管个人财务管理工具。设计理念参考 Firefly III，强调部署简单、API 优先与数据可迁移。

> 当前状态：持续迭代中。已实现账户、交易、转账、余额、分类、标签、预算、CSV 导入导出、规则引擎、周期交易、报表、交易关联、对账、交易拆分、存钱罐、审计日志、认证、多用户隔离、Webhook、站内通知，以及 SQLite / PostgreSQL 存储。

## 核心目标

- 单个 Go 二进制文件即可运行后端。
- 个人部署默认使用 SQLite，较大规模部署可切换 PostgreSQL。
- 使用十进制金额计算，避免浮点误差，并提供复式记账一致性校验。
- 与 Firefly III 保持相近的核心概念：账户、交易、转账、预算、分类、标签。
- 提供简洁的 REST JSON API，便于后续接入 Web / 移动端。
- 可选 React 管理界面，由 Go 服务直接托管静态资源。
- 内置 OpenAPI 3 文档：`/openapi.json`。

## 快速开始

```bash
cp .env.example .env
go run ./cmd/server
```

默认监听 `:8080`。

健康检查：

```bash
curl http://localhost:8080/healthz
```

## Web 管理界面

React + TypeScript 管理界面位于 `web/`，覆盖账户、交易、报表、预算、规则、周期交易、Webhook 与站内通知页面。

```bash
# 开发模式：Vite 开发服务器运行在 :5173，并将 /api 代理到 :8080
cd web && npm install && npm run dev

# 生产模式：构建静态资源到 web/dist，再由 Go 服务托管
make web
go run ./cmd/server
```

当 `STATIC_DIR` 为空时，服务会自动尝试托管 `web/dist`，并为 `/accounts` 等前端路由提供 SPA 回退。

启动后可访问：

- 管理界面：`http://localhost:8080/`
- API 文档：`http://localhost:8080/openapi.json`
- 健康检查：`http://localhost:8080/healthz`

## 认证与多用户

本地开发默认不启用认证。同时设置 `BOOTSTRAP_EMAIL` 与 `BOOTSTRAP_PASSWORD` 后，API 请求需要携带 Bearer Token。

- `Authorization: Bearer email:password` 引导 Token 已弃用，计划在 v1.0 移除。
- 注册用户后，通过 `POST /api/v1/auth/login` 获取长期 Token。
- 首个注册用户自动成为 `admin`，后续注册用户为普通 `user`。
- 所有财务数据按用户隔离（`owner_id`），用户只能查看和修改自己的数据。
- 管理员可通过 `/api/v1/users` 管理用户、调整角色；最后一位管理员和当前用户不能被降级或删除。
- 支持 TOTP 两步验证；启用后登录需要附带验证码。

## 链上钱包追踪

「链上钱包」页面可只读追踪一个 Ethereum 地址（默认
`0xC2fFc1Ad6Ce607175D3Ace3bCB88806892faBFbD`），显示 ETH 余额、交易次数和原生
ETH 转入转出记录。数据来自 `ONCHAIN_RPC_URL` 配置的 JSON-RPC 节点（默认公共节点），
也可在页面上临时输入任意 0x 地址查询。交易记录会在本地建立索引
（默认每个地址一个 `data/onchain-index-<地址>.json` 文件）：首次扫描一个有限的近期
区块窗口，之后只增量扫描新区块。该功能是外部观察视图，不会把链上资产写入复式账本，
也不会影响余额校验。

示例：创建账户

```bash
curl -X POST http://localhost:8080/api/v1/accounts \
  -H 'Content-Type: application/json' \
  -d '{"name":"钱包","type":"asset","currency":"CNY","initial_balance":"1000.00"}'
```

查询账户列表：

```bash
curl http://localhost:8080/api/v1/accounts
```

## 主要功能

### 1. 账户、交易、转账与余额

- 账户 CRUD，支持类型：`asset`、`cash`、`expense`、`revenue`、`liability`、`debt`、`loan`、`mortgage`、`credit_card`。
- 交易类型：`withdrawal`、`deposit`、`transfer`、`opening_balance`、`reconciliation`。
- 每笔交易生成两条复式记账分录，并同步更新账户余额。
- 转账接口 `POST /api/v1/transfers` 带余额不足检查。
- 交易支持软删除、恢复与整组余额回滚。
- 交易支持清账 / 对账状态（`cleared`、`reconciled`），可通过 `POST /api/v1/transactions/{id}/reconcile` 或 `PUT /api/v1/transactions/{id}` 更新整组交易。
- 交易关联：`POST /api/v1/transaction-links` 可建立 `refund`、`related` 等关联关系。
- 交易拆分：创建交易时传入 `splits` 数组（至少 2 项），同一交易组内每个拆分生成一对平衡分录，并分别更新余额、报表与预算统计。

### 2. 分类、标签与预算

- 分类、标签、预算完整 CRUD。
- 预算支持周期限额、启用状态、备注，以及周期结束后自动重置的自动预算（auto-budget）。
- `GET /api/v1/available-budgets` 汇总指定币种与周期内的可用预算、已用金额与剩余额度。
- 预算使用情况包含已花费、剩余额度、使用百分比和超支标记。
- 报表接口 `GET /api/v1/reports/budgets` 汇总预算使用情况。

### 3. 复式记账一致性校验

- `GET /api/v1/ledger/check` 检查余额、交易分组完整性与币种一致性。
- `POST /api/v1/ledger/repair` 根据初始余额与有效交易组重算账户余额，并返回变更与最新校验结果。

### 4. CSV 导入导出

- 支持灵活表头与 Firefly III 风格列名（如 `source_account`、`destination_account`、`currency_code`）。
- 账户、分类、标签、预算可按 ID 或名称解析，缺失的分类和标签会自动创建。
- 默认按交易指纹跳过重复行，并返回导入摘要与逐行错误。
- 导出按交易组去重，支持与交易列表一致的筛选条件。
- 支持 `cleared` 与 `reconciled` 字段导入导出。

### 5. 规则引擎

- 单条规则支持多个触发条件与多个动作。
- 支持 `equals`、`not_equals`、`contains`、`regex`、数值比较、日期比较、`is_empty` 等操作符。
- 支持设置分类、预算、描述、备注、增删标签、清账 / 对账、停止后续规则等动作。
- 支持规则组，停用的规则组会被跳过。
- `POST /api/v1/rules/run` 可对历史交易批量执行规则，支持 `dry_run` 预览。

### 6. 周期交易

- 支持 `daily`、`weekly`、`monthly`、`yearly` 以及按间隔天数的 `n_days`。
- 支持 `repeat_every`、`repeat_until`、`remaining_repetitions`。
- 月末自动钳制（如 1 月 31 日 → 2 月 28 日）。
- `POST /api/v1/recurrences/run-due` 可补跑截至指定时间的所有到期周期交易。

### 7. 报表

- 汇总、分类、月度、账户、标签、预算、净资产趋势报表。
- 支持 `date_from` / `date_to` 日期范围筛选。
- 净资产趋势支持按日或按月统计。
- 汇总报表支持按汇率换算到目标币种。

### 8. REST API

- 全量 JSON API 与内置 OpenAPI 3 文档。
- 主要列表接口支持 `search`（别名 `q`）、`sort`、`order=asc|desc`、`limit`、`offset`。
- 列表响应通过 `X-Total-Count` 返回匹配总数。
- 详细接口列表见 [`docs/api.md`](docs/api.md)。

### 9. Webhook 与通知

- 数据库管理多个 Webhook，支持事件订阅与 `transaction.*` 通配符。
- 投递失败时自动重试（最多 3 次，记录尝试次数），并支持测试发送与手动重投：
  `POST /api/v1/webhooks/{id}/deliveries/{deliveryID}/redeliver`。
- 支持事件：`transaction.created`、`recurrence.executed`、`budget.over_budget`、`webhook.test`。
- 周期交易执行、预算超支、Webhook 投递失败会生成站内通知。
- 仍兼容 `WEBHOOK_URL` 环境变量配置的旧版 Webhook（已弃用，计划在 v1.0 移除）。

### 10. 多用户与权限

- 用户注册、登录、长期 Token、API Token、TOTP。
- 首个用户为管理员，后续用户为普通用户。
- 管理员可通过 `/api/v1/users` 管理用户与角色。
- 所有财务数据、报表、校验、Webhook 与通知均按用户隔离。

## 配置

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `PORT` | `8080` | HTTP 监听端口 |
| `DB_DRIVER` | `sqlite` | `sqlite` 或 `postgres` |
| `DB_DSN` | `data/mingwenfly.db` | SQLite 文件路径或 PostgreSQL DSN |
| `CORS_ORIGIN` | `*` | 允许的浏览器来源 |
| `STATIC_DIR` | 空 | 可选，构建后的前端静态文件目录 |
| `BOOTSTRAP_EMAIL` | 空 | 引导管理员邮箱（同时用于启用认证；旧版 Token 已弃用） |
| `BOOTSTRAP_PASSWORD` | 空 | 引导管理员密码（旧版 Token 已弃用） |
| `WEBHOOK_URL` | 空 | 已弃用的旧版 Webhook 地址（请改用数据库 Webhook） |
| `WEBHOOK_SECRET` | 空 | 已弃用的旧版 `X-Webhook-Secret` 值 |
| `UPLOAD_DIR` | `data/uploads` | 附件存储目录 |
| `ONCHAIN_RPC_URL` | 公共 Ethereum RPC | 可选的链上钱包 JSON-RPC 节点 |
| `ONCHAIN_ADDRESS` | `0xC2fFc1Ad6Ce607175D3Ace3bCB88806892faBFbD` | 链上钱包页面默认地址 |
| `ONCHAIN_CACHE_FILE` | `data/onchain-index-<地址>.json` | 本地交易索引文件（显式设置则为固定路径） |
| `MAIL_SECRET_KEY` | 空 | 邮箱密码与 OAuth 令牌加密密钥；留空使用本地密钥文件 |
| `MAIL_KEY_FILE` | `data/mail.key` | 本地邮箱加密密钥文件（自动生成，权限 0600） |
| `MAIL_SYNC_INTERVAL` | `15m` | 邮箱后台同步间隔；`0` 关闭自动同步 |
| `RECURRENCE_SYNC_INTERVAL` | `15m` | 周期交易后台自动执行间隔；`0` 关闭自动执行 |
| `GOOGLE_OAUTH_CLIENT_ID` | 空 | Gmail OAuth 客户端 ID |
| `GOOGLE_OAUTH_CLIENT_SECRET` | 空 | Gmail OAuth 客户端密钥 |
| `MICROSOFT_OAUTH_CLIENT_ID` | 空 | Outlook/Microsoft OAuth 客户端 ID |
| `MICROSOFT_OAUTH_CLIENT_SECRET` | 空 | Outlook/Microsoft OAuth 客户端密钥 |
| `MAIL_OAUTH_REDIRECT_URL` | 按请求 Host 生成 | OAuth 回调地址（需在 Provider 注册） |
| `MAIL_OAUTH_FRONTEND_URL` | 空 | OAuth 回调后的前端地址；留空使用相对路径 `/mail` |

Gmail/Outlook 邮箱同步需在 Google Cloud / Microsoft Entra 注册 OAuth 应用，并将回调地址（默认 `http://<host>/api/v1/mail/oauth/callback`，可用 `MAIL_OAUTH_REDIRECT_URL` 覆盖）加入允许的回调 URI；详细接口见 [`docs/api.md`](docs/api.md)。

已弃用配置、旧版 API 字段与 v1.0 移除计划见 [`docs/deprecations.md`](docs/deprecations.md)。

## 发布版本

预编译压缩包（Linux / macOS / Windows，amd64 与 arm64）发布在
[GitHub Releases](https://github.com/justrightnow/mingwenfly-go/releases)。压缩包内包含
`mingwenfly` 二进制、构建好的前端 `web/dist`、环境变量示例与许可证。

```bash
tar -xzf mingwenfly_vX.Y.Z_linux_amd64.tar.gz
cd mingwenfly_vX.Y.Z_linux_amd64
cp .env.example .env
./mingwenfly --version
./mingwenfly
```

`GET /healthz` 会返回当前运行版本，Docker 镜像同样内置构建好的前端。

## 部署

使用 Docker Compose：

```bash
make docker-up
```

Kubernetes 最小部署清单位于 `k8s/deployment.yaml`。SQLite 备份与恢复可使用
`make backup` 与 `make restore FILE=...`。

## 路线图

1. 账户、交易、转账、余额模型
2. 分类、标签、预算
3. 复式记账一致性校验
4. CSV 导入导出
5. 规则引擎
6. 周期交易
7. 报表
8. REST API
9. Webhook 与通知
10. 多用户与权限

以上 1–10 项均已实现，包括 OpenAPI、交易关联、对账流程、Webhook 重投与按用户数据隔离。与 Firefly III 的剩余差异见 [`docs/firefly-parity.md`](docs/firefly-parity.md)。

## 许可证

AGPL-3.0-or-later。本项目是受 Firefly III 概念启发的净室重写，不复制其源代码。
