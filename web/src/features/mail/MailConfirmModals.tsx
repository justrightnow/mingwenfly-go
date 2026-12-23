import type { MailAccount } from '../../api';
import { Button, Modal } from '../../components/ui';

interface MailConfirmModalsProps {
  disconnectTarget: MailAccount | null;
  deleteTarget: MailAccount | null;
  disconnecting: boolean;
  deleting: boolean;
  onDisconnectClose: () => void;
  onDisconnectConfirm: () => void;
  onDeleteClose: () => void;
  onDeleteConfirm: () => void;
}

export function MailConfirmModals({
  disconnectTarget,
  deleteTarget,
  disconnecting,
  deleting,
  onDisconnectClose,
  onDisconnectConfirm,
  onDeleteClose,
  onDeleteConfirm,
}: MailConfirmModalsProps) {
  return (
    <>
      <Modal
        open={Boolean(disconnectTarget)}
        onClose={onDisconnectClose}
        eyebrow="DISCONNECT OAUTH"
        title="断开此邮箱的 OAuth 授权？"
        size="sm"
        footer={
          <>
            <Button variant="secondary" onClick={onDisconnectClose}>
              取消
            </Button>
            <Button variant="danger" loading={disconnecting} onClick={onDisconnectConfirm}>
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
        onClose={onDeleteClose}
        eyebrow="DELETE MAILBOX"
        title="删除此邮箱账号？"
        size="sm"
        footer={
          <>
            <Button variant="secondary" onClick={onDeleteClose}>
              取消
            </Button>
            <Button variant="danger" loading={deleting} onClick={onDeleteConfirm}>
              确认删除
            </Button>
          </>
        }
      >
        <p>
          将删除邮箱「{deleteTarget?.name || deleteTarget?.email}」的配置、已同步邮件和附件记录。已导入到账本的交易不会被删除。
        </p>
      </Modal>
    </>
  );
}
