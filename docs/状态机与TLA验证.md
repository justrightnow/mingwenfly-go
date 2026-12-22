# 隐式状态机梳理与 TLA+ 形式化验证

> 日期：2026-12-21
> 分支：`fix/state-machine-invariants`
> 目标：找出系统中所有隐含的状态机与状态转换，用 TLA+ 建模并由 TLC 穷举验证不变量，修复模型暴露出的真实缺陷。

## 1. 背景与方法

系统大量使用「状态字段 + 多步副作用」实现业务状态转换，例如：

- 交易软删除：`deleted_at` 置位 + 余额冲销；
- 周期交易执行：创建分录 + 更新余额 + 推进 `next_date`；
- 首个用户注册：计数判断 + 插入用户 + 认领遗留数据；
- TOTP：设置密钥 + 验证码校验 + 启用/消费时间步。

这些步骤此前散落在 API handler 与 store 方法中，存在非原子写入、读改写竞争、陈旧读取、幂等边界等隐式状态机缺陷。
本轮先用 TLA+ 对关键状态机建模，用 TLC 穷举状态空间找出反例，再回到 Go 代码修复并用测试锁定。

TLA+ 模型位于 `specs/tla/`，每个模型均提供修复前（`*_buggy` / `*_crash` / `*_duplicate`）与修复后（`*_fixed`）配置：

```bash
TLA_JAR=/tmp/tla/tla2tools.jar specs/tla/run-tlc.sh
```

## 2. 隐式状态机清单

| # | 状态机 | 状态变量 / 转换指令 | 核心不变量 | 对应模型 | 代码位置 |
| --- | --- | --- | --- | --- | --- |
| 1 | 交易生命周期 | 创建 → 更新 → 对账/取消对账 → 软删除 → 恢复 | 分录有效性与余额影响一致；已删除交易不可读写/改/关联 | `LedgerLifecycle` | `internal/store/transactions.go`、`internal/api/transactions.go`、`links.go` |
| 2 | 拆分分录对身份 | 创建 split pair → 更新单 pair → 删除/恢复整组 | 每个 pair 有稳定唯一身份；相同字段的两对不会合并 | `SplitPairIdentity` | `domain/models.go`（`PairKey`/`PairID`）、`store/transactions.go`、`api/transactions.go`、`csvio` |
| 3 | 复式记账余额 | 交易写入/冲销/恢复、余额调整、转账、存钱罐存取 | 余额 = 初始余额 + 所有有效分录净额；并发更新不丢失 | `LedgerConcurrency`、`TransferOverdraft` | `store/accounts.go`、`store/piggy.go`、`store/transactions.go` |
| 4 | 账本检查/修复 | 扫描账户与有效分录 → 重算余额 → 写回修正 | 修复前后快照与并发写入一致，修复后账实一致 | `LedgerRepair` | `internal/store/ledger_repair.go`、`api/reports.go` |
| 5 | 周期交易调度 | 创建 → 规范化计划 → 到期判断 → 执行（建交易/推进日期/扣减剩余次数）→ 停用 | 同一期最多执行一次；交易数与推进次数一致；并发更新不覆盖 | `RecurrenceExecution` | `internal/recurrence`、`store/recurrences.go`、`api/recurrences.go` |
| 6 | 自动预算周期 | 当前周期 → 到期滚动/重置 → 新周期金额与日期 | 滚动后覆盖当前时间；并发编辑不被陈旧滚动覆盖 | `BudgetRollover` | `api/budgets.go`、`store/budgets.go` |
| 7 | 用户引导与角色 | 首注册 → 管理员 + 认领遗留数据；角色变更/删除用户 | 并发首注册只产生一个管理员；系统始终至少保留一个管理员 | `AuthInvariants` | `store/users.go`、`store/scope.go`、`api/auth.go`、`api/users.go` |
| 8 | TOTP 生命周期 | setup（生成密钥）→ enable（校验码）→ login（校验并消费） | 已启用后 setup 不得静默关闭；同一时间步验证码不可重放 | `TOTPSetup`、`TOTPReplay` | `internal/auth/auth.go`、`store/users.go`、`api/auth.go` |
| 9 | API Token | 创建 → 使用鉴权 → 撤销 | 撤销后不可再认证；token 仅存哈希 | （由 auth 中间件查询约束） | `store/users.go`、`auth/auth.go` |
| 10 | 规则引擎与规则组 | 规则创建/更新/启停 → 组启停 → 创建时触发 / 批量 run / dry-run | 规则标志可真正由 true 变 false/清空；组更新不丢失未提交字段；删组清理引用 | `RuleFlags` + 属性测试 | `api/rules.go`、`store/rules.go` |
| 11 | 分类/标签/预算引用 | 创建 → 交易引用 → 删除 | 删除后不留下悬空引用；标签关联与标签本体原子删除 | `ReferentialIntegrity` + 属性测试 | `store/categories.go`、`store/budgets.go`、`store/rules.go` |
| 12 | Webhook 投递 | 待投递 → 最多 3 次重试 → 记录成功/失败 → 失败通知；手动 redeliver | 尝试次数有界；记录必有尝试；失败通知不超投递数；请求取消不丢记录 | `WebhookDelivery` | `api/webhooks.go`、`notify/webhook.go` |
| 13 | 附件生命周期 | 上传临时文件 → 写文件 → 建 DB 记录；删除 DB 记录 + 删文件 | 失败/删除不遗留孤儿文件；删除失败不丢 DB 记录 | `AttachmentLifecycle` + 属性测试 | `api/attachments.go`、`store/attachments.go` |
| 14 | CSV 导入 | 解析行 → 解析/创建分类标签预算 → 去重 → 创建交易 → 汇总 | 单行错误不产生半成品交易；重复规则一致 | `CSVRowAtomicity` + 属性测试 | `api/transactions_csv.go`、`internal/csvio` |
| 15 | 通知 | 未读 → 已读 / 全部已读 / 删除 | 读取状态单调（仅未读→已读） | `NotificationRead` + 属性测试 | `api/webhooks.go`、`store/webhooks.go` |
| 16 | 交易关联 | 创建关联（双方有效）→ 查询 → 删除 | 已删除交易不可建立/查询关联；关联随交易生命周期保持可解释 | `TransactionLinks` + 属性测试 | `api/links.go`、`store/links.go` |
| 17 | 账户生命周期 | 创建 → 编辑初始余额/币种 → 删除 | 余额 = 初始余额 + 分录净额；被引用不可删除/改币种 | `AccountLifecycle` + 属性测试 | `store/accounts.go`、`api/accounts.go` |
| 18 | 存钱罐 | 创建 → 存入/取出 | 保留金额非负；账户余额 + 保留金额守恒 | `PiggyBank` + 属性测试 | `store/piggy.go`、`api/piggy.go` |
| 19 | API Token | 创建 → 鉴权 → 撤销 | 撤销后不可再认证 | `TokenRevocation` + 属性测试 | `store/users.go`、`auth/auth.go` |

## 3. TLA+ 模型与穷举结果

所有配置由 `specs/tla/run-tlc.sh` 调用 TLC 2026.12.16.022133 执行 BFS 穷举；共 43 个配置（22 个反例 + 21 个通过），全部符合预期。下表列出原有 24 个配置，新增配置见 `specs/tla/README.md`：

| 配置 | 预期 | 实际 | 反例/结果 |
| --- | --- | --- | --- |
| `AuthInvariants_bootstrap_buggy` | VIOLATED | VIOLATED | `AdminsValid`：并发首注册出现 2 个管理员 |
| `AuthInvariants_bootstrap_fixed` | PASS | PASS | 串行化首注册，管理员数 ≤ 1 |
| `AuthInvariants_lastAdmin_buggy` | VIOLATED | VIOLATED | `AdminsValid`：并发降级移除最后一个管理员 |
| `AuthInvariants_lastAdmin_fixed` | PASS | PASS | 锁内检查管理员数，始终 ≥ 1 |
| `BudgetRollover_buggy` | VIOLATED | VIOLATED | `RolledToCurrent`：迭代上限导致周期停在过去 |
| `BudgetRollover_fixed` | PASS | PASS | 直接滚动到当前周期 |
| `LedgerConcurrency_buggy` | VIOLATED | VIOLATED | `NoLostUpdate`：并发读改写覆盖余额 |
| `LedgerConcurrency_fixed` | PASS | PASS | 事务/行锁串行化 |
| `LedgerLifecycle_buggy` | VIOLATED | VIOLATED | `Consistent`：分录与余额分两步提交的崩溃窗口 |
| `LedgerLifecycle_fixed` | PASS | PASS | 分录与余额同事务提交 |
| `LedgerRepair_buggy` | VIOLATED | VIOLATED | `BalanceMatchesJournal`：修复旧快照覆盖并发交易 |
| `LedgerRepair_fixed` | PASS | PASS | 锁表 + 单事务重算写回 |
| `RecurrenceExecution_crash` | VIOLATED | VIOLATED | `ProgressMatchesTransactions`：建交易后未推进即崩溃 |
| `RecurrenceExecution_duplicate` | VIOLATED | VIOLATED | `NoDuplicateForOccurrence`：并发调用重复创建同一期 |
| `RecurrenceExecution_fixed` | PASS | PASS | CAS 执行 + 同事务推进 |
| `SplitPairIdentity_buggy` | VIOLATED | VIOLATED | `BalancesMatchJournal`：相同拆分被 `PairKey` 合并，只冲销一对 |
| `SplitPairIdentity_fixed` | PASS | PASS | 持久化 `pair_id` 作为 pair 身份 |
| `TOTPReplay_buggy` | VIOLATED | VIOLATED | `SingleUseCode`：同一时间步验证码可重复使用 |
| `TOTPReplay_fixed` | PASS | PASS | `totp_last_used` 原子消费时间步 |
| `TOTPSetup_buggy` | VIOLATED | VIOLATED | `NoSilentDisable`：启用后 setup 覆盖密钥并关闭 2FA |
| `TOTPSetup_fixed` | PASS | PASS | 已启用时 setup 返回 409 |
| `TransferOverdraft_buggy` | VIOLATED | VIOLATED | `NoOverdraft`：并发检查后透支 |
| `TransferOverdraft_fixed` | PASS | PASS | 转账事务内校验并扣款 |
| `WebhookDelivery` | PASS | PASS | 重试/记录/通知/重发不变量全部满足 |
| `ReferentialIntegrity_buggy` / `_fixed` | VIOLATED / PASS | VIOLATED / PASS | 删除实体未清引用留下悬空引用；修复后同事务清理 |
| `RuleFlags_buggy` / `_fixed` | VIOLATED / PASS | VIOLATED / PASS | 布尔标志无法 true→false / 清空组；修复后持久化 false 与空组 |
| `AccountLifecycle_delete_buggy` / `_balance_buggy` / `_currency_buggy` / `_fixed` | VIOLATED / PASS | VIOLATED / PASS | 未校验引用删除、初始余额编辑不同步、有交易改币种；修复后三项均满足 |
| `AttachmentLifecycle_buggy` / `_fixed` | VIOLATED / PASS | VIOLATED / PASS | 上传失败留文件、先删记录后删文件失败留孤儿文件；修复后无孤儿文件 |
| `CSVRowAtomicity_buggy` / `_fixed` | VIOLATED / PASS | VIOLATED / PASS | 先建交易后标签失败产生缺标签交易；修复后先校验再创建 |
| `TransactionLinks_buggy` / `_fixed` | VIOLATED / PASS | VIOLATED / PASS | 软删除交易的关联仍可查询；修复后只返回两端均有效的关联 |
| `NotificationRead_buggy` / `_fixed` | VIOLATED / PASS | VIOLATED / PASS | 已读可被改回未读；修复后 store 只允许标记已读 |
| `TokenRevocation` | PASS | PASS | 撤销后不可认证，鉴权蕴含 token 有效 |
| `PiggyBank_buggy` / `_fixed` | VIOLATED / PASS | VIOLATED / PASS | 超额取出使保留金额为负；修复后保留金额非负且账户+保留金额守恒 |

## 4. 发现并修复的缺陷

### 4.1 账本与交易一致性

- **非原子交易写入/删除/恢复/余额更新**：改为 `Store.withTx` 事务封装；新增
  `CreateTransactionsWithBalances`、`UpdateTransactionPair`、`UpdateTransactionLines`；
  删除/恢复与余额冲销/回补在同一事务内完成；Postgres 使用 `FOR UPDATE` 按账户 ID 排序加锁避免死锁，
  SQLite 依赖单写连接串行化。
- **相同拆分身份冲突**：`Transaction.PairKey()` 原来由字段拼接，两个完全相同金额/账户的 split pair 会得到同一 key。
  新增持久化列 `transactions.pair_id`（SQLite/Postgres schema + `migrate()`），API/CSV 创建时为每对分配 UUID；
  旧数据无 `pair_id` 时回退旧 key。
- **已删除交易仍可读写/关联**：`GET`/`PUT`/reconcile 返回 404；禁止与已删除交易建立关联或查询其关联；恢复不存在的交易返回 404。
- **账户删除留下孤儿交易**：账户被交易、周期交易或存钱罐引用时返回 409；`UpdateAccount` 修改 `initial_balance` 时同步调整余额，
  保持账本等式；有交易时禁止改币种。
- **转账忽略请求币种**：校验请求币种与两个账户币种一致，并校验余额充足。
- **账本修复竞态**：`ReconcileBalances` 在单事务中锁 `accounts`/`transactions` 表，读取快照、重算并一次性写回修正。

### 4.2 并发与调度

- **周期交易重复执行/陈旧更新**：新增 `ExecuteRecurrence`（锁行 + 校验 active 与完整字段未变 + 插分录/改余额/推进周期同一事务）
  与 `UpdateRecurrenceIfUnchanged`；并发 `/run` 一个成功、一个 409；并发更新不会覆盖。
- **余额与存钱罐并发丢失更新**：余额变更统一走 `applyBalanceDeltas`；存钱罐存取走 `MovePiggyBank` 单事务，超额取出回滚。
- **首个注册与最后管理员竞态**：`RegisterUser` 锁 users 表并在同事务内判断首用户、赋管理员、认领遗留数据；
  `UpdateUserRole`/`DeleteUserAccount` 锁表并拒绝移除最后一个管理员。
- **自动预算滚动**：移除固定 5000 次上限，按周期算术/日历直接滚动到当前周期；`AdvanceBudgetPeriod` 以旧 `end_date` 做 CAS，
  避免陈旧滚动覆盖并发编辑。

### 4.3 认证与安全

- **TOTP 登录双解码 bug**：登录 handler 只解码一次请求体，验证码不再丢失。
- **TOTP 截断算法错误**：按 RFC 4226 使用末字节低 4 位作为动态截断偏移，并新增 RFC 6238 测试向量测试。
- **TOTP setup 静默关闭 2FA**：`SetupTOTPSecret` 锁行并拒绝已启用用户（409）；`EnableTOTP` 原子校验并启用。
- **TOTP 重放**：新增 `users.totp_last_used`，`VerifyLoginTOTP` 在行锁内匹配时间步、要求严格递增并原子写入；
  `EnableTOTP` 也消费启用验证码。
- **bootstrap token 比较**：改用 `crypto/subtle.ConstantTimeCompare`。

### 4.4 引用完整性与其余状态

- **删除分类/标签/预算/规则组**：改为事务内先清理交易/周期/规则引用（分类、预算、规则组置空；标签删除关联表），再删除本体。
- **规则布尔标志与规则组局部更新**：规则请求字段改为指针，支持 `true → false` 与清空组；规则组更新先读当前值，未提交的 `active`/`description` 保持不变。
- **Webhook 取消上下文**：投递记录与失败通知使用 `context.WithoutCancel` 持久化，客户端断开不会丢失投递状态。
- **附件**：上传失败/建记录失败删除临时文件；删除附件先删文件失败则保留记录，成功后再删记录。
- **CSV 标签解析**：标签解析失败时整行记错并跳过，不再创建缺少部分标签的交易。
- **交易关联可见性**：`ListTransactionLinks`/`GetTransactionLink` 过滤两端交易均已软删除的关联；交易恢复后关联重新可见。
- **通知已读单调**：`MarkNotificationRead` 移除可传 `false` 的参数，只允许未读→已读。
- **审计与测试**：新增 `internal/api/state_machine_test.go` 覆盖拆分身份、周期并发、TOTP 登录/重放/setup 守卫、
  首注册/最后管理员并发、已删除交易不可变、余额/存钱罐并发、预算滚动与规则标志、账户更新/删除不变量、引用清理与规则组局部更新。
  新增 `internal/api/property_test.go`、`internal/auth/property_test.go`、`internal/store/property_test.go` 将上述每个已修复缺陷
  转为随机化属性测试（共 12 组属性，覆盖账本生命周期、删除不可变、周期 exactly-once、余额/存钱罐守恒、首注册/最后管理员、
  预算滚动与规则标志、引用清理与账户不变量、账本修复幂等、Webhook 投递有界、TOTP setup/重放/RFC 向量、CSV 原子行与去重、
  附件生命周期、交易关联可见性）。

## 5. 验证

- `go test ./...`：全部通过（含新增属性测试）
- `go vet ./...`：通过
- `cd web && npm run build`：通过
- `TLA_JAR=/tmp/tla/tla2tools.jar specs/tla/run-tlc.sh`：43 个配置全部符合预期（22 反例 + 21 通过）
- 性能基准：`go test ./internal/store ./internal/api -run '^$' -bench .` 结果见 `docs/性能与属性测试报告.md`

## 6. 已知边界与后续

- Postgres 行锁与 `LOCK TABLE` 路径已在代码中实现，但本机未启动 Postgres 实例做真实并发集成测试；SQLite 路径由并发测试与 TLC 模型覆盖。
- TOTP 使用 ±1 个 30 秒窗口；`totp_last_used` 以时间步计数持久化，跨节点部署需依赖共享数据库时钟与行锁。
- `ledgerRepair` 以当前有效分录重算余额，修复前建议备份数据库；软删除交易仍被视为账户引用，因此会阻止删除对应账户。
- 已弃用的环境变量 Webhook 与 bootstrap token 仍保留到 v1.0，见 `docs/deprecations.md`。

## 7. 参考

- Leslie Lamport, *Specifying Systems: The TLA+ Language and Tools for Hardware and Software Engineers*
- TLA+ / TLC 官方项目：https://github.com/tlaplus/tlaplus
- RFC 4226（HOTP）与 RFC 6238（TOTP）
- 模型目录：`specs/tla/`
- 会话存档：`docs/会话存档/2026-12-21-代码库历史与架构分析.md`
