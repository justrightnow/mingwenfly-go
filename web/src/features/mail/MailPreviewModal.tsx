import type { ImportPreview, MailAttachment, TransactionType } from '../../api';
import { transactionTypeLabels } from '../../format';
import { Button, LoadingRows, Modal, Notice } from '../../components/ui';
import { previewStatusBadge, previewStatusLabel } from './model';

interface MailPreviewModalProps {
  open: boolean;
  previewAttachment: MailAttachment | null;
  preview: ImportPreview | null;
  previewLoading: boolean;
  importingId: string;
  onClose: () => void;
  onImport: (attachment: MailAttachment) => void;
}

export function MailPreviewModal({
  open,
  previewAttachment,
  preview,
  previewLoading,
  importingId,
  onClose,
  onImport,
}: MailPreviewModalProps) {
  return (
      <Modal
        open={open}
        onClose={onClose}
        eyebrow="MAIL ATTACHMENT"
        title={previewAttachment ? `预览：${previewAttachment.filename}` : '预览账单附件'}
        size="lg"
        footer={
          <>
            <Button variant="secondary" onClick={onClose}>
              关闭
            </Button>
            {previewAttachment && preview ? (
              <Button
                loading={importingId === previewAttachment.id}
                onClick={() => onImport(previewAttachment)}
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

  );
}
