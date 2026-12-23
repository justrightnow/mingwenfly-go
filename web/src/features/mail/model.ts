import type { MailAccount } from '../../api';

export interface AccountForm {
  name: string;
  email: string;
  imap_host: string;
  imap_port: string;
  imap_tls: boolean;
  username: string;
  password: string;
  folders: string;
  since_days: string;
  enabled: boolean;
  auto_import: boolean;
  withdrawal_source: string;
  withdrawal_destination: string;
  deposit_source: string;
  deposit_destination: string;
  currency: string;
  ignore_source_account: boolean;
  ignore_destination_account: boolean;
}

export const emptyForm: AccountForm = {
  name: '',
  email: '',
  imap_host: '',
  imap_port: '993',
  imap_tls: true,
  username: '',
  password: '',
  folders: 'INBOX',
  since_days: '30',
  enabled: true,
  auto_import: false,
  withdrawal_source: '',
  withdrawal_destination: '',
  deposit_source: '',
  deposit_destination: '',
  currency: 'CNY',
  ignore_source_account: false,
  ignore_destination_account: false,
};

export function mailProviderLabel(provider?: string): string {
  switch (provider) {
    case 'gmail':
      return 'Gmail';
    case 'outlook':
      return 'Outlook';
    default:
      return '密码';
  }
}

export function oauthProviderName(provider: string | null | undefined): string {
  if (provider === 'gmail') return 'Gmail';
  if (provider === 'outlook') return 'Outlook';
  return '邮箱';
}

export function isOAuthAccount(account: MailAccount | null): boolean {
  return Boolean(account && (account.provider === 'gmail' || account.provider === 'outlook' || account.has_oauth));
}

export function isOAuthConnected(account: MailAccount | null): boolean {
  return Boolean(account && account.has_oauth);
}

export function attachmentStatusLabel(status: string): string {
  switch (status) {
    case 'staged':
      return '待确认';
    case 'imported':
      return '已导入';
    case 'error':
      return '错误';
    default:
      return status;
  }
}

export function attachmentStatusBadge(status: string): string {
  switch (status) {
    case 'imported':
      return 'badge badge--tx-deposit';
    case 'error':
      return 'badge badge--tx-withdrawal';
    default:
      return 'badge badge--tx-opening_balance';
  }
}

export function previewStatusLabel(status: string): string {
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
    default:
      return status;
  }
}

export function previewStatusBadge(status: string): string {
  switch (status) {
    case 'ok':
      return 'badge badge--tx-deposit';
    case 'error':
      return 'badge badge--tx-withdrawal';
    case 'duplicate':
      return 'badge badge--tx-transfer';
    case 'suspected_duplicate':
      return 'badge badge--tx-opening_balance';
    default:
      return 'badge';
  }
}

export function splitFolders(raw: string): string[] {
  const folders = raw
    .split(/[,，\n]/)
    .map((part) => part.trim())
    .filter(Boolean);
  return folders.length > 0 ? folders : ['INBOX'];
}

export function buildTypeDefaults(form: AccountForm): Record<string, Record<string, string>> {
  const out: Record<string, Record<string, string>> = {};
  const add = (type: string, source: string, destination: string) => {
    const item: Record<string, string> = {};
    if (source.trim()) item.source_account = source.trim();
    if (destination.trim()) item.destination_account = destination.trim();
    if (Object.keys(item).length > 0) out[type] = item;
  };
  add('withdrawal', form.withdrawal_source, form.withdrawal_destination);
  add('deposit', form.deposit_source, form.deposit_destination);
  return out;
}

