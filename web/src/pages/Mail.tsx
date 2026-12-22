import { useCallback, useEffect, useState } from 'react';
import {
  api,
  type Account,
  type ImportPreview,
  type MailAccount,
  type MailAccountInput,
  type MailAttachment,
  type MailMessage,
  type MailOAuthProvider,
  type MailOAuthProviders,
  type TransactionType,
} from '../api';
import { errorMessage, formatDateTime, transactionTypeLabels } from '../format';
import {
  Button,
  EmptyState,
  Field,
  Input,
  LoadingRows,
  Modal,
  Notice,
  PageHeader,
  Select,
} from '../components/ui';

interface AccountForm {
  name: string;
  email: string;
  imap_host: string;
  imap_port: string;
  imap_tls: boolean;
  username: string;
  password: string;
  folders: string;
  since_days: string;
  enabled: boolean;
  auto_import: boolean;
  withdrawal_source: string;
  withdrawal_destination: string;
  deposit_source: string;
  deposit_destination: string;
  currency: string;
  ignore_source_account: boolean;
  ignore_destination_account: boolean;
}

const emptyForm: AccountForm = {
  name: '',
  email: '',
  imap_host: '',
  imap_port: '993',
  imap_tls: true,
  username: '',
  password: '',
  folders: 'INBOX',
  since_days: '30',
  enabled: true,
  auto_import: false,
  withdrawal_source: '',
  withdrawal_destination: '',
  deposit_source: '',
  deposit_destination: '',
  currency: 'CNY',
  ignore_source_account: false,
  ignore_destination_account: false,
};

function mailProviderLabel(provider?: string): string {
  switch (provider) {
    case 'gmail':
      return 'Gmail';
    case 'outlook':
      return 'Outlook';
    default:
      return '密码';
  }
}

function oauthProviderName(provider: string | null | undefined): string {
  if (provider === 'gmail') return 'Gmail';
  if (provider === 'outlook') return 'Outlook';
  return '邮箱';
}

function isOAuthAccount(account: MailAccount | null): boolean {
  return Boolean(account && (account.provider === 'gmail' || account.provider === 'outlook' || account.has_oauth));
}

function isOAuthConnected(account: MailAccount | null): boolean {
  return Boolean(account && account.has_oauth);
}

function attachmentStatusLabel(status: string): string {
  switch (status) {
    case 'staged':
      return '待确认';
    case 'imported':
      return '已导入';
    case 'error':
      return '错误';
    default:
      return status;
  }
}

function attachmentStatusBadge(status: string): string {
  switch (status) {
    case 'imported':
      return 'badge badge--tx-deposit';
    case 'error':
      return 'badge badge--tx-withdrawal';
    default:
      return 'badge badge--tx-opening_balance';
  }
}

function previewStatusLabel(status: string): string {
  switch (status) {
    case 'ok':
      return '可导入';
    case 'error':
      return '错误';
    case 'duplicate':
      return '重复';
    case 'suspected_duplicate':
      return '疑似重复';
    case 'skip':
      return '跳过';
    default:
      return status;
  }
}

function previewStatusBadge(status: string): string {
  switch (status) {
    case 'ok':
      return 'badge badge--tx-deposit';
    case 'error':
      return 'badge badge--tx-withdrawal';
    case 'duplicate':
      return 'badge badge--tx-transfer';
    case 'suspected_duplicate':
      return 'badge badge--tx-opening_balance';
    default:
      return 'badge';
  }
}

function splitFolders(raw: string): string[] {
  const folders = raw
    .split(/[,，\n]/)
    .map((part) => part.trim())
    .filter(Boolean);
  return folders.length > 0 ? folders : ['INBOX'];
}

function buildTypeDefaults(form: AccountForm): Record<string, Record<string, string>> {
  const out: Record<string, Record<string, string>> = {};
  const add = (type: string, source: string, destination: string) => {
    const item: Record<string, string> = {};
    if (source.trim()) item.source_account = source.trim();
    if (destination.trim()) item.destination_account = destination.trim();
    if (Object.keys(item).length > 0) out[type] = item;
  };
  add('withdrawal', form.withdrawal_source, form.withdrawal_destination);
  add('deposit', form.deposit_source, form.deposit_destination);
  return out;
}

export function MailPage() {
  const [accounts, setAccounts] = useState<MailAccount[]>([]);
  const [ledgerAccounts, setLedgerAccounts] = useState<Account[]>([]);
  const [messages, setMessages] = useState<MailMessage[]>([]);
  const [filterAccount, setFilterAccount] = useState('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [syncing, setSyncing] = useState('');
  const [importingId, setImportingId] = useState('');
  const [oauthStarting, setOauthStarting] = useState<MailOAuthProvider | ''>('');
  const [oauthProviders, setOauthProviders] = useState<MailOAuthProviders | null>(null);
  const [oauthConfigProvider, setOauthConfigProvider] = useState<MailOAuthProvider | null>(null);
  const [oauthConfigClientId, setOauthConfigClientId] = useState('');
  const [oauthConfigClientSecret, setOauthConfigClientSecret] = useState('');
  const [oauthConfigRedirect, setOauthConfigRedirect] = useState('');
  const [savingOAuthConfig, setSavingOAuthConfig] = useState(false);

  const [accountModalOpen, setAccountModalOpen] = useState(false);
  const [editingAccount, setEditingAccount] = useState<MailAccount | null>(null);
  const [form, setForm] = useState<AccountForm>(emptyForm);
  const [saving, setSaving] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<MailAccount | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [disconnectTarget, setDisconnectTarget] = useState<MailAccount | null>(null);
  const [disconnecting, setDisconnecting] = useState(false);

  const [previewOpen, setPreviewOpen] = useState(false);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [previewAttachment, setPreviewAttachment] = useState<MailAttachment | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [mailAccounts, mailMessages, accs, providers] = await Promise.all([
        api.mailAccounts(),
        api.mailMessages(filterAccount || undefined),
        api.accounts(),
        api.mailOAuthProviders(),
      ]);
      setAccounts(mailAccounts);
      setMessages(mailMessages);
      setLedgerAccounts(accs);
      setOauthProviders(providers);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [filterAccount]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const status = params.get('oauth');
    const oauthError = params.get('oauth_error');
    const provider = params.get('provider');
    if (!status && !oauthError) return;
    if (status === 'success') {
      setNotice(`${oauthProviderName(provider)} 授权成功，邮箱账号已添加，可点击“同步”拉取账单`);
    }
    if (oauthError) {
      setError(`邮箱授权失败：${oauthError}`);
    }
    window.history.replaceState({}, '', '/mail');
  }, []);

  function accountName(id: string): string {
    return accounts.find((a) => a.id === id)?.name || id;
  }

  function openCreateAccount() {
    setEditingAccount(null);
    setForm({ ...emptyForm });
    setAccountModalOpen(true);
  }

  function openEditAccount(account: MailAccount) {
    const td = account.type_defaults ?? {};
    setEditingAccount(account);
    setForm({
      name: account.name,
      email: account.email,
      imap_host: account.imap_host,
      imap_port: String(account.imap_port || 993),
      imap_tls: account.imap_tls,
      username: account.username,
      password: '',
      folders: (account.folders ?? ['INBOX']).join(', '),
      since_days: String(account.since_days || 30),
      enabled: account.enabled,
      auto_import: account.auto_import,
      withdrawal_source: td.withdrawal?.source_account ?? '',
      withdrawal_destination: td.withdrawal?.destination_account ?? '',
      deposit_source: td.deposit?.source_account ?? '',
      deposit_destination: td.deposit?.destination_account ?? '',
      currency: account.defaults?.currency ?? 'CNY',
      ignore_source_account: account.mapping?.source_account === '',
      ignore_destination_account: account.mapping?.destination_account === '',
    });
    setAccountModalOpen(true);
  }

  async function saveAccount() {
    if (!form.email.trim() || !form.imap_host.trim()) {
      setError('邮箱地址和 IMAP 服务器必填');
      return;
    }
    if (!editingAccount && !form.password.trim()) {
      setError('新建邮箱需要填写密码或应用专用密码');
      return;
    }
    setSaving(true);
    setError('');
    setNotice('');
    try {
      const port = Number(form.imap_port) || 993;
      const sinceDays = Number(form.since_days) || 30;
      const mapping: Record<string, string> = { ...(editingAccount?.mapping ?? {}) };
      if (form.ignore_source_account) mapping.source_account = '';
      else if (mapping.source_account === '') delete mapping.source_account;
      if (form.ignore_destination_account) mapping.destination_account = '';
      else if (mapping.destination_account === '') delete mapping.destination_account;
      const input: MailAccountInput = {
        name: form.name.trim(),
        email: form.email.trim(),
        imap_host: form.imap_host.trim(),
        imap_port: port,
        imap_tls: form.imap_tls,
        username: form.username.trim(),
        folders: splitFolders(form.folders),
        since_days: sinceDays,
        enabled: form.enabled,
        auto_import: form.auto_import,
        mapping,
        defaults: form.currency.trim() ? { currency: form.currency.trim().toUpperCase() } : {},
        type_defaults: buildTypeDefaults(form),
      };
      if (form.password.trim() && !isOAuthAccount(editingAccount)) input.password = form.password;
      if (editingAccount) {
        await api.updateMailAccount(editingAccount.id, input);
        setNotice(`已更新邮箱「${input.name || input.email}」`);
      } else {
        await api.createMailAccount(input);
        setNotice(`已添加邮箱「${input.name || input.email}」`);
      }
      setAccountModalOpen(false);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function startOAuth(provider: MailOAuthProvider) {
    const configured = provider === 'gmail'
      ? oauthProviders?.providers?.gmail?.configured
      : oauthProviders?.providers?.outlook?.configured;
    if (!configured) {
      setOauthConfigProvider(provider);
      setOauthConfigClientId('');
      setOauthConfigClientSecret('');
      setOauthConfigRedirect(oauthProviders?.redirect_url || `${window.location.origin}/api/v1/mail/oauth/callback`);
      return;
    }
    setOauthStarting(provider);
    setError('');
    setNotice('');
    try {
      const res = await api.startMailOAuth(provider);
      window.location.assign(res.auth_url);
    } catch (err) {
      setError(errorMessage(err));
      setOauthStarting('');
    }
  }

  async function saveOAuthConfigAndContinue() {
    if (!oauthConfigProvider) return;
    if (!oauthConfigClientId.trim() || !oauthConfigClientSecret.trim()) {
      setError('请填写 Client ID 和 Client Secret');
      return;
    }
    setSavingOAuthConfig(true);
    setError('');
    setNotice('');
    try {
      const providers = await api.saveMailOAuthConfig({
        provider: oauthConfigProvider,
        client_id: oauthConfigClientId.trim(),
        client_secret: oauthConfigClientSecret.trim(),
        redirect_url: oauthConfigRedirect.trim(),
      });
      setOauthProviders(providers);
      const res = await api.startMailOAuth(oauthConfigProvider);
      window.location.assign(res.auth_url);
    } catch (err) {
      setError(errorMessage(err));
      setSavingOAuthConfig(false);
    }
  }

  async function syncAccount(account: MailAccount, full = false) {
    const key = `${account.id}:${full ? 'full' : 'incremental'}`;
    setSyncing(key);
    setError('');
    setNotice('');
    try {
      const res = await api.syncMailAccount(account.id, full);
      const parts = [
        `扫描 ${res.scanned_messages} 封邮件，保存 ${res.stored_messages} 封账单邮件，暂存 ${res.staged_attachments} 个附件`,
      ];
      if (res.imported_attachments > 0) parts.push(`自动导入 ${res.imported_attachments} 个附件`);
      if (res.errors && res.errors.length > 0) {
        parts.push(`错误 ${res.errors.length} 条：${res.errors.slice(0, 2).join('；')}`);
      }
      setNotice(parts.join('，'));
      await load();
    } catch (err) {
      setError(errorMessage(err));
      await load();
    } finally {
      setSyncing('');
    }
  }

  async function confirmDisconnectOAuth() {
    if (!disconnectTarget) return;
    setDisconnecting(true);
    setError('');
    setNotice('');
    try {
      const res = await api.disconnectMailOAuth(disconnectTarget.id);
      const base = `已断开「${disconnectTarget.name || disconnectTarget.email}」的 OAuth 授权`;
      setNotice(res.warning ? `${base}（远端撤销提示：${res.warning}）` : `${base}，可随时重新授权`);
      setDisconnectTarget(null);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setDisconnecting(false);
    }
  }

  async function confirmDeleteAccount() {
    if (!deleteTarget) return;
    setDeleting(true);
    setError('');
    try {
      await api.deleteMailAccount(deleteTarget.id);
      setNotice(`已删除邮箱「${deleteTarget.name || deleteTarget.email}」及其同步记录`);
      if (filterAccount === deleteTarget.id) setFilterAccount('');
      setDeleteTarget(null);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setDeleting(false);
    }
  }

  async function openPreview(attachment: MailAttachment) {
    setPreviewAttachment(attachment);
    setPreview(null);
    setPreviewOpen(true);
    setPreviewLoading(true);
    setError('');
    try {
      setPreview(await api.previewMailAttachment(attachment.id));
    } catch (err) {
      setError(errorMessage(err));
      setPreviewOpen(false);
    } finally {
      setPreviewLoading(false);
    }
  }

  async function importAttachment(attachment: MailAttachment, closePreview = false) {
    setImportingId(attachment.id);
    setError('');
    setNotice('');
    try {
      const batch = await api.importMailAttachment(attachment.id);
      const parts = [`导入完成：成功 ${batch.imported_transactions} 笔`];
      if (batch.skipped_duplicates > 0) parts.push(`跳过重复 ${batch.skipped_duplicates} 笔`);
      if (batch.skipped_suspected > 0) parts.push(`跳过疑似重复 ${batch.skipped_suspected} 笔`);
      if (batch.error_count > 0) parts.push(`错误 ${batch.error_count} 行`);
      setNotice(parts.join('，'));
      if (closePreview) setPreviewOpen(false);
      await load();
    } catch (err) {
      setError(errorMessage(err));
      await load();
    } finally {
      setImportingId('');
    }
  }

  const syncingAny = syncing !== '';
  const gmailConfigured = oauthProviders?.providers?.gmail?.configured ?? false;
  const outlookConfigured = oauthProviders?.providers?.outlook?.configured ?? false;

  return (
    <div className="page">
      <PageHeader
        index="12"
        eyebrow="MAIL / 邮箱"
        title="邮箱账单同步"
        description="配置 IMAP 邮箱后自动拉取历史与增量邮件，提取 CSV/TSV 账单附件。支持 Gmail / Outlook OAuth 授权，也支持普通 IMAP 应用专用密码。附件先进入待确认队列，预览后再入账；也可开启自动导入。"
        actions={
          <>
            <Button
              variant="secondary"
              loading={oauthStarting === 'gmail'}
              disabled={oauthStarting !== '' && oauthStarting !== 'gmail'}
              title={gmailConfigured ? '使用 Google 账号登录并授权 Gmail' : '点击后将提示配置 GOOGLE_OAUTH_CLIENT_ID / GOOGLE_OAUTH_CLIENT_SECRET'}
              onClick={() => void startOAuth('gmail')}
            >
              Google 登录授权 Gmail
            </Button>
            <Button
              variant="secondary"
              loading={oauthStarting === 'outlook'}
              disabled={oauthStarting !== '' && oauthStarting !== 'outlook'}
              title={outlookConfigured ? '使用 Microsoft 账号登录并授权 Outlook' : '点击后将提示配置 MICROSOFT_OAUTH_CLIENT_ID / MICROSOFT_OAUTH_CLIENT_SECRET'}
              onClick={() => void startOAuth('outlook')}
            >
              Microsoft 登录授权 Outlook
            </Button>
            <Button onClick={openCreateAccount}>添加邮箱</Button>
          </>
        }
      />

      {error ? <Notice tone="error">{error}</Notice> : null}
      {notice ? <Notice tone="success">{notice}</Notice> : null}

      <section className="sheet" style={{ padding: 20 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', marginBottom: 12, gap: 12, flexWrap: 'wrap' }}>
          <div>
            <h2 style={{ fontSize: 18 }}>邮箱账号</h2>
            <p className="small" style={{ color: 'var(--muted)' }}>
              密码和 OAuth 令牌均使用服务端密钥加密保存；点击上方按钮会跳转到 Google / Microsoft 登录并授权对应邮箱；未配置凭据时会先弹出配置窗口，保存后立即跳转授权。其他邮箱建议使用应用专用密码。后台按 MAIL_SYNC_INTERVAL 自动同步。
            </p>
            {oauthProviders && (!gmailConfigured || !outlookConfigured) ? (
              <p className="small" style={{ color: 'var(--muted)', marginTop: 4 }}>
                OAuth 配置：Gmail {gmailConfigured ? '已配置' : '未配置'} · Outlook {outlookConfigured ? '已配置' : '未配置'}
                {oauthProviders.redirect_url ? (
                  <>
                    {' '}· 回调地址 <span className="mono">{oauthProviders.redirect_url}</span>
                  </>
                ) : null}
              </p>
            ) : null}
          </div>
        </div>
        {loading && accounts.length === 0 ? (
          <LoadingRows rows={3} />
        ) : accounts.length === 0 ? (
          <EmptyState
            title="还没有配置邮箱"
            description="添加一个支持 IMAP 的邮箱（QQ 邮箱、163、Gmail、Outlook 等），即可同步其中的账单附件。"
            action={<Button onClick={openCreateAccount}>添加第一个邮箱</Button>}
          />
        ) : (
          <div className="table-wrap">
            <table className="ledger-table ledger-table--compact">
              <thead>
                <tr>
                  <th>邮箱</th>
                  <th>IMAP</th>
                  <th>状态</th>
                  <th>上次同步</th>
                  <th className="actions-col">操作</th>
                </tr>
              </thead>
              <tbody>
                {accounts.map((account) => (
                  <tr key={account.id}>
                    <td>
                      <span className="cell-strong">{account.name || account.email}</span>
                      <span className="cell-sub">
                        {account.email}
                        {isOAuthAccount(account) ? ` · ${mailProviderLabel(account.provider)} OAuth` : ' · IMAP 密码'}
                      </span>
                    </td>
                    <td>
                      <span className="mono small">
                        {account.imap_host}:{account.imap_port}
                      </span>
                      <span className="cell-sub">
                        {account.imap_tls ? 'TLS' : 'STARTTLS'} · {account.folders.join(', ')}
                      </span>
                    </td>
                    <td>
                      <span className={account.enabled ? 'badge badge--tx-deposit' : 'badge'}>
                        {account.enabled ? '已启用' : '已停用'}
                      </span>
                      {isOAuthAccount(account) && isOAuthConnected(account) ? (
                        <span className="badge badge--tx-transfer">{mailProviderLabel(account.provider)} OAuth</span>
                      ) : null}
                      {isOAuthAccount(account) && !isOAuthConnected(account) ? (
                        <span className="badge badge--tx-withdrawal">OAuth 未授权</span>
                      ) : null}
                      {account.auto_import ? <span className="badge badge--tx-opening_balance">自动导入</span> : null}
                      {account.last_error ? (
                        <span className="cell-sub" style={{ color: 'var(--negative)' }}>
                          {account.last_error}
                        </span>
                      ) : null}
                    </td>
                    <td className="date-cell">
                      {account.last_sync_at ? formatDateTime(account.last_sync_at) : '尚未同步'}
                    </td>
                    <td className="actions-col">
                      <button
                        className="mini-btn"
                        disabled={syncingAny}
                        onClick={() => void syncAccount(account)}
                      >
                        {syncing === `${account.id}:incremental` ? '同步中…' : '同步'}
                      </button>
                      <button
                        className="mini-btn"
                        disabled={syncingAny}
                        title={`按 since_days=${account.since_days} 重新拉取历史邮件`}
                        onClick={() => void syncAccount(account, true)}
                      >
                        {syncing === `${account.id}:full` ? '全量中…' : '全量'}
                      </button>
                      {isOAuthConnected(account) ? (
                        <button className="mini-btn" onClick={() => setDisconnectTarget(account)}>
                          断开授权
                        </button>
                      ) : null}
                      <button className="mini-btn" onClick={() => openEditAccount(account)}>
                        编辑
                      </button>
                      <button className="mini-btn" onClick={() => setDeleteTarget(account)}>
                        删除
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section style={{ marginTop: 24 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 10, gap: 12, flexWrap: 'wrap' }}>
          <div>
            <h2 style={{ fontSize: 18 }}>已同步账单邮件</h2>
            <p className="small" style={{ color: 'var(--muted)' }}>
              只保存包含 CSV/TSV 附件的邮件；每个附件可单独预览和导入，重复导入同一附件不会重复生成批次。
            </p>
          </div>
          <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
            <Select value={filterAccount} onChange={(e) => setFilterAccount(e.target.value)} style={{ minWidth: 180 }}>
              <option value="">全部邮箱</option>
              {accounts.map((account) => (
                <option key={account.id} value={account.id}>
                  {account.name || account.email}
                </option>
              ))}
            </Select>
            <Button variant="secondary" onClick={() => void load()}>
              刷新
            </Button>
          </div>
        </div>
        {loading && messages.length === 0 ? (
          <LoadingRows rows={4} />
        ) : messages.length === 0 ? (
          <EmptyState
            title="暂无账单邮件"
            description="点击邮箱账号的“同步”按钮，或等待后台自动同步。同步到的 CSV/TSV 账单附件会显示在这里。"
          />
        ) : (
          <div className="sheet">
            <div className="table-wrap">
              <table className="ledger-table ledger-table--compact">
                <thead>
                  <tr>
                    <th>时间</th>
                    <th>邮箱</th>
                    <th>邮件</th>
                    <th>账单附件</th>
                  </tr>
                </thead>
                <tbody>
                  {messages.map((message) => (
                    <tr key={message.id}>
                      <td className="date-cell">{formatDateTime(message.received_at)}</td>
                      <td>
                        <span className="cell-strong">{accountName(message.account_id)}</span>
                        <span className="cell-sub">
                          {message.folder} · UID {message.uid}
                        </span>
                      </td>
                      <td>
                        <span className="cell-strong">{message.subject || '（无主题）'}</span>
                        <span className="cell-sub">{message.sender}</span>
                      </td>
                      <td>
                        {(message.attachments ?? []).map((attachment) => (
                          <div
                            key={attachment.id}
                            style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap', marginBottom: 6 }}
                          >
                            <span className="mono small">{attachment.filename}</span>
                            <span className={attachmentStatusBadge(attachment.status)}>
                              {attachmentStatusLabel(attachment.status)}
                            </span>
                            {attachment.import_batch_id ? (
                              <span className="cell-sub mono">批次 {attachment.import_batch_id.slice(0, 8)}</span>
                            ) : null}
                            {attachment.error ? (
                              <span className="small" style={{ color: 'var(--negative)' }}>
                                {attachment.error}
                              </span>
                            ) : null}
                            <button className="mini-btn" onClick={() => void openPreview(attachment)}>
                              预览
                            </button>
                            {attachment.status !== 'imported' ? (
                              <button
                                className="mini-btn"
                                disabled={importingId === attachment.id}
                                onClick={() => void importAttachment(attachment)}
                              >
                                {importingId === attachment.id ? '导入中…' : '导入'}
                              </button>
                            ) : null}
                          </div>
                        ))}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </section>

      <Modal
        open={accountModalOpen}
        onClose={() => setAccountModalOpen(false)}
        eyebrow="MAIL ACCOUNT"
        title={editingAccount ? '编辑邮箱账号' : '添加邮箱账号'}
        size="lg"
        footer={
          <>
            <Button variant="secondary" onClick={() => setAccountModalOpen(false)}>
              取消
            </Button>
            <Button loading={saving} onClick={() => void saveAccount()}>
              保存
            </Button>
          </>
        }
      >
        <div style={{ display: 'grid', gap: 14 }}>
          {isOAuthAccount(editingAccount) && isOAuthConnected(editingAccount) ? (
            <Notice tone="success">
              此邮箱通过 {mailProviderLabel(editingAccount?.provider)} OAuth 授权，无需填写密码。授权令牌已加密保存；如需更换账号或重新授权，请关闭后点击页面上方的授权按钮。
            </Notice>
          ) : null}
          {isOAuthAccount(editingAccount) && !isOAuthConnected(editingAccount) ? (
            <Notice tone="error">
              {mailProviderLabel(editingAccount?.provider)} OAuth 授权已断开。请关闭后点击页面上方对应授权按钮重新连接。
            </Notice>
          ) : null}
          <div className="form-grid">
            <Field label="名称">
              <Input
                value={form.name}
                placeholder="例如：支付宝账单邮箱"
                onChange={(e) => setForm({ ...form, name: e.target.value })}
              />
            </Field>
            <Field label="邮箱地址 *">
              <Input
                type="email"
                value={form.email}
                placeholder="me@example.com"
                disabled={isOAuthAccount(editingAccount)}
                onChange={(e) => setForm({ ...form, email: e.target.value })}
              />
            </Field>
            <Field label="IMAP 服务器 *">
              <Input
                value={form.imap_host}
                placeholder="imap.example.com"
                onChange={(e) => setForm({ ...form, imap_host: e.target.value })}
              />
            </Field>
            <Field label="IMAP 端口">
              <Input
                type="number"
                value={form.imap_port}
                onChange={(e) => setForm({ ...form, imap_port: e.target.value })}
              />
            </Field>
            <Field label="用户名" hint="留空默认使用邮箱地址">
              <Input
                value={form.username}
                placeholder="me@example.com"
                onChange={(e) => setForm({ ...form, username: e.target.value })}
              />
            </Field>
            {!isOAuthAccount(editingAccount) ? (
              <Field label="密码 / 应用专用密码" hint={editingAccount ? '留空保持不变' : 'QQ/163 等邮箱建议使用应用专用密码'}>
                <Input
                  type="password"
                  value={form.password}
                  placeholder={editingAccount ? '留空保持不变' : '应用专用密码'}
                  onChange={(e) => setForm({ ...form, password: e.target.value })}
                />
              </Field>
            ) : null}
            <Field label="文件夹" hint="逗号分隔，默认 INBOX">
              <Input
                value={form.folders}
                placeholder="INBOX, Bills"
                onChange={(e) => setForm({ ...form, folders: e.target.value })}
              />
            </Field>
            <Field label="首次同步历史天数" hint="仅首次或全量同步时生效">
              <Input
                type="number"
                min={1}
                value={form.since_days}
                onChange={(e) => setForm({ ...form, since_days: e.target.value })}
              />
            </Field>
            <Field label="默认币种">
              <Input
                value={form.currency}
                placeholder="CNY"
                onChange={(e) => setForm({ ...form, currency: e.target.value })}
              />
            </Field>
          </div>

          <div className="check-group">
            <label className="check">
              <input
                type="checkbox"
                checked={form.imap_tls}
                onChange={(e) => setForm({ ...form, imap_tls: e.target.checked })}
              />
              <span>使用隐式 TLS（993 端口）；关闭则使用 STARTTLS</span>
            </label>
            <label className="check">
              <input
                type="checkbox"
                checked={form.enabled}
                onChange={(e) => setForm({ ...form, enabled: e.target.checked })}
              />
              <span>启用后台自动同步</span>
            </label>
            <label className="check">
              <input
                type="checkbox"
                checked={form.auto_import}
                onChange={(e) => setForm({ ...form, auto_import: e.target.checked })}
              />
              <span>同步后自动导入 CSV 附件（需配置下方默认账户）</span>
            </label>
          </div>

          <div className="check-group">
            <label className="check">
              <input
                type="checkbox"
                checked={form.ignore_source_account}
                onChange={(e) => setForm({ ...form, ignore_source_account: e.target.checked })}
              />
              <span>忽略账单中的付款账户列（支付宝/微信“收/付款方式”等，改用下方默认付款账户）</span>
            </label>
            <label className="check">
              <input
                type="checkbox"
                checked={form.ignore_destination_account}
                onChange={(e) => setForm({ ...form, ignore_destination_account: e.target.checked })}
              />
              <span>忽略账单中的收款账户列（改用下方默认对方账户）</span>
            </label>
          </div>

          <div>
            <h3 style={{ fontSize: 15, marginBottom: 8 }}>自动导入默认账户</h3>
            <p className="small" style={{ color: 'var(--muted)', marginBottom: 10 }}>
              用于支付宝/微信等没有对方账户列的账单；手动预览/导入时也会复用这里的默认账户。
            </p>
            <div className="form-grid">
              <Field label="支出默认付款账户">
                <Select
                  value={form.withdrawal_source}
                  onChange={(e) => setForm({ ...form, withdrawal_source: e.target.value })}
                >
                  <option value="">不设置</option>
                  {ledgerAccounts.map((a) => (
                    <option key={a.id} value={a.name}>
                      {a.name}（{a.type} · {a.currency}）
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="支出默认对方账户">
                <Select
                  value={form.withdrawal_destination}
                  onChange={(e) => setForm({ ...form, withdrawal_destination: e.target.value })}
                >
                  <option value="">不设置</option>
                  {ledgerAccounts.map((a) => (
                    <option key={a.id} value={a.name}>
                      {a.name}（{a.type} · {a.currency}）
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="收入默认入账账户">
                <Select
                  value={form.deposit_source}
                  onChange={(e) => setForm({ ...form, deposit_source: e.target.value })}
                >
                  <option value="">不设置</option>
                  {ledgerAccounts.map((a) => (
                    <option key={a.id} value={a.name}>
                      {a.name}（{a.type} · {a.currency}）
                    </option>
                  ))}
                </Select>
              </Field>
              <Field label="收入默认对方账户">
                <Select
                  value={form.deposit_destination}
                  onChange={(e) => setForm({ ...form, deposit_destination: e.target.value })}
                >
                  <option value="">不设置</option>
                  {ledgerAccounts.map((a) => (
                    <option key={a.id} value={a.name}>
                      {a.name}（{a.type} · {a.currency}）
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
          </div>
        </div>
      </Modal>

      <Modal
        open={previewOpen}
        onClose={() => setPreviewOpen(false)}
        eyebrow="MAIL ATTACHMENT"
        title={previewAttachment ? `预览：${previewAttachment.filename}` : '预览账单附件'}
        size="lg"
        footer={
          <>
            <Button variant="secondary" onClick={() => setPreviewOpen(false)}>
              关闭
            </Button>
            {previewAttachment && preview ? (
              <Button
                loading={importingId === previewAttachment.id}
                onClick={() => void importAttachment(previewAttachment, true)}
              >
                导入此附件
              </Button>
            ) : null}
          </>
        }
      >
        {previewLoading ? (
          <LoadingRows rows={4} />
        ) : preview ? (
          <div style={{ display: 'grid', gap: 12 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
              <div>
                <strong>{preview.filename}</strong>
                <div className="small" style={{ color: 'var(--muted)' }}>
                  共 {preview.total_rows} 行{preview.truncated ? '，仅显示前 500 行' : ''}
                </div>
              </div>
              <div className="check-group" style={{ paddingTop: 0, flexWrap: 'wrap' }}>
                <span className="badge badge--tx-deposit">可导入 {preview.summary.ok}</span>
                <span className="badge badge--tx-withdrawal">错误 {preview.summary.errors}</span>
                <span className="badge badge--tx-transfer">重复 {preview.summary.exact_duplicates}</span>
                <span className="badge badge--tx-opening_balance">
                  疑似重复 {preview.summary.suspected_duplicates}
                </span>
                <span className="badge">跳过 {preview.summary.skipped}</span>
              </div>
            </div>
            {preview.missing_fields && preview.missing_fields.length > 0 ? (
              <Notice tone="error">
                尚未映射必填字段：{preview.missing_fields.join('、')}。请编辑邮箱账号补齐默认账户后重试。
              </Notice>
            ) : null}
            <div className="table-wrap">
              <table className="ledger-table ledger-table--compact">
                <thead>
                  <tr>
                    <th>行</th>
                    <th>状态</th>
                    <th>日期</th>
                    <th>类型</th>
                    <th>付款 → 收款</th>
                    <th className="num">金额</th>
                    <th>描述</th>
                    <th>提示</th>
                  </tr>
                </thead>
                <tbody>
                  {preview.rows.map((row) => {
                    const p = row.parsed;
                    return (
                      <tr key={row.row_number}>
                        <td className="mono">{row.row_number}</td>
                        <td>
                          <span className={previewStatusBadge(row.status)}>{previewStatusLabel(row.status)}</span>
                        </td>
                        <td className="date-cell">{p.date || '—'}</td>
                        <td>{p.type ? transactionTypeLabels[p.type as TransactionType] ?? p.type : '—'}</td>
                        <td>
                          <span className="cell-strong">{p.source_account || '—'}</span>
                          <span className="cell-sub">→ {p.destination_account || '—'}</span>
                        </td>
                        <td className="num mono">{p.amount ? `${p.amount} ${p.currency}` : '—'}</td>
                        <td className="clamp" title={p.description}>
                          {p.description || '—'}
                        </td>
                        <td style={{ maxWidth: 240 }}>
                          {row.errors?.length ? (
                            <span className="small" style={{ color: 'var(--negative)' }}>
                              {row.errors.join('；')}
                            </span>
                          ) : row.duplicate_message ? (
                            <span className="small" style={{ color: 'var(--muted)' }}>
                              {row.duplicate_message}
                            </span>
                          ) : row.skip_reason ? (
                            <span className="small" style={{ color: 'var(--muted)' }}>
                              {row.skip_reason}
                            </span>
                          ) : (
                            <span className="small" style={{ color: 'var(--muted)' }}>
                              —
                            </span>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </div>
        ) : null}
      </Modal>

      <Modal
        open={Boolean(disconnectTarget)}
        onClose={() => setDisconnectTarget(null)}
        eyebrow="DISCONNECT OAUTH"
        title="断开此邮箱的 OAuth 授权？"
        size="sm"
        footer={
          <>
            <Button variant="secondary" onClick={() => setDisconnectTarget(null)}>
              取消
            </Button>
            <Button variant="danger" loading={disconnecting} onClick={() => void confirmDisconnectOAuth()}>
              确认断开
            </Button>
          </>
        }
      >
        <p>
          将清除「{disconnectTarget?.name || disconnectTarget?.email}」保存在本地的 OAuth 令牌，并尝试通知 Provider 撤销授权；邮箱配置、已同步邮件和已导入交易会保留。之后需重新授权才能继续同步。
        </p>
      </Modal>

      <Modal
        open={Boolean(deleteTarget)}
        onClose={() => setDeleteTarget(null)}
        eyebrow="DELETE MAILBOX"
        title="删除此邮箱账号？"
        size="sm"
        footer={
          <>
            <Button variant="secondary" onClick={() => setDeleteTarget(null)}>
              取消
            </Button>
            <Button variant="danger" loading={deleting} onClick={() => void confirmDeleteAccount()}>
              确认删除
            </Button>
          </>
        }
      >
        <p>
          将删除邮箱「{deleteTarget?.name || deleteTarget?.email}」的配置、已同步邮件和附件记录。已导入到账本的交易不会被删除。
        </p>
      </Modal>
      <Modal
        open={Boolean(oauthConfigProvider)}
        onClose={() => setOauthConfigProvider(null)}
        eyebrow="OAUTH CONFIG"
        title={oauthConfigProvider === 'gmail' ? '配置 Google OAuth 并授权 Gmail' : '配置 Microsoft OAuth 并授权 Outlook'}
        size="md"
        footer={
          <>
            <Button variant="secondary" onClick={() => setOauthConfigProvider(null)}>
              取消
            </Button>
            <Button loading={savingOAuthConfig} onClick={() => void saveOAuthConfigAndContinue()}>
              保存并跳转授权
            </Button>
          </>
        }
      >
        <div className="form-grid form-grid--single">
          <Notice tone="info">
            {oauthConfigProvider === 'gmail'
              ? '在 Google Cloud Console 创建 OAuth Web 客户端，并将下方回调地址加入 Authorized redirect URIs；保存后将立即跳转 Google 登录授权。'
              : '在 Microsoft Entra 应用注册中创建 Web 客户端，并将下方回调地址加入重定向 URI；保存后将立即跳转 Microsoft 登录授权。'}
          </Notice>
          <Field label="Client ID *">
            <Input
              value={oauthConfigClientId}
              onChange={(e) => setOauthConfigClientId(e.target.value)}
              placeholder="xxxxxxxx.apps.googleusercontent.com"
            />
          </Field>
          <Field label="Client Secret *">
            <Input
              type="password"
              value={oauthConfigClientSecret}
              onChange={(e) => setOauthConfigClientSecret(e.target.value)}
              placeholder="OAuth Client Secret"
            />
          </Field>
          <Field label="回调地址（需在 Provider 中登记）">
            <Input
              value={oauthConfigRedirect}
              onChange={(e) => setOauthConfigRedirect(e.target.value)}
              placeholder={`${window.location.origin}/api/v1/mail/oauth/callback`}
            />
          </Field>
          <p className="small" style={{ color: 'var(--muted)' }}>
            {oauthConfigProvider === 'gmail' ? (
              <a href="https://console.cloud.google.com/apis/credentials" target="_blank" rel="noreferrer">
                打开 Google Cloud Console 凭据页面
              </a>
            ) : (
              <a href="https://portal.azure.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade" target="_blank" rel="noreferrer">
                打开 Microsoft Entra 应用注册
              </a>
            )}
            {' '}· 凭据会加密保存在服务端，之后点击授权按钮将直接跳转登录。
          </p>
        </div>
      </Modal>
    </div>
  );
}
