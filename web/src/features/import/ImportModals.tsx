import type { ImportBatch } from '../../api';
import { formatDateTime } from '../../format';
import { Button, LoadingRows, Modal } from '../../components/ui';
import { batchStatusLabel, statusBadge, statusLabel } from './model';

interface ImportModalsProps {
  detailOpen: boolean;
  detail: ImportBatch | null;
  detailLoading: boolean;
  rollbackOpen: boolean;
  rollbackBusy: boolean;
  onCloseDetail: () => void;
  onRollbackOpenChange: (open: boolean) => void;
  onRollback: () => void;
}

export function ImportModals({
  detailOpen,
  detail,
  detailLoading,
  rollbackOpen,
  rollbackBusy,
  onCloseDetail,
  onRollbackOpenChange,
  onRollback,
}: ImportModalsProps) {
  return (
    <>
      <Modal
        open={detailOpen}
        onClose={onCloseDetail}
        eyebrow="IMPORT BATCH"
        title={detail ? `导入批次：${detail.filename}` : '导入详情'}
        size="lg"
        footer={
          <>
            <Button variant="secondary" onClick={onCloseDetail}>
              关闭
            </Button>
            {detail && (detail.status === 'completed' || detail.status === 'completed_with_errors') ? (
              <Button variant="danger" onClick={() => onRollbackOpenChange(true)}>
                回滚此批次
              </Button>
            ) : null}
          </>
        }
      >
        {detailLoading ? (
          <LoadingRows rows={4} />
        ) : detail ? (
          <div style={{ display: 'grid', gap: 14 }}>
            <div className="detail-list">
              <dl className="detail-grid">
                <div>
                  <dt>状态</dt>
                  <dd>{batchStatusLabel(detail.status)}</dd>
                </div>
                <div>
                  <dt>总行数 / 已导入</dt>
                  <dd>
                    {detail.total_rows} / {detail.imported_transactions}
                  </dd>
                </div>
                <div>
                  <dt>重复跳过 / 疑似跳过</dt>
                  <dd>
                    {detail.skipped_duplicates} / {detail.skipped_suspected}
                  </dd>
                </div>
                <div>
                  <dt>错误行</dt>
                  <dd>{detail.error_count}</dd>
                </div>
                <div>
                  <dt>文件 SHA-256</dt>
                  <dd className="mono small">{detail.file_sha256 || '—'}</dd>
                </div>
                <div>
                  <dt>创建时间</dt>
                  <dd>{formatDateTime(detail.created_at)}</dd>
                </div>
              </dl>
            </div>
            <div className="table-wrap">
              <table className="ledger-table ledger-table--compact">
                <thead>
                  <tr>
                    <th>行</th>
                    <th>状态</th>
                    <th>日期</th>
                    <th>付款 → 收款</th>
                    <th className="num">金额</th>
                    <th>描述</th>
                    <th>提示</th>
                  </tr>
                </thead>
                <tbody>
                  {(detail.rows ?? []).map((row) => {
                    const p = (row.parsed ?? {}) as Record<string, unknown>;
                    const src = typeof p.source_account === 'string' ? p.source_account : '';
                    const dst = typeof p.destination_account === 'string' ? p.destination_account : '';
                    const date = typeof p.date === 'string' ? p.date : '';
                    const amount = typeof p.amount === 'string' ? p.amount : '';
                    const currency = typeof p.currency === 'string' ? p.currency : '';
                    const description = typeof p.description === 'string' ? p.description : '';
                    return (
                      <tr key={row.id ?? row.row_number}>
                        <td className="mono">{row.row_number}</td>
                        <td>
                          <span className={statusBadge(row.status)}>{statusLabel(row.status)}</span>
                        </td>
                        <td className="date-cell">{date || '—'}</td>
                        <td>
                          {src || '—'} → {dst || '—'}
                        </td>
                        <td className="num mono">{amount ? `${amount} ${currency}` : '—'}</td>
                        <td className="clamp" title={description}>
                          {description || '—'}
                        </td>
                        <td style={{ maxWidth: 280 }}>
                          {row.error || row.dedup_message || row.skip_reason || '—'}
                          {row.matched_group_id ? (
                            <span className="cell-sub mono">匹配组 {row.matched_group_id.slice(0, 8)}</span>
                          ) : null}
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
        open={rollbackOpen}
        onClose={() => onRollbackOpenChange(false)}
        eyebrow="ROLLBACK"
        title="回滚此导入批次？"
        size="sm"
        footer={
          <>
            <Button variant="secondary" onClick={() => onRollbackOpenChange(false)}>
              取消
            </Button>
            <Button variant="danger" loading={rollbackBusy} onClick={onRollback}>
              确认回滚
            </Button>
          </>
        }
      >
        <p>
          将软删除该批次导入的 {detail?.imported_transactions ?? 0} 笔交易，并回滚相关账户余额。源文件和导入记录会保留为“已回滚”。
        </p>
      </Modal>
    </>
  );
}
