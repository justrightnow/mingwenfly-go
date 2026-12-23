# 架构与接手地图

本文档面向第一次接触本项目的工程师，目标是把散落在代码中的隐式约定集中写清楚。它不是完整 API 参考；接口细节见 `docs/api.md`。

## 1. 系统边界

- 后端：Go 1.25 + `chi`，入口 `cmd/server/main.go`。
- 存储：SQLite（默认）或 PostgreSQL，统一封装在 `internal/store`；Postgres 占位符通过 `sqlx.Rebind` 转换。
- 前端：React 19 + TypeScript + Vite，位于 `web/`。
- 外部适配：CSV 导入、IMAP 邮箱、Gmail/Outlook OAuth、Webhook、只读链上/Hyperliquid 查询。

分层：

```text
HTTP handler（解码、鉴权、编码、错误映射）
  -> internal/service（应用服务：交易、导入、规则、预算、报表、邮箱、周期交易、事件）
    -> internal/store（显式 owner 作用域、事务、SQL）
      -> SQLite / PostgreSQL
domain（纯模型与规则） / adapters（importer、csvio、mailbox、mailoauth、notify）
```

纯计算逻辑进一步拆分为 `internal/ledger`、`internal/reporting`、`internal/budgeting`、`internal/rules`、`internal/recurrence`、`internal/importer`。

## 2. 一条交易的完整生命周期

1. `POST /api/v1/transactions` 进入 `internal/api/transactions.go`，解码后委托 `s.svc.Transactions.CreateTransaction`。
2. `service.TransactionService.PrepareTransaction` 校验账户与币种、应用启用规则、生成成对的 journal lines 和余额增量。
3. `CreateTransaction` 在事务中写入交易、更新账户余额、写审计记录。
4. `EmitTransactionCreated` 在提交后派发 Webhook、通知，并检查预算超支。
5. 读取和统计时按 `PairID` 去重；`PairKey()` 兼容回退已移除，所有写入行都必须生成 `PairID`。

关键不变量：

- 每笔 movement 由两条镜像 journal line 组成，共享 `GroupID` 和 `PairID`；`ledger.Check` 会校验镜像行字段一致。
- 交易金额为正数；方向由 `type` + source/target 决定。
- 余额增量只使用 `internal/ledger.Deltas`，不要在 store、service、API 或前端另写一套。
- 软删除通过反向增量实现，恢复通过正向增量实现。
- 所有用户数据查询都必须带 owner 作用域，`Store.ForOwner(owner)` 提供显式 owner 的 Store 克隆。

## 3. owner 作用域

- 请求进入 `ownerMiddleware`（`internal/api/users.go`）后，用户 ID 被写入 `context`。
- Store 方法通过 `Store.owner(ctx)` 读取 owner 并拼接到 SQL。
- 后台任务（周期交易、邮箱同步）没有请求上下文，`Server.withStore` 使用 `Store.ForOwner(owner)` 克隆 Store 和 Service。
- `Store.ownerTables(ctx)` 从 `sqlite_master` / `PRAGMA table_info`（SQLite）或 `information_schema.columns`（Postgres）动态发现带 `owner_id` 的表；`ClaimUnownedData`、`DeleteUserData`、`migrate` 均基于该发现结果，不再维护手工表名列表。

## 4. 导入边界

`POST /api/v1/transactions/import` 是旧接口的薄适配：上传解析后在 `internal/api/transactions_csv.go` 中调用 `s.svc.Imports.CommitImport`，再把 `ImportBatch` 映射为旧版 `importSummary` 响应。

新工作台 `POST /api/v1/imports/preview` / `POST /api/v1/imports` 由 `internal/importer` 负责字段规范化与解析，`internal/service/imports.go` 负责预览、提交与回滚，`internal/api/imports.go` 只处理 HTTP 层。

两者共享同一套解析、fingerprint 和持久化逻辑。`internal/csvio` 现在只负责 CSV 导出（`Parse`/`Import`/`Record` 已移除）。

## 5. 规则字段权威来源

- 后端字段/操作符/动作字段定义在 `internal/rules/rules.go` 的 `SupportedFields`、`SupportedOperators`、`SupportedActionFields`。
- `GET /api/v1/meta/rules` 返回 `rules.Metadata()`，前端规则页从该接口读取选项和标签。
- `rules.Changed(before, after)` 是判断规则是否产生变更的唯一入口；规则执行统一走 `service.RuleService.Run`。
- `Rule` 只保存 `Triggers`/`Actions` 数组，已移除单字段兼容列与请求字段。

## 6. 报表口径

- 日期范围解析：`parseReportRange`（`internal/api/reports.go`）。
- 报表统计按 movement pair 去重，使用 `PairID`。
- 金额输出为固定两位小数字符串；币种折算通过 `convertTotals`，非净资产项目当前默认按 CNY 折算，净资产按第一个 `include_net_worth` 账户币种折算。
- 报表响应使用 typed DTO；纯计算逻辑位于 `internal/reporting`，预算周期/校验/使用量逻辑位于 `internal/budgeting`，服务入口是 `service.BudgetService`。
- 净资产走势使用排序后的 movements + 前缀和，每个时间点 O(log n)。

## 7. 前端结构

- `web/src/api.ts` 是兼容入口，实际拆分为：
  - `web/src/api/types/`：按 domain 拆分的请求/响应类型。
  - `web/src/api/client.ts`：token、请求封装和 `api` 对象。
- 页面位于 `web/src/pages/`，通用组件在 `web/src/components/ui.tsx`。
- 复杂页面的领域模型与子组件拆到 `web/src/features/`：
  - `transactions/`：`model.ts`、`TransactionFilters.tsx`、`TransactionModals.tsx`
  - `rules/`：`model.ts`、`RuleValueControl.tsx`
  - `import/`：`model.ts`、`ImportModals.tsx`
  - `mail/`：`model.ts`、`MailAccountModal.tsx`、`MailPreviewModal.tsx`、`MailConfirmModals.tsx`、`MailOAuthConfigModal.tsx`
  - `reports/`：`charts.tsx`
- `web/src/features/usePageStatus.ts` 提供统一的错误/提示状态与异步任务封装。
- 规则页的字段/操作符选项来自 `/meta/rules`；`Rule` 与 `Recurrence` 类型只保留权威字段。

## 8. 术语表

| 术语 | 含义 |
|---|---|
| movement / pair | 一次资金移动，对应两条镜像 journal line，以 `PairID` 标识 |
| journal line | `transactions` 表中的一行；拆分交易会有多对 |
| split | 同一 `GroupID` 下的多个 movement pair |
| owner | 数据所属用户；所有查询必须按 owner 隔离 |
| recurrence | 周期交易模板；`RepeatType/RepeatEvery` 是权威字段 |
| rule | 条件 + 动作组成的自动化规则；`Triggers/Actions` 是权威字段 |
| legacy import | 旧 `/transactions/import` 接口及其薄适配 |
| import workbench | 新 `/imports/*` 预览/提交/回滚管线 |

## 9. 接手前 30 分钟建议

1. 读 `cmd/server/main.go` 了解配置、Store、Server、后台 runner 的装配顺序。
2. 读 `internal/api/api.go` 的 `Router`，建立路由 → handler 的索引。
3. 读 `internal/service/service.go`、`internal/ledger/ledger.go` 和 `internal/domain/models.go`，理解 movement 与余额不变量。
4. 跑 `go test ./...`、`go vet ./...` 和 `cd web && npm run build`，确认基线。
5. 选一个垂直切片（例如创建一笔 withdrawal）从 HTTP handler 跟到 Service、Store 和前端展示。
6. 修改前先确认：是否涉及 owner、交易增量、导入去重、规则字段或报表口径；这些是最容易跨层出错的地方。
