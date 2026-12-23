import type { MailOAuthProvider } from '../../api';
import { Button, Field, Input, Modal, Notice } from '../../components/ui';

interface MailOAuthConfigModalProps {
  provider: MailOAuthProvider | null;
  clientId: string;
  clientSecret: string;
  redirect: string;
  saving: boolean;
  onClientIdChange: (value: string) => void;
  onClientSecretChange: (value: string) => void;
  onRedirectChange: (value: string) => void;
  onClose: () => void;
  onSave: () => void;
}

export function MailOAuthConfigModal({
  provider,
  clientId,
  clientSecret,
  redirect,
  saving,
  onClientIdChange,
  onClientSecretChange,
  onRedirectChange,
  onClose,
  onSave,
}: MailOAuthConfigModalProps) {
  return (
      <Modal
        open={Boolean(provider)}
        onClose={onClose}
        eyebrow="OAUTH CONFIG"
        title={provider === 'gmail' ? '配置 Google OAuth 并授权 Gmail' : '配置 Microsoft OAuth 并授权 Outlook'}
        size="md"
        footer={
          <>
            <Button variant="secondary" onClick={onClose}>
              取消
            </Button>
            <Button loading={saving} onClick={onSave}>
              保存并跳转授权
            </Button>
          </>
        }
      >
        <div className="form-grid form-grid--single">
          <Notice tone="info">
            {provider === 'gmail'
              ? '在 Google Cloud Console 创建 OAuth Web 客户端，并将下方回调地址加入 Authorized redirect URIs；保存后将立即跳转 Google 登录授权。'
              : '在 Microsoft Entra 应用注册中创建 Web 客户端，并将下方回调地址加入重定向 URI；保存后将立即跳转 Microsoft 登录授权。'}
          </Notice>
          <Field label="Client ID *">
            <Input
              value={clientId}
              onChange={(e) => onClientIdChange(e.target.value)}
              placeholder="xxxxxxxx.apps.googleusercontent.com"
            />
          </Field>
          <Field label="Client Secret *">
            <Input
              type="password"
              value={clientSecret}
              onChange={(e) => onClientSecretChange(e.target.value)}
              placeholder="OAuth Client Secret"
            />
          </Field>
          <Field label="回调地址（需在 Provider 中登记）">
            <Input
              value={redirect}
              onChange={(e) => onRedirectChange(e.target.value)}
              placeholder={`${window.location.origin}/api/v1/mail/oauth/callback`}
            />
          </Field>
          <p className="small" style={{ color: 'var(--muted)' }}>
            {provider === 'gmail' ? (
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
  );
}
