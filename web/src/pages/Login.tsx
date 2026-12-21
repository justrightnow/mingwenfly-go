import { useState, type FormEvent } from 'react';
import { api, ApiError, setToken } from '../api';
import { errorMessage } from '../format';
import { Button, Field, Input, Notice } from '../components/ui';

export function LoginPage({ onSuccess }: { onSuccess: () => void }) {
  const [mode, setMode] = useState<'login' | 'register'>('login');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [registered, setRegistered] = useState('');

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError('');
    setRegistered('');
    if (!email.trim() || !password) {
      setError('请输入邮箱和密码');
      return;
    }
    setBusy(true);
    try {
      if (mode === 'register') {
        if (password.length < 8) {
          setError('密码至少需要 8 位');
          return;
        }
        await api.register(email.trim(), password);
        setRegistered('账户已创建，请使用刚设置的密码登录');
        setMode('login');
        return;
      }
      const result = await api.login(email.trim(), password, code.trim() || undefined);
      setToken(result.token);
      onSuccess();
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else {
        setError(errorMessage(err));
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="login-page">
      <section className="login-art">
        <div className="brand brand--login">
          <span className="brand__seal" aria-hidden="true">
            明
          </span>
          <div>
            <p className="brand__name">Mingwen</p>
            <p className="brand__sub">LEDGER · 账本</p>
          </div>
        </div>
        <div className="login-art__copy">
          <p className="eyebrow eyebrow--light">PRIVATE LEDGER / 私人账簿</p>
          <h1>
            每一笔进出，
            <br />
            都值得被认真记下。
          </h1>
          <p className="login-art__desc">
            自托管的个人财务账簿。复式记账、多币种账户与清晰的月度报表，数据只属于你。
          </p>
        </div>
        <div className="login-art__foot mono">MINGWENFLY-GO · SELF-HOSTED</div>
      </section>

      <section className="login-form-wrap">
        <div className="login-card">
          <p className="eyebrow">{mode === 'login' ? 'SIGN IN' : 'CREATE ACCOUNT'}</p>
          <h2 className="login-card__title">{mode === 'login' ? '登录账簿' : '创建管理员账户'}</h2>
          <p className="login-card__sub">
            {mode === 'login'
              ? '使用你的账号进入管理界面。如已启用两步验证，请填写动态码。'
              : '首次使用时创建一个管理员账号，之后即可登录。'}
          </p>

          {error ? <Notice tone="error">{error}</Notice> : null}
          {registered ? <Notice tone="success">{registered}</Notice> : null}

          <form className="form-grid form-grid--single" onSubmit={submit}>
            <Field label="邮箱">
              <Input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="you@example.com"
                autoComplete="username"
                autoFocus
              />
            </Field>
            <Field label="密码">
              <Input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="••••••••"
                autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
              />
            </Field>
            {mode === 'login' ? (
              <Field label="两步验证码（可选）" hint="未启用 TOTP 时留空即可">
                <Input
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                  placeholder="6 位数字"
                  inputMode="numeric"
                  maxLength={6}
                />
              </Field>
            ) : null}
            <Button type="submit" loading={busy}>
              {mode === 'login' ? '进入账簿' : '创建账户'}
            </Button>
          </form>

          <button
            className="link-btn login-switch"
            type="button"
            onClick={() => {
              setMode(mode === 'login' ? 'register' : 'login');
              setError('');
              setRegistered('');
            }}
          >
            {mode === 'login' ? '没有账号？创建管理员账户' : '已有账号？返回登录'}
          </button>
        </div>
      </section>
    </div>
  );
}
