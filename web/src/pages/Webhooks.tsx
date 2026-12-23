import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { api, ApiError, type Webhook, type WebhookDelivery } from '../api';
import { errorMessage, formatDateTime } from '../format';
import { Button, EmptyState, Field, Input, LoadingRows, Modal, Notice, PageHeader } from '../components/ui';
import { usePageStatus } from '../features/usePageStatus';

interface WebhookForm {
  name: string;
  url: string;
  secret: string;
  events: string[];
  active: boolean;
}

const emptyForm: WebhookForm = {
  name: '',
  url: '',
  secret: '',
  events: [],
  active: true,
};

export function WebhooksPage() {
  const [hooks, setHooks] = useState<Webhook[]>([]);
  const [events, setEvents] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const { error, setError, notice, setNotice } = usePageStatus();

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Webhook | null>(null);
  const [form, setForm] = useState<WebhookForm>(emptyForm);
  const [formError, setFormError] = useState('');
  const [saving, setSaving] = useState(false);

  const [testingId, setTestingId] = useState('');
  const [logHook, setLogHook] = useState<Webhook | null>(null);
  const [deliveries, setDeliveries] = useState<WebhookDelivery[]>([]);
  const [logLoading, setLogLoading] = useState(false);
  const [logError, setLogError] = useState('');
  const [redeliveringId, setRedeliveringId] = useState('');

  const [deleting, setDeleting] = useState<Webhook | null>(null);
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteError, setDeleteError] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [list, evs] = await Promise.all([api.webhooks(), api.webhookEvents()]);
      setHooks(list);
      setEvents(evs);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  function openCreate() {
    setEditing(null);
    setForm(emptyForm);
    setFormError('');
    setFormOpen(true);
  }

  function openEdit(hook: Webhook) {
    setEditing(hook);
    setForm({
      name: hook.name,
      url: hook.url,
      secret: hook.secret ?? '',
      events: hook.events ?? [],
      active: hook.active,
    });
    setFormError('');
    setFormOpen(true);
  }

  function toggleEvent(event: string) {
    setForm((prev) => ({
      ...prev,
      events: prev.events.includes(event)
        ? prev.events.filter((e) => e !== event)
        : [...prev.events, event],
    }));
  }

  async function submitForm(e: FormEvent) {
    e.preventDefault();
    setFormError('');
    if (!form.name.trim()) {
      setFormError('请填写 Webhook 名称');
      return;
    }
    if (!/^https?:\/\//i.test(form.url.trim())) {
      setFormError('URL 必须以 http:// 或 https:// 开头');
      return;
    }
    const payload = {
      name: form.name.trim(),
      url: form.url.trim(),
      secret: form.secret,
      events: form.events,
      active: form.active,
    };
    setSaving(true);
    try {
      if (editing) {
        await api.updateWebhook(editing.id, payload);
        setNotice(`Webhook「${payload.name}」已更新`);
      } else {
        await api.createWebhook(payload);
        setNotice(`Webhook「${payload.name}」已创建`);
      }
      setFormOpen(false);
      await load();
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : errorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function testHook(hook: Webhook) {
    setTestingId(hook.id);
    setError('');
    try {
      const delivery = await api.testWebhook(hook.id);
      if (delivery.success) {
        setNotice(`测试投递成功：HTTP ${delivery.status_code}（${delivery.duration_ms}ms）`);
      } else {
        setError(`测试投递失败：${delivery.error || `HTTP ${delivery.status_code}`}`);
      }
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setTestingId('');
    }
  }

  async function openLog(hook: Webhook) {
    setLogHook(hook);
    setDeliveries([]);
    setLogError('');
    setLogLoading(true);
    try {
      setDeliveries(await api.webhookDeliveries(hook.id));
    } catch (err) {
      setLogError(errorMessage(err));
    } finally {
      setLogLoading(false);
    }
  }

  async function redeliver(delivery: WebhookDelivery) {
    if (!logHook) return;
    setRedeliveringId(delivery.id);
    setLogError('');
    try {
      const next = await api.redeliverWebhook(logHook.id, delivery.id);
      if (next.success) {
        setNotice(`重投成功：HTTP ${next.status_code}`);
      } else {
        setError(`重投失败：${next.error || `HTTP ${next.status_code}`}`);
      }
      setDeliveries(await api.webhookDeliveries(logHook.id));
    } catch (err) {
      setLogError(errorMessage(err));
    } finally {
      setRedeliveringId('');
    }
  }

  async function confirmDelete() {
    if (!deleting) return;
    setDeleteBusy(true);
    setDeleteError('');
    try {
      await api.deleteWebhook(deleting.id);
      setHooks((prev) => prev.filter((h) => h.id !== deleting.id));
      setNotice(`Webhook「${deleting.name}」已删除`);
      setDeleting(null);
    } catch (err) {
      setDeleteError(errorMessage(err));
    } finally {
      setDeleteBusy(false);
    }
  }

  return (
    <div className="page">
      <PageHeader
        index="07"
        eyebrow="WEBHOOKS / 通知投递"
        title="Webhook"
        description="将交易、周期执行与预算超支事件推送到外部服务，并查看每次投递的结果。"
        actions={
          <Button onClick={openCreate}>
            <span className="btn__plus">+</span> 新建 Webhook
          </Button>
        }
      />

      {notice ? (
        <Notice tone="success">
          {notice}
          <button className="notice__dismiss" onClick={() => setNotice('')} aria-label="关闭提示">
            ×
          </button>
        </Notice>
      ) : null}
      {error ? <Notice tone="error">{error}</Notice> : null}

      <section className="sheet reveal" style={{ animationDelay: '100ms' }}>
        {loading ? (
          <LoadingRows rows={4} />
        ) : hooks.length === 0 ? (
          <EmptyState
            title="还没有 Webhook"
            description="添加一个接收事件的 HTTP 地址，例如自动化脚本或消息机器人。"
            action={
              <Button onClick={openCreate}>
                <span className="btn__plus">+</span> 新建 Webhook
              </Button>
            }
          />
        ) : (
          <div className="table-wrap">
            <table className="ledger-table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th>URL</th>
                  <th>订阅事件</th>
                  <th>状态</th>
                  <th className="actions-col">操作</th>
                </tr>
              </thead>
              <tbody>
                {hooks.map((hook, idx) => (
                  <tr key={hook.id} className="row-in" style={{ animationDelay: `${idx * 28}ms` }}>
                    <td>
                      <span className="cell-strong">{hook.name}</span>
                      <span className="cell-sub">{hook.secret ? '已配置签名密钥' : '未配置密钥'}</span>
                    </td>
                    <td className="mono cell-sub">{hook.url}</td>
                    <td>
                      <div className="tag-list">
                        {(hook.events ?? []).length === 0 ? (
                          <span className="badge">全部事件</span>
                        ) : (
                          hook.events.map((event) => (
                            <span className="badge badge--tx-transfer" key={event}>
                              {event}
                            </span>
                          ))
                        )}
                      </div>
                    </td>
                    <td>
                      <span className={`badge${hook.active ? ' badge--asset' : ''}`}>
                        {hook.active ? '启用中' : '已停用'}
                      </span>
                    </td>
                    <td className="actions-col">
                      <div className="row-actions">
                        <button
                          className="text-btn"
                          disabled={testingId === hook.id}
                          onClick={() => void testHook(hook)}
                        >
                          {testingId === hook.id ? '发送中…' : '测试'}
                        </button>
                        <button className="text-btn" onClick={() => void openLog(hook)}>
                          日志
                        </button>
                        <button className="text-btn" onClick={() => openEdit(hook)}>
                          编辑
                        </button>
                        <button
                          className="text-btn text-btn--danger"
                          onClick={() => {
                            setDeleting(hook);
                            setDeleteError('');
                          }}
                        >
                          删除
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <Modal
        open={formOpen}
        onClose={() => setFormOpen(false)}
        eyebrow={editing ? 'EDIT WEBHOOK' : 'NEW WEBHOOK'}
        title={editing ? `编辑 Webhook · ${editing.name}` : '新建 Webhook'}
        footer={
          <>
            <Button variant="quiet" type="button" onClick={() => setFormOpen(false)}>
              取消
            </Button>
            <Button type="submit" form="webhook-form" loading={saving}>
              {editing ? '保存修改' : '创建 Webhook'}
            </Button>
          </>
        }
      >
        <form id="webhook-form" className="form-grid" onSubmit={submitForm}>
          {formError ? <Notice tone="error">{formError}</Notice> : null}
          <Field label="名称" className="span-2">
            <Input
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder="例如：记账机器人"
              autoFocus
            />
          </Field>
          <Field label="接收地址" className="span-2">
            <Input
              value={form.url}
              onChange={(e) => setForm({ ...form, url: e.target.value })}
              placeholder="https://example.com/webhook"
            />
          </Field>
          <Field label="签名密钥" className="span-2" hint="可选，通过 X-Webhook-Secret 请求头发送">
            <Input
              value={form.secret}
              onChange={(e) => setForm({ ...form, secret: e.target.value })}
              placeholder="留空表示不签名"
            />
          </Field>
          <div className="span-2">
            <span className="field__label">订阅事件（不选则接收全部事件）</span>
            <div className="check-group">
              {events.map((event) => (
                <label className="check" key={event}>
                  <input
                    type="checkbox"
                    checked={form.events.includes(event)}
                    onChange={() => toggleEvent(event)}
                  />
                  <span className="mono">{event}</span>
                </label>
              ))}
            </div>
          </div>
          <div className="check-group">
            <label className="check">
              <input
                type="checkbox"
                checked={form.active}
                onChange={(e) => setForm({ ...form, active: e.target.checked })}
              />
              <span>启用</span>
            </label>
          </div>
        </form>
      </Modal>

      <Modal
        open={Boolean(logHook)}
        onClose={() => setLogHook(null)}
        eyebrow="DELIVERY LOG"
        title={logHook ? `投递日志 · ${logHook.name}` : '投递日志'}
        size="lg"
      >
        {logError ? <Notice tone="error">{logError}</Notice> : null}
        {logLoading ? (
          <LoadingRows rows={4} />
        ) : deliveries.length === 0 ? (
          <p className="confirm-text">暂无投递记录</p>
        ) : (
          <div className="table-wrap">
            <table className="ledger-table ledger-table--compact">
              <thead>
                <tr>
                  <th>时间</th>
                  <th>事件</th>
                  <th>结果</th>
                  <th className="num">耗时</th>
                  <th className="actions-col">操作</th>
                </tr>
              </thead>
              <tbody>
                {deliveries.map((delivery) => (
                  <tr key={delivery.id}>
                    <td className="mono cell-sub">{formatDateTime(delivery.created_at)}</td>
                    <td className="mono">{delivery.event}</td>
                    <td>
                      <span className={`badge${delivery.success ? ' badge--asset' : ' badge--expense'}`}>
                        {delivery.success ? `成功 · ${delivery.status_code}` : delivery.error || `失败 · ${delivery.status_code}`}
                      </span>
                      <span className="cell-sub">尝试 {delivery.attempts} 次</span>
                    </td>
                    <td className="num mono">{delivery.duration_ms}ms</td>
                    <td className="actions-col">
                      <button
                        className="text-btn"
                        disabled={redeliveringId === delivery.id}
                        onClick={() => void redeliver(delivery)}
                      >
                        {redeliveringId === delivery.id ? '重投中…' : '重投'}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Modal>

      <Modal
        open={Boolean(deleting)}
        onClose={() => setDeleting(null)}
        eyebrow="DELETE WEBHOOK"
        title="删除 Webhook"
        size="sm"
        footer={
          <>
            <Button variant="quiet" type="button" onClick={() => setDeleting(null)}>
              取消
            </Button>
            <Button variant="danger" type="button" loading={deleteBusy} onClick={() => void confirmDelete()}>
              确认删除
            </Button>
          </>
        }
      >
        {deleteError ? <Notice tone="error">{deleteError}</Notice> : null}
        <p className="confirm-text">确定删除 Webhook「{deleting?.name}」吗？其投递日志也会一并删除。</p>
      </Modal>
    </div>
  );
}
