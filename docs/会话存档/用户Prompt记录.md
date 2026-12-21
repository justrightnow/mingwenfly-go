# 用户 Prompt 记录

所有会话中用户的原始输入按时间顺序记录于此。

## 功能开发

### 1. React 前端管理界面

- 日期时间：2026-12-21（会话归档整理时补录）
- 所属会话存档：[Firefly III 兼容功能补齐](2026-12-21-firefly兼容功能补齐.md)
- 任务类型：功能开发
- 涉及模块：前端（React）、报表、账户、交易
- 是否涉及代码修改：是
- 状态：已完成
- 关键词/标签：React、前端、管理界面
- 关联 PR/Issue：无
- 备注：首条 prompt

```text
做 React 前端管理界面；从账户、交易、报表三个核心页面开始。
```

### 2. 提交并推送

- 日期时间：2026-12-21（会话归档整理时补录）
- 所属会话存档：[Firefly III 兼容功能补齐](2026-12-21-firefly兼容功能补齐.md)
- 任务类型：配置与运维
- 涉及模块：CI/CD、前端
- 是否涉及代码修改：否
- 状态：已完成
- 关键词/标签：git、commit、push
- 关联 PR/Issue：无
- 备注：无

```text
commit push
```

### 3. Firefly III 对比补齐

- 日期时间：2026-12-21（会话归档整理时补录）
- 所属会话存档：[Firefly III 兼容功能补齐](2026-12-21-firefly兼容功能补齐.md)
- 任务类型：功能开发
- 涉及模块：后端、存储、规则引擎、报表、REST API
- 是否涉及代码修改：是
- 状态：进行中
- 关键词/标签：Firefly III、功能补齐、勤push
- 关联 PR/Issue：https://github.com/firefly-iii/firefly-iii
- 备注：用户选择继续使用 mingwenfly-go 仓库

```text
使用go语言，在我的github上新建一个开源项目，重写这个项目 ### 方案 A：兼容 Firefly III 的轻量重写 目标：保持功能接近、部署极简。Go 后端 + PostgreSQL/SQLite + React 前端 优先级：1. 账户、交易、转账、余额模型 2. 分类、标签、预算 3. 复式记账一致性校验 4. CSV 导入导出 5. 规则引擎 6. 周期交易 7. 报表 8. REST API 9. Webhook 与通知 10. 多用户与权限 https://github.com/firefly-iii/firefly-iii 对比还差哪些，逐一补上，勤push
```

## Bug 修复 / CI

### 4. 修复 CI / test 失败告警

- 日期时间：2026-12-21
- 所属会话存档：[Firefly III 兼容功能补齐](2026-12-21-firefly兼容功能补齐.md)
- 任务类型：Bug 修复
- 涉及模块：CI/CD、ledger 测试
- 是否涉及代码修改：是
- 状态：已完成
- 关键词/标签：CI、go vet、GitHub Actions
- 关联 PR/Issue：无
- 备注：CI 在 go vet 阶段因 append with no values 失败

```text
CI / test
Failed  也解决一下，老收到失败告警邮件
```

### 5. 继续补齐 Firefly 差异

- 日期时间：2026-12-21
- 所属会话存档：[Firefly III 兼容功能补齐](2026-12-21-firefly兼容功能补齐.md)
- 任务类型：功能开发
- 涉及模块：后端、存储、规则引擎、CSV、Webhook、REST API
- 是否涉及代码修改：是
- 状态：已完成
- 关键词/标签：Firefly III、批次 10、交易关联、对账、Webhook 重投
- 关联 PR/Issue：https://github.com/firefly-iii/firefly-iii
- 备注：实现交易关联、对账流程、交易更新接口与 Webhook 手动重投，并补充测试与文档

```text
继续
```

## 文档撰写

### 6. 补充中文 README

- 日期时间：2026-12-21
- 所属会话存档：[Firefly III 兼容功能补齐](2026-12-21-firefly兼容功能补齐.md)
- 任务类型：文档撰写
- 涉及模块：文档
- 是否涉及代码修改：否
- 状态：已完成
- 关键词/标签：README、中文文档
- 关联 PR/Issue：无
- 备注：新增 README.zh-CN.md，并在英文 README 中添加入口

```text
补上中文readme
```

### 7. 继续补齐交易拆分

- 日期时间：2026-12-21
- 所属会话存档：[Firefly III 兼容功能补齐](2026-12-21-firefly兼容功能补齐.md)
- 任务类型：功能开发
- 涉及模块：后端、存储、账本校验、报表、CSV、REST API
- 是否涉及代码修改：是
- 状态：已完成
- 关键词/标签：Firefly III、批次 11、交易拆分
- 关联 PR/Issue：https://github.com/firefly-iii/firefly-iii
- 备注：实现 splits 创建、多对分录校验与余额回滚、按对统计；新增预算、规则、周期交易、Webhook、通知前端页面；实现自动预算重置与可用预算接口，并增加 Webhook 自动重试

```text
继续
```

## 配置与运维

### 8. 发布 Release 版本

- 日期时间：2026-12-21
- 所属会话存档：[Firefly III 兼容功能补齐](2026-12-21-firefly兼容功能补齐.md)
- 任务类型：配置与运维
- 涉及模块：CI/CD、构建与发布、文档
- 是否涉及代码修改：是
- 状态：已完成
- 关键词/标签：release、GitHub Actions、交叉编译、版本号
- 关联 PR/Issue：无
- 备注：新增版本注入、release workflow 并发布 v0.2.0

```text
现在能否出一个release版本
```
