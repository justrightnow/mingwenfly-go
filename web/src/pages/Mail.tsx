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
} from '../api';
import { errorMessage, formatDateTime } from '../format';
import {
  Button,
  EmptyState,
  LoadingRows,
  Notice,
  PageHeader,
  Select,
} from '../components/ui';
import { MailAccountModal } from '../features/mail/MailAccountModal';
import { MailConfirmModals } from '../features/mail/MailConfirmModals';
import { MailOAuthConfigModal } from '../features/mail/MailOAuthConfigModal';
import { MailPreviewModal } from '../features/mail/MailPreviewModal';
import { attachmentStatusBadge, attachmentStatusLabel, buildTypeDefaults, emptyForm, isOAuthAccount, isOAuthConnected, mailProviderLabel, oauthProviderName, splitFolders } from '../features/mail/model';
import type { AccountForm } from '../features/mail/model';
import { usePageStatus } from '../features/usePageStatus';

export function MailPage() {
  const [accounts, setAccounts] = useState<MailAccount[]>([]);
  const [ledgerAccounts, setLedgerAccounts] = useState<Account[]>([]);
  const [messages, setMessages] = useState<MailMessage[]>([]);
  const [filterAccount, setFilterAccount] = useState('');
  const [loading, setLoading] = useState(true);
  const { error, setError, notice, setNotice } = usePageStatus();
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

      <MailAccountModal
        open={accountModalOpen}
        editingAccount={editingAccount}
        form={form}
        setForm={setForm}
        ledgerAccounts={ledgerAccounts}
        saving={saving}
        onClose={() => setAccountModalOpen(false)}
        onSave={() => void saveAccount()}
      />

      <MailPreviewModal
        open={previewOpen}
        previewAttachment={previewAttachment}
        preview={preview}
        previewLoading={previewLoading}
        importingId={importingId}
        onClose={() => setPreviewOpen(false)}
        onImport={(attachment) => void importAttachment(attachment, true)}
      />

      <MailConfirmModals
        disconnectTarget={disconnectTarget}
        deleteTarget={deleteTarget}
        disconnecting={disconnecting}
        deleting={deleting}
        onDisconnectClose={() => setDisconnectTarget(null)}
        onDisconnectConfirm={() => void confirmDisconnectOAuth()}
        onDeleteClose={() => setDeleteTarget(null)}
        onDeleteConfirm={() => void confirmDeleteAccount()}
      />

      <MailOAuthConfigModal
        provider={oauthConfigProvider}
        clientId={oauthConfigClientId}
        clientSecret={oauthConfigClientSecret}
        redirect={oauthConfigRedirect}
        saving={savingOAuthConfig}
        onClientIdChange={setOauthConfigClientId}
        onClientSecretChange={setOauthConfigClientSecret}
        onRedirectChange={setOauthConfigRedirect}
        onClose={() => setOauthConfigProvider(null)}
        onSave={() => void saveOAuthConfigAndContinue()}
      />
    </div>
  );
}
