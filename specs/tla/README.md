# TLA+ 状态机验证模型

本目录包含用 TLA+（Leslie Lamport 提出）编写的隐式状态机模型，使用 TLC 模型检查器穷举状态空间。
每个模型都提供 `buggy` / `fixed` 两种配置：

- `*_buggy.cfg`、`*_crash.cfg`、`*_duplicate.cfg`：复现修复前的并发/崩溃/状态转换缺陷，**预期违反不变量**；
- `*_fixed.cfg`、`WebhookDelivery.cfg`：对应修复后的实现，**预期通过全部不变量检查**。

## 运行

需要 Java 17+ 与 `tla2tools.jar`（不提交到仓库）：

```bash
mkdir -p /tmp/tla
curl -fsSL -o /tmp/tla/tla2tools.jar \
  https://github.com/tlaplus/tlaplus/releases/latest/download/tla2tools.jar
TLA_JAR=/tmp/tla/tla2tools.jar specs/tla/run-tlc.sh
```

脚本会逐个执行所有 `.cfg`，打印 `EXPECTED` / `ACTUAL`，若预期结果不符则退出非零。
本次验证使用 TLC 2026.12.16.022133（BFS 穷举，无随机/有界截断）。

## 模型清单

| 模型 | 对应状态机 | 不变量 | Buggy 反例 | Fixed 结果 |
| --- | --- | --- | --- | --- |
| `LedgerLifecycle` | 交易创建/删除/恢复与余额提交 | `journalActive = balanceApplied` | 写入分录与更新余额分离，崩溃窗口导致账实不一致 | PASS |
| `SplitPairIdentity` | 同组相同金额拆分的删除/恢复 | `balanceA = -activePairs ∧ balanceB = activePairs` | 字段派生 `PairKey` 折叠相同 pair，只冲销一条 | PASS |
| `RecurrenceExecution` | 周期交易执行与推进 | `txCount + remaining = InitialRemaining`、`pending <= 1` | 先建交易后推进，崩溃丢推进；并发重复创建同一期 | PASS |
| `LedgerConcurrency` | 并发余额读改写 | `bal = 2 - DoneCount` | 两个客户端读到同一余额，后写覆盖前写（丢失更新） | PASS |
| `TransferOverdraft` | 转账余额检查与扣款 | `a >= 0`、`a+b+c = 1` | 并发检查都通过，账户被透支 | PASS |
| `LedgerRepair` | 账本修复读快照后写回 | `balance = journal` | 修复快照与并发交易交错，旧快照覆盖新余额 | PASS |
| `AuthInvariants` | 首个注册成为管理员；最后管理员降级 | `admins <= 1`（bootstrap） / `admins >= 1`（lastAdmin） | 并发首注册产生两个管理员；并发降级移除最后一个管理员 | PASS |
| `TOTPSetup` | TOTP 初始化与启用 | `everEnabled => enabled` | 启用后再次 setup 静默覆盖密钥并关闭 2FA | PASS |
| `TOTPReplay` | TOTP 验证码消费 | `accepted <= 1` | 同一时间步验证码可被重放多次 | PASS |
| `BudgetRollover` | 自动预算周期滚动 | `done => period = Now` | 固定迭代上限导致旧预算停留在过期周期 | PASS |
| `WebhookDelivery` | Webhook 重试、记录与重发 | `attempts <= 3`、`recorded => attempts >= 1`、`notifications <= deliveries` | —（现有实现经模型检查通过） | PASS |
| `ReferentialIntegrity` | 分类/标签/预算/规则组删除与引用清理 | `ref => entityExists` | 删除实体未清理引用，留下悬空引用 | PASS |
| `RuleFlags` | 规则布尔标志与规则组清空 | `cleared => ~stop ∧ ~any ∧ group = 0` | 更新忽略 false / 空字符串，标志无法清除 | PASS |
| `AccountLifecycle` | 账户初始余额编辑、币种变更、删除引用检查 | `balance = initial + net`、`referenced => exists`、`~changedWhileReferenced` | 未校验引用删除 / 编辑初始余额不同步 / 有交易时改币种 | PASS |
| `AttachmentLifecycle` | 附件上传失败清理与删除顺序 | `fileExists => dbRecord` | 上传失败遗留文件；先删记录后删文件失败遗留孤儿文件 | PASS |
| `CSVRowAtomicity` | CSV 行解析、标签解析与交易创建 | `txCreated => tagsResolved` | 先创建交易后标签解析失败，产生缺少标签的交易 | PASS |
| `TransactionLinks` | 交易软删除与关联可见性 | `visible => bothEndpointsActive` | 已删除交易的关联仍可查询 | PASS |
| `NotificationRead` | 通知已读状态 | `everRead => read` | 允许把已读通知改回未读 | PASS |
| `TokenRevocation` | API Token 撤销与鉴权 | `revoked => ~authenticated`、`authenticated => active` | —（现有实现经模型检查通过） | PASS |
| `PiggyBank` | 存钱罐存取与保留金额 | `reserved >= 0`、`account + reserved` 不变 | 超额取出使保留金额为负 | PASS |

> 配置总数：43（22 个 buggy/crash/duplicate 反例 + 21 个 fixed/安全通过）。`AuthInvariants` 提供
> bootstrap/lastAdmin × buggy/fixed 四个配置；`RecurrenceExecution` 提供 crash/duplicate/fixed 三个配置；
> `AccountLifecycle` 提供 delete/balance/currency 三个 buggy 配置与一个 fixed 配置。

## 模型与代码对应关系

- `LedgerLifecycle` / `SplitPairIdentity` / `LedgerConcurrency` / `TransferOverdraft`：
  `internal/store/transactions.go`、`accounts.go`、`store.go`（`withTx`、`applyBalanceDeltas`、排序行锁、`pair_id`）。
- `RecurrenceExecution`：`internal/store/recurrences.go`（`ExecuteRecurrence` CAS、`UpdateRecurrenceIfUnchanged`）与
  `internal/api/recurrences.go`。
- `AuthInvariants` / `TOTPSetup` / `TOTPReplay`：`internal/store/users.go`（`RegisterUser`、`UpdateUserRole`、
  `DeleteUserAccount`、`SetupTOTPSecret`、`EnableTOTP`、`VerifyLoginTOTP`）与 `internal/auth/auth.go`。
- `BudgetRollover`：`internal/api/budgets.go`（`advanceBudgetPeriod`、`rolloverBudget`）与
  `internal/store/budgets.go`（`AdvanceBudgetPeriod`）。
- `LedgerRepair`：`internal/store/ledger_repair.go`（`ReconcileBalances` 表锁 + 单事务重算）。
- `WebhookDelivery`：`internal/api/webhooks.go`（最多 3 次尝试、记录 delivery、失败通知、redeliver）。
- `ReferentialIntegrity` / `RuleFlags` / `AccountLifecycle` / `PiggyBank`：`internal/store/categories.go`、
  `budgets.go`、`rules.go`、`accounts.go`、`piggy.go` 与对应 API handler。
- `AttachmentLifecycle` / `CSVRowAtomicity` / `TransactionLinks` / `NotificationRead` / `TokenRevocation`：
  `internal/api/attachments.go`、`transactions_csv.go`、`links.go`、`store/links.go`、`store/webhooks.go`、`store/users.go`。

更完整的状态机清单、缺陷与修复说明见仓库文档 `docs/状态机与TLA验证.md`。
