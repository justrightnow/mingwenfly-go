import { useCallback, useEffect, useRef, useState } from 'react';
import {
  api,
  type Account,
  type ImportBatch,
  type ImportPreview,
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

type TypeDefaults = Record<string, Record<string, string>>;

const initialTypeDefaults: TypeDefaults = {
  withdrawal: { source_account: '', destination_account: '' },
  deposit: { source_account: '', destination_account: '' },
};

const PRESETS_KEY = 'mingwenfly.import.presets.v1';

interface ImportPreset {
  id: string;
  name: string;
  headers: string[];
  mapping: Record<string, string>;
  defaults: Record<string, string>;
  typeDefaults: TypeDefaults;
  createdAt: string;
}

function headersKey(headers: string[]): string {
  return headers.map((h) => h.trim().toLowerCase()).join('\u0000');
}

function loadPresets(): ImportPreset[] {
  try {
    const raw = localStorage.getItem(PRESETS_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(
      (item): item is ImportPreset =>
        Boolean(item) &&
        typeof item === 'object' &&
        typeof (item as ImportPreset).id === 'string' &&
        typeof (item as ImportPreset).name === 'string' &&
        Array.isArray((item as ImportPreset).headers),
    );
  } catch {
    return [];
  }
}

function persistPresets(presets: ImportPreset[]) {
  try {
    localStorage.setItem(PRESETS_KEY, JSON.stringify(presets));
  } catch {
    // Presets are a convenience; ignore quota/private-mode failures.
  }
}

function statusLabel(status: string): string {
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
    case 'imported':
      return '已导入';
    case 'skipped':
      return '已跳过';
    case 'rolled_back':
      return '已回滚';
    default:
      return status;
  }
}

function statusBadge(status: string): string {
  switch (status) {
    case 'ok':
    case 'imported':
      return 'badge badge--tx-deposit';
    case 'error':
      return 'badge badge--tx-withdrawal';
    case 'duplicate':
    case 'rolled_back':
      return 'badge badge--tx-transfer';
    case 'suspected_duplicate':
      return 'badge badge--tx-opening_balance';
    default:
      return 'badge';
  }
}

function batchStatusLabel(status: string): string {
  switch (status) {
    case 'completed':
      return '已完成';
    case 'completed_with_errors':
      return '部分完成';
    case 'rolled_back':
      return '已回滚';
    case 'importing':
      return '导入中';
    default:
      return status;
  }
}

export function ImportPage() {
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [batches, setBatches] = useState<ImportBatch[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const [file, setFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [mapping, setMapping] = useState<Record<string, string>>({});
  const [defaults, setDefaults] = useState<Record<string, string>>({});
  const [typeDefaults, setTypeDefaults] = useState<TypeDefaults>(initialTypeDefaults);
  const [skipRows, setSkipRows] = useState<Set<number>>(new Set());
  const [skipSuspected, setSkipSuspected] = useState(false);
  const [allowDuplicates, setAllowDuplicates] = useState(false);
  const [previewing, setPreviewing] = useState(false);
  const [committing, setCommitting] = useState(false);

  const [presets, setPresets] = useState<ImportPreset[]>(loadPresets);
  const [presetId, setPresetId] = useState('');
  const [presetName, setPresetName] = useState('');
  const [presetNotice, setPresetNotice] = useState('');

  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<ImportBatch | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [rollbackOpen, setRollbackOpen] = useState(false);
  const [rollbackBusy, setRollbackBusy] = useState(false);

  const previewSeq = useRef(0);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [acc, history] = await Promise.all([api.accounts(), api.imports()]);
      setAccounts(acc);
      setBatches(history);
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  function completeMapping(fields: ImportPreview['fields'], raw: Record<string, string>) {
    const out: Record<string, string> = {};
    for (const field of fields) {
      out[field.key] = raw[field.key] ?? '';
    }
    return out;
  }

  async function runPreview(
    nextFile: File,
    nextMapping: Record<string, string> | undefined,
    nextDefaults: Record<string, string>,
    nextTypeDefaults: TypeDefaults,
    autoApplyPreset = true,
  ) {
    const seq = ++previewSeq.current;
    setPreviewing(true);
    setError('');
    try {
      const result = await api.previewImport(nextFile, {
        mapping: nextMapping,
        defaults: nextDefaults,
        typeDefaults: nextTypeDefaults,
      });
      if (seq !== previewSeq.current) return;
      setPreview(result);
      const completed = completeMapping(result.fields, result.mapping);
      setMapping(completed);
      setSkipRows(new Set());
      if (autoApplyPreset && nextMapping === undefined) {
        const match = presets.find((p) => headersKey(p.headers) === headersKey(result.headers));
        if (match) {
          const mapped = completeMapping(result.fields, match.mapping);
          setPresetId(match.id);
          setPresetName(match.name);
          setDefaults(match.defaults);
          setTypeDefaults(match.typeDefaults);
          setPresetNotice(`已按表头自动套用预设「${match.name}」`);
          void runPreview(nextFile, mapped, match.defaults, match.typeDefaults, false);
        }
      }
    } catch (err) {
      if (seq !== previewSeq.current) return;
      setError(errorMessage(err));
      setPreview(null);
    } finally {
      if (seq === previewSeq.current) setPreviewing(false);
    }
  }

  function handleFileChange(fileList: FileList | null) {
    const next = fileList?.[0] ?? null;
    setFile(next);
    setNotice('');
    setPreview(null);
    setSkipRows(new Set());
    setPresetId('');
    setPresetName('');
    setPresetNotice('');
    if (next) {
      void runPreview(next, undefined, defaults, typeDefaults);
    }
  }

  function handleMappingChange(field: string, value: string) {
    const next = { ...mapping, [field]: value };
    setMapping(next);
    if (file) void runPreview(file, next, defaults, typeDefaults);
  }

  function handleDefaultChange(key: string, value: string) {
    const next = { ...defaults, [key]: value };
    setDefaults(next);
    if (file) void runPreview(file, mapping, next, typeDefaults);
  }

  function handleTypeDefaultChange(type: string, field: string, value: string) {
    const next = {
      ...typeDefaults,
      [type]: { ...(typeDefaults[type] ?? {}), [field]: value },
    };
    setTypeDefaults(next);
    if (file) void runPreview(file, mapping, defaults, next);
  }

  function applyPreset(id: string) {
    setPresetId(id);
    const preset = presets.find((p) => p.id === id);
    if (!preset) {
      setPresetNotice('');
      return;
    }
    setPresetName(preset.name);
    setDefaults(preset.defaults);
    setTypeDefaults(preset.typeDefaults);
    setPresetNotice(`已应用预设「${preset.name}」`);
    if (preview && file) {
      const mapped = completeMapping(preview.fields, preset.mapping);
      setMapping(mapped);
      void runPreview(file, mapped, preset.defaults, preset.typeDefaults, false);
    }
  }

  function savePreset() {
    if (!preview) return;
    const name = presetName.trim() || file?.name || '未命名预设';
    const preset: ImportPreset = {
      id:
        typeof crypto !== 'undefined' && 'randomUUID' in crypto
          ? crypto.randomUUID()
          : `preset-${Date.now()}`,
      name,
      headers: preview.headers,
      mapping: { ...mapping },
      defaults: { ...defaults },
      typeDefaults: JSON.parse(JSON.stringify(typeDefaults)) as TypeDefaults,
      createdAt: new Date().toISOString(),
    };
    const next = [...presets.filter((p) => p.id !== presetId && p.name !== name), preset];
    setPresets(next);
    persistPresets(next);
    setPresetId(preset.id);
    setPresetName(name);
    setPresetNotice(`已保存预设「${name}」`);
  }

  function deletePreset() {
    if (!presetId) return;
    const target = presets.find((p) => p.id === presetId);
    const next = presets.filter((p) => p.id !== presetId);
    setPresets(next);
    persistPresets(next);
    setPresetId('');
    setPresetName('');
    setPresetNotice(target ? `已删除预设「${target.name}」` : '已删除预设');
  }

  function toggleSkip(rowNumber: number) {
    setSkipRows((prev) => {
      const next = new Set(prev);
      if (next.has(rowNumber)) next.delete(rowNumber);
      else next.add(rowNumber);
      return next;
    });
  }

  async function commitImport() {
    if (!file || !preview) return;
    setCommitting(true);
    setError('');
    setNotice('');
    try {
      const batch = await api.commitImport(file, {
        mapping,
        defaults,
        typeDefaults,
        skipRows: Array.from(skipRows),
        skipSuspected,
        allowDuplicates,
      });
      setNotice(
        `导入完成：成功 ${batch.imported_transactions} 笔，跳过重复 ${batch.skipped_duplicates} 笔，跳过疑似重复 ${batch.skipped_suspected} 笔，错误 ${batch.error_count} 行`,
      );
      await load();
      setFile(null);
      setPreview(null);
      setSkipRows(new Set());
      if (fileInputRef.current) fileInputRef.current.value = '';
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setCommitting(false);
    }
  }

  async function openDetail(batch: ImportBatch, thenRollback = false) {
    setDetailOpen(true);
    setDetail(null);
    setDetailLoading(true);
    try {
      const full = await api.importBatch(batch.id);
      setDetail(full);
      if (thenRollback) setRollbackOpen(true);
    } catch (err) {
      setError(errorMessage(err));
      setDetailOpen(false);
    } finally {
      setDetailLoading(false);
    }
  }

  async function rollbackDetail() {
    if (!detail) return;
    setRollbackBusy(true);
    setError('');
    try {
      await api.rollbackImport(detail.id);
      setNotice(`已回滚导入批次「${detail.filename}」，相关交易已软删除并回滚余额`);
      setRollbackOpen(false);
      setDetailOpen(false);
      setDetail(null);
      await load();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setRollbackBusy(false);
    }
  }

  const canCommit = Boolean(file && preview && !previewing && !committing);
  const mappingDirty = Boolean(preview?.missing_fields && preview.missing_fields.length > 0);

  return (
    <div className="page">
      <PageHeader
        index="11"
        eyebrow="IMPORTS / 导入"
        title="导入账单"
        description="上传 CSV，确认列映射与账户映射，预览校验和重复提示后再入账。支持支付宝、微信、信用卡与银行账单的常见表头。"
        actions={
          <Button variant="secondary" onClick={() => fileInputRef.current?.click()}>
            选择 CSV
          </Button>
        }
      />

      {error ? <Notice tone="error">{error}</Notice> : null}
      {notice ? <Notice tone="success">{notice}</Notice> : null}

      <section className="sheet" style={{ padding: 20, display: 'grid', gap: 16 }}>
        <div style={{ display: 'flex', gap: 12, alignItems: 'center', flexWrap: 'wrap' }}>
          <input
            ref={fileInputRef}
            className="input"
            type="file"
            accept=".csv,text/csv"
            onChange={(e) => handleFileChange(e.target.files)}
            style={{ maxWidth: 360 }}
          />
          <span className="small" style={{ color: 'var(--muted)' }}>
            需要先创建好账户；分类和标签会自动创建；CSV 需为 UTF-8，首行是表头。
          </span>
        </div>

        {previewing ? <LoadingRows rows={2} /> : null}

        {preview ? (
          <>
            <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap' }}>
              <div>
                <strong>{preview.filename}</strong>
                <div className="small" style={{ color: 'var(--muted)' }}>
                  共 {preview.total_rows} 行{preview.truncated ? '，当前仅显示前 500 行预览' : ''}
                </div>
              </div>
              <div className="check-group" style={{ paddingTop: 0, flexWrap: 'wrap' }}>
                <span className="badge badge--tx-deposit">可导入 {preview.summary.ok}</span>
                <span className="badge badge--tx-withdrawal">错误 {preview.summary.errors}</span>
                <span className="badge badge--tx-transfer">重复 {preview.summary.exact_duplicates}</span>
                <span className="badge badge--tx-opening_balance">疑似重复 {preview.summary.suspected_duplicates}</span>
                <span className="badge">跳过 {preview.summary.skipped}</span>
              </div>
            </div>

            {mappingDirty ? (
              <Notice tone="error">
                尚未映射必填字段：{preview.missing_fields?.join('、')}。请在下方列映射或默认账户中补齐。
              </Notice>
            ) : null}

            <div className="preset-bar">
              <div className="preset-bar__head">
                <span className="field__label">映射预设</span>
                {presetNotice ? <span className="cell-sub">{presetNotice}</span> : null}
              </div>
              <div className="preset-bar__row">
                <Select
                  value={presetId}
                  onChange={(e) => {
                    const id = e.target.value;
                    if (id) applyPreset(id);
                    else {
                      setPresetId('');
                      setPresetName('');
                      setPresetNotice('');
                    }
                  }}
                  aria-label="选择导入映射预设"
                >
                  <option value="">选择已保存预设…</option>
                  {presets.map((preset) => (
                    <option key={preset.id} value={preset.id}>
                      {preset.name}
                    </option>
                  ))}
                </Select>
                <Input
                  value={presetName}
                  onChange={(e) => setPresetName(e.target.value)}
                  placeholder="预设名称，如：支付宝账单"
                />
                <Button type="button" variant="secondary" onClick={savePreset}>
                  保存当前映射
                </Button>
                {presetId ? (
                  <Button type="button" variant="quiet" onClick={deletePreset}>
                    删除预设
                  </Button>
                ) : null}
              </div>
              <p className="small" style={{ color: 'var(--muted)', margin: 0 }}>
                预设保存在本机浏览器；下次选择相同表头的文件会自动套用列映射与默认账户。
              </p>
            </div>

            <div>
              <h3 style={{ fontSize: 15, marginBottom: 10 }}>列映射</h3>
              <div className="form-grid" style={{ gridTemplateColumns: 'repeat(3, minmax(0, 1fr))' }}>
                {preview.fields.map((field) => (
                  <Field
                    key={field.key}
                    label={`${field.label}${field.required ? ' *' : ''}`}
                    hint={field.required ? '必填' : undefined}
                  >
                    <Select
                      value={mapping[field.key] ?? ''}
                      onChange={(e) => handleMappingChange(field.key, e.target.value)}
                    >
                      <option value="">不映射 / 使用默认值</option>
                      {preview.headers.map((header) => (
                        <option key={header} value={header}>
                          {header}
                        </option>
                      ))}
                    </Select>
                  </Field>
                ))}
              </div>
            </div>

            <div>
              <h3 style={{ fontSize: 15, marginBottom: 10 }}>默认账户</h3>
              <p className="small" style={{ color: 'var(--muted)', marginBottom: 10 }}>
                当对应列未映射或该行单元格为空时使用。适合支付宝/微信账单没有“对方账户”列的情况。
              </p>
              <div className="form-grid">
                <Field label="支出默认付款账户">
                  <Select
                    value={typeDefaults.withdrawal?.source_account ?? ''}
                    onChange={(e) => handleTypeDefaultChange('withdrawal', 'source_account', e.target.value)}
                  >
                    <option value="">不设置</option>
                    {accounts.map((a) => (
                      <option key={a.id} value={a.name}>
                        {a.name}（{a.type} · {a.currency}）
                      </option>
                    ))}
                  </Select>
                </Field>
                <Field label="支出默认对方账户">
                  <Select
                    value={typeDefaults.withdrawal?.destination_account ?? ''}
                    onChange={(e) => handleTypeDefaultChange('withdrawal', 'destination_account', e.target.value)}
                  >
                    <option value="">不设置</option>
                    {accounts.map((a) => (
                      <option key={a.id} value={a.name}>
                        {a.name}（{a.type} · {a.currency}）
                      </option>
                    ))}
                  </Select>
                </Field>
                <Field label="收入默认入账账户">
                  <Select
                    value={typeDefaults.deposit?.source_account ?? ''}
                    onChange={(e) => handleTypeDefaultChange('deposit', 'source_account', e.target.value)}
                  >
                    <option value="">不设置</option>
                    {accounts.map((a) => (
                      <option key={a.id} value={a.name}>
                        {a.name}（{a.type} · {a.currency}）
                      </option>
                    ))}
                  </Select>
                </Field>
                <Field label="收入默认对方账户">
                  <Select
                    value={typeDefaults.deposit?.destination_account ?? ''}
                    onChange={(e) => handleTypeDefaultChange('deposit', 'destination_account', e.target.value)}
                  >
                    <option value="">不设置</option>
                    {accounts.map((a) => (
                      <option key={a.id} value={a.name}>
                        {a.name}（{a.type} · {a.currency}）
                      </option>
                    ))}
                  </Select>
                </Field>
              </div>
              <div className="form-grid" style={{ marginTop: 12 }}>
                <Field label="默认币种（可选）" hint="未映射币种且账单未提供时使用">
                  <Input
                    value={defaults.currency ?? ''}
                    placeholder="CNY"
                    onChange={(e) => handleDefaultChange('currency', e.target.value)}
                  />
                </Field>
              </div>
            </div>

            <div className="check-group">
              <label className="check">
                <input
                  type="checkbox"
                  checked={skipSuspected}
                  onChange={(e) => setSkipSuspected(e.target.checked)}
                />
                <span>自动跳过疑似跨渠道重复</span>
              </label>
              <label className="check">
                <input
                  type="checkbox"
                  checked={allowDuplicates}
                  onChange={(e) => setAllowDuplicates(e.target.checked)}
                />
                <span>允许导入精确重复交易</span>
              </label>
            </div>

            <div className="table-wrap">
              <table className="ledger-table ledger-table--compact">
                <thead>
                  <tr>
                    <th>跳过</th>
                    <th>行</th>
                    <th>状态</th>
                    <th>日期</th>
                    <th>类型</th>
                    <th>付款 → 收款</th>
                    <th className="num">金额</th>
                    <th>描述</th>
                    <th>分类</th>
                    <th>提示</th>
                  </tr>
                </thead>
                <tbody>
                  {preview.rows.map((row) => {
                    const p = row.parsed;
                    const isAutoSkip = row.status === 'skip';
                    return (
                      <tr key={row.row_number} style={isAutoSkip ? { opacity: 0.6 } : undefined}>
                        <td>
                          <input
                            type="checkbox"
                            checked={isAutoSkip || skipRows.has(row.row_number)}
                            disabled={isAutoSkip}
                            onChange={() => toggleSkip(row.row_number)}
                            aria-label={`跳过第 ${row.row_number} 行`}
                          />
                        </td>
                        <td className="mono">{row.row_number}</td>
                        <td>
                          <span className={statusBadge(row.status)}>{statusLabel(row.status)}</span>
                        </td>
                        <td className="date-cell">{p.date || '—'}</td>
                        <td>{p.type ? transactionTypeLabels[p.type as TransactionType] ?? p.type : '—'}</td>
                        <td>
                          <span className="cell-strong">{p.source_account || '—'}</span>
                          <span className="cell-sub">→ {p.destination_account || '—'}</span>
                        </td>
                        <td className="num mono">
                          {p.amount ? `${p.amount} ${p.currency}` : '—'}
                        </td>
                        <td className="clamp" title={p.description}>
                          {p.description || '—'}
                        </td>
                        <td>{p.category || '—'}</td>
                        <td style={{ maxWidth: 280 }}>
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

            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
              <span className="small" style={{ color: 'var(--muted)' }}>
                已选择跳过 {skipRows.size} 行；精确重复默认自动跳过，疑似重复默认保留。
              </span>
              <Button onClick={commitImport} loading={committing} disabled={!canCommit}>
                确认导入
              </Button>
            </div>
          </>
        ) : (
          !previewing && (
            <EmptyState
              title="还没有选择账单文件"
              description="选择 CSV 后会先显示列映射、默认账户和逐行校验结果，不会直接入账。"
              action={
                <Button variant="secondary" onClick={() => fileInputRef.current?.click()}>
                  选择 CSV 文件
                </Button>
              }
            />
          )
        )}
      </section>

      <section style={{ marginTop: 24 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', marginBottom: 10 }}>
          <h2 style={{ fontSize: 18 }}>导入历史</h2>
          <span className="small" style={{ color: 'var(--muted)' }}>
            每个批次记录来源文件、行数和处理结果，可回滚
          </span>
        </div>
        {loading ? (
          <LoadingRows rows={3} />
        ) : batches.length === 0 ? (
          <EmptyState title="暂无导入记录" description="完成一次 CSV 导入后，这里会保留来源批次和可回滚记录。" />
        ) : (
          <div className="sheet">
            <div className="table-wrap">
              <table className="ledger-table ledger-table--compact">
                <thead>
                  <tr>
                    <th>文件</th>
                    <th>状态</th>
                    <th className="num">总行数</th>
                    <th className="num">已导入</th>
                    <th className="num">重复跳过</th>
                    <th className="num">疑似跳过</th>
                    <th className="num">错误</th>
                    <th>时间</th>
                    <th className="actions-col">操作</th>
                  </tr>
                </thead>
                <tbody>
                  {batches.map((batch) => (
                    <tr key={batch.id}>
                      <td>
                        <span className="cell-strong">{batch.filename || '未命名文件'}</span>
                        <span className="cell-sub mono">{batch.id.slice(0, 8)}</span>
                      </td>
                      <td>
                        <span className={statusBadge(batch.status)}>{batchStatusLabel(batch.status)}</span>
                      </td>
                      <td className="num mono">{batch.total_rows}</td>
                      <td className="num mono">{batch.imported_transactions}</td>
                      <td className="num mono">{batch.skipped_duplicates}</td>
                      <td className="num mono">{batch.skipped_suspected}</td>
                      <td className="num mono">{batch.error_count}</td>
                      <td className="date-cell">{formatDateTime(batch.created_at)}</td>
                      <td className="actions-col">
                        <button className="mini-btn" onClick={() => void openDetail(batch)}>
                          查看
                        </button>
                        {batch.status === 'completed' || batch.status === 'completed_with_errors' ? (
                          <button className="mini-btn" onClick={() => void openDetail(batch, true)}>
                            回滚
                          </button>
                        ) : null}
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
        open={detailOpen}
        onClose={() => {
          setDetailOpen(false);
          setRollbackOpen(false);
        }}
        eyebrow="IMPORT BATCH"
        title={detail ? `导入批次：${detail.filename}` : '导入详情'}
        size="lg"
        footer={
          <>
            <Button variant="secondary" onClick={() => setDetailOpen(false)}>
              关闭
            </Button>
            {detail && (detail.status === 'completed' || detail.status === 'completed_with_errors') ? (
              <Button variant="danger" onClick={() => setRollbackOpen(true)}>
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
        onClose={() => setRollbackOpen(false)}
        eyebrow="ROLLBACK"
        title="回滚此导入批次？"
        size="sm"
        footer={
          <>
            <Button variant="secondary" onClick={() => setRollbackOpen(false)}>
              取消
            </Button>
            <Button variant="danger" loading={rollbackBusy} onClick={() => void rollbackDetail()}>
              确认回滚
            </Button>
          </>
        }
      >
        <p>
          将软删除该批次导入的 {detail?.imported_transactions ?? 0} 笔交易，并回滚相关账户余额。源文件和导入记录会保留为“已回滚”。
        </p>
      </Modal>
    </div>
  );
}
