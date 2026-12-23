import { useCallback, useEffect, useState } from 'react';
import { api, notifyNotificationsChanged, type Notification } from '../api';
import { errorMessage, formatDateTime } from '../format';
import { Button, EmptyState, LoadingRows, Notice, PageHeader } from '../components/ui';
import { usePageStatus } from '../features/usePageStatus';

const typeLabels: Record<string, string> = {
  info: '信息',
  warning: '警告',
  error: '错误',
};

export function NotificationsPage() {
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [loading, setLoading] = useState(true);
  const { error, setError, notice, setNotice } = usePageStatus();
  const [unreadOnly, setUnreadOnly] = useState(false);
  const [busyId, setBusyId] = useState('');
  const [readAllBusy, setReadAllBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      setNotifications(await api.notifications(unreadOnly));
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, [unreadOnly]);

  useEffect(() => {
    void load();
  }, [load]);

  async function markRead(item: Notification) {
    setBusyId(item.id);
    setError('');
    try {
      await api.readNotification(item.id);
      notifyNotificationsChanged();
      if (unreadOnly) {
        setNotifications((prev) => prev.filter((n) => n.id !== item.id));
      } else {
        setNotifications((prev) => prev.map((n) => (n.id === item.id ? { ...n, read: true } : n)));
      }
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusyId('');
    }
  }

  async function markAllRead() {
    setReadAllBusy(true);
    setError('');
    try {
      await api.readAllNotifications();
      notifyNotificationsChanged();
      if (unreadOnly) {
        setNotifications([]);
      } else {
        setNotifications((prev) => prev.map((n) => ({ ...n, read: true })));
      }
      setNotice('所有通知已标记为已读');
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setReadAllBusy(false);
    }
  }

  async function remove(item: Notification) {
    setBusyId(item.id);
    setError('');
    try {
      await api.deleteNotification(item.id);
      notifyNotificationsChanged();
      setNotifications((prev) => prev.filter((n) => n.id !== item.id));
      setNotice('通知已删除');
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusyId('');
    }
  }

  const unreadCount = notifications.filter((n) => !n.read).length;

  return (
    <div className="page">
      <PageHeader
        index="08"
        eyebrow="NOTIFICATIONS / 站内通知"
        title="通知"
        description="周期交易执行、预算超支与 Webhook 投递失败会在这里留下提醒。"
        actions={
          <>
            <Button variant="secondary" loading={readAllBusy} onClick={() => void markAllRead()}>
              全部已读
            </Button>
            <Button variant="secondary" onClick={() => void load()}>
              刷新
            </Button>
          </>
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

      <div className="filter-row reveal" style={{ animationDelay: '60ms' }}>
        <button
          className={`chip${!unreadOnly ? ' chip--active' : ''}`}
          onClick={() => setUnreadOnly(false)}
        >
          全部 <span className="chip__count">{notifications.length}</span>
        </button>
        <button
          className={`chip${unreadOnly ? ' chip--active' : ''}`}
          onClick={() => setUnreadOnly(true)}
        >
          未读 <span className="chip__count">{unreadCount}</span>
        </button>
      </div>

      <section className="sheet reveal" style={{ animationDelay: '120ms' }}>
        {loading ? (
          <LoadingRows rows={4} />
        ) : notifications.length === 0 ? (
          <EmptyState
            title={unreadOnly ? '没有未读通知' : '暂无通知'}
            description={unreadOnly ? '所有消息都已处理完毕。' : '预算超支或周期交易执行时，这里会出现提醒。'}
          />
        ) : (
          <div className="table-wrap">
            <table className="ledger-table">
              <thead>
                <tr>
                  <th>状态</th>
                  <th>通知</th>
                  <th>类型</th>
                  <th>时间</th>
                  <th className="actions-col">操作</th>
                </tr>
              </thead>
              <tbody>
                {notifications.map((item, idx) => (
                  <tr
                    key={item.id}
                    className={`row-in${item.read ? ' ledger-table--muted' : ''}`}
                    style={{ animationDelay: `${idx * 28}ms` }}
                  >
                    <td>
                      <span className={`badge${item.read ? '' : ' badge--asset'}`}>
                        {item.read ? '已读' : '未读'}
                      </span>
                    </td>
                    <td>
                      <span className="cell-strong">{item.title}</span>
                      <span className="cell-sub">{item.message}</span>
                    </td>
                    <td>
                      <span
                        className={`badge${
                          item.type === 'error'
                            ? ' badge--expense'
                            : item.type === 'warning'
                              ? ' badge--tx-reconciliation'
                              : ' badge--tx-transfer'
                        }`}
                      >
                        {typeLabels[item.type] ?? item.type}
                      </span>
                    </td>
                    <td className="mono cell-sub">{formatDateTime(item.created_at)}</td>
                    <td className="actions-col">
                      <div className="row-actions">
                        {!item.read ? (
                          <button
                            className="text-btn"
                            disabled={busyId === item.id}
                            onClick={() => void markRead(item)}
                          >
                            标为已读
                          </button>
                        ) : null}
                        <button
                          className="text-btn text-btn--danger"
                          disabled={busyId === item.id}
                          onClick={() => void remove(item)}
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
    </div>
  );
}
