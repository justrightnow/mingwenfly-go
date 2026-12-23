import type { Account, MailAccount } from '../../api';
import { Button, Field, Input, Modal, Notice, Select } from '../../components/ui';
import { isOAuthAccount, isOAuthConnected, mailProviderLabel } from './model';
import type { AccountForm } from './model';

interface MailAccountModalProps {
  open: boolean;
  editingAccount: MailAccount | null;
  form: AccountForm;
  setForm: (form: AccountForm) => void;
  ledgerAccounts: Account[];
  saving: boolean;
  onClose: () => void;
  onSave: () => void;
}

export function MailAccountModal({
  open,
  editingAccount,
  form,
  setForm,
  ledgerAccounts,
  saving,
  onClose,
  onSave,
}: MailAccountModalProps) {
  return (
      <Modal
        open={open}
        onClose={onClose}
        eyebrow="MAIL ACCOUNT"
        title={editingAccount ? '编辑邮箱账号' : '添加邮箱账号'}
        size="lg"
        footer={
          <>
            <Button variant="secondary" onClick={onClose}>
              取消
            </Button>
            <Button loading={saving} onClick={onSave}>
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

  );
}
