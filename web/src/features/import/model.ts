export type TypeDefaults = Record<string, Record<string, string>>;

export const initialTypeDefaults: TypeDefaults = {
  withdrawal: { source_account: '', destination_account: '' },
  deposit: { source_account: '', destination_account: '' },
};

export const PRESETS_KEY = 'mingwenfly.import.presets.v1';

export interface ImportPreset {
  id: string;
  name: string;
  headers: string[];
  mapping: Record<string, string>;
  defaults: Record<string, string>;
  typeDefaults: TypeDefaults;
  createdAt: string;
}

export function headersKey(headers: string[]): string {
  return headers.map((h) => h.trim().toLowerCase()).join('\u0000');
}

export function loadPresets(): ImportPreset[] {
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

export function persistPresets(presets: ImportPreset[]) {
  try {
    localStorage.setItem(PRESETS_KEY, JSON.stringify(presets));
  } catch {
    // Presets are a convenience; ignore quota/private-mode failures.
  }
}

export function statusLabel(status: string): string {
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

export function statusBadge(status: string): string {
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

export function batchStatusLabel(status: string): string {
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

