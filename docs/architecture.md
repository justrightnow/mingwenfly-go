# 架构与接手地图

本文档面向第一次接触本项目的工程师，目标是把散落在代码中的隐式约定集中写清楚。它不是完整 API 参考；接口细节见 `docs/api.md`。

## 1. 系统边界

- 后端：Go 1.25 + `chi`，入口 `cmd/server/main.go`。
- 存储：SQLite（默认）或 PostgreSQL，统一封装在 `internal/store`。
- 前端：React 19 + TypeScript + Vite，位于 `web/`。
- 外部适配：CSV 导入、IMAP 邮箱、Gmail/Outlook OAuth、Webhook、只读链上/Hyperliquid 查询。

目标分层：

```text
HTTP handler（解码、鉴权、编码）
  -> application service（交易、导入、规则、预算、报表、邮箱）
    -> repository（显式 owner 作用域）
      -> store/db（连接、事务、迁移）
domain（纯模型与规则） / adapters（CSV、IMAP、OAuth）
```

当前仍有一部分业务编排留在 `internal/api`，这是后续重构的主要对象；纯计算逻辑已开始下沉到 `internal/reporting`、`internal/budgeting`、`internal/rules`，新增功能应优先放到这些包，而不是继续扩大 handler。

## 2. 一条交易的完整生命周期

1. `POST /api/v1/transactions` 进入 `internal/api/transactions.go`。
2. `prepareTransaction` 解析单笔或拆分请求，校验账户与币种，应用启用规则，生成成对的 journal lines 和余额增量。
3. `createTransactionInternal` 在事务中写入交易、更新账户余额、写审计/事件。
4. `emitTransactionCreated` 在提交后派发 Webhook、通知，并检查预算超支。
5. 读取时按 `PairKey` 去重：`PairID` 存在时使用 `PairID`；历史行没有 `PairID` 时回退到业务字段拼接。新写入的行必须生成 `PairID`。

关键不变量：

- 每笔 movement 由两条镜像 journal line 组成，共享 `GroupID` 和 `PairID`。
- 交易金额为正数；方向由 `type` + source/target 决定。
- 余额增量只使用 `internal/ledger.Deltas`，不要在 store、API 或前端另写一套。
- 软删除通过反向增量实现，恢复通过正向增量实现。
- 所有用户数据查询都必须带 owner 作用域（当前由 `context` 注入）。

## 3. owner 作用域

- 请求进入 `ownerMiddleware`（`internal/api/users.go`）后，用户 ID 被写入 `context`。
- Store 方法通过 `Store.owner(ctx)` 读取 owner 并拼接到 SQL。
- 后台任务（周期交易、邮箱同步）没有请求上下文，使用 `Store.ForOwner(owner)` 获得显式 owner 作用域的 Store；请求路径仍由 context 注入，后续可逐步迁移。
- 新增 owner 表时，需要同步检查 `ClaimUnownedData` 和 `DeleteUserData` 中的手工表名列表。

## 4. 导入边界

当前存在两套入口：

- **旧接口** `POST /api/v1/transactions/import`：`internal/api/transactions_csv.go` 中的兼容适配器，把上传内容交给新工作台提交管线，再把 `ImportBatch` 映射为旧版 `importSummary` 响应。
- **新工作台** `POST /api/v1/imports/preview` / `POST /api/v1/imports`：`internal/importer` 负责规范化字段与解析，`internal/api/imports.go` 负责预览、提交、回滚。

两者共享同一套 `importer` 解析、fingerprint 和持久化逻辑。`internal/csvio` 目前只负责导出和旧测试兼容；新功能应只走新工作台。

## 5. 规则字段权威来源

- 后端字段/操作符/动作字段定义在 `internal/rules/rules.go` 的 `SupportedFields`、`SupportedOperators`、`SupportedActionFields`。
- `GET /api/v1/meta/rules` 返回 `rules.Metadata()`，前端规则页从该接口读取选项和标签，不再维护第二份字段清单。
- `rules.Changed(before, after)` 是判断规则是否产生变更的唯一入口；`runRules` 不再手工枚举字段。

## 6. 报表口径

- 日期范围解析：`parseReportRange`（`internal/api/reports.go`）。
- 报表统计按 movement pair 去重，使用 `PairKey` 判断。
- 金额输出为固定两位小数字符串；币种折算通过 `convertTotals`，非净资产项目当前默认按 CNY 折算，净资产按第一个 `include_net_worth` 账户币种折算。
- 报表响应使用 typed DTO（`summaryReportResponse`、`categoryReportResponse`、`accountReportResponse`、`tagReportResponse`、`netWorthReportResponse`、`monthlyTotals`）。
- 纯计算逻辑位于 `internal/reporting`；预算周期/校验/使用量逻辑位于 `internal/budgeting`。
- 净资产走势使用排序后的 movements + 前缀和，每个时间点 O(log n)。

## 7. 前端结构

- `web/src/api.ts` 是兼容入口，实际拆分为：
  - `web/src/api/types/`：按 domain 拆分的请求/响应类型。
  - `web/src/api/client.ts`：token、请求封装和 `api` 对象。
- 页面位于 `web/src/pages/`，通用组件在 `web/src/components/`，交易页模型抽到 `web/src/features/transactions/model.ts`。
- 规则页的字段/操作符选项来自 `/meta/rules`。

## 8. 术语表

| 术语 | 含义 |
|---|---|
| movement / pair | 一次资金移动，对应两条镜像 journal line |
| journal line | `transactions` 表中的一行；拆分交易会有多对 |
| split | 同一 `GroupID` 下的多个 movement pair |
| owner | 数据所属用户；所有查询必须按 owner 隔离 |
| recurrence | 周期交易模板；`RepeatType/RepeatEvery` 是权威字段 |
| rule | 条件 + 动作组成的自动化规则 |
| legacy import | 旧 `/transactions/import` 接口及其 `csvio` 适配 |
| import workbench | 新 `/imports/*` 预览/提交/回滚管线 |

## 9. 接手前 30 分钟建议

1. 读 `cmd/server/main.go` 了解配置、Store、Server、后台 runner 的装配顺序。
2. 读 `internal/api/api.go` 的 `Router`，建立路由 → handler 的索引。
3. 读 `internal/ledger/ledger.go` 和 `internal/domain/models.go`，理解 movement 与余额不变量。
4. 跑 `go test ./...` 和 `cd web && npm run build`，确认基线。
5. 选一个垂直切片（例如创建一笔 withdrawal）从 HTTP handler 跟到 Store 和前端展示。
6. 修改前先确认：是否涉及 owner、交易增量、导入去重、规则字段或报表口径；这些是最容易跨层出错的地方。
