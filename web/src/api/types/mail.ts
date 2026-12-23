export interface MailFolderState {
  uidvalidity: number;
  last_uid: number;
  last_sync_at: string;
}

export type MailOAuthProvider = 'gmail' | 'outlook';

export interface MailOAuthProviders {
  redirect_url: string;
  providers: Record<MailOAuthProvider, { label: string; configured: boolean }>;
}

export interface MailOAuthConfigInput {
  provider: MailOAuthProvider;
  client_id: string;
  client_secret: string;
  redirect_url?: string;
}

export interface MailOAuthDisconnectResult {
  account_id: string;
  remote_revoked: boolean;
  warning?: string;
}

export interface MailAccount {
  id: string;
  name: string;
  email: string;
  imap_host: string;
  imap_port: number;
  imap_tls: boolean;
  username: string;
  provider?: 'password' | MailOAuthProvider | string;
  has_password: boolean;
  has_oauth?: boolean;
  oauth_expires_at?: string;
  oauth_scope?: string;
  folders: string[];
  since_days: number;
  enabled: boolean;
  auto_import: boolean;
  mapping?: Record<string, string>;
  defaults?: Record<string, string>;
  type_defaults?: Record<string, Record<string, string>>;
  sync_state?: Record<string, MailFolderState>;
  last_sync_at?: string;
  last_error?: string;
  created_at: string;
  updated_at: string;
}

export interface MailAttachment {
  id: string;
  account_id: string;
  mail_message_id: string;
  filename: string;
  content_type?: string;
  size_bytes: number;
  sha256?: string;
  status: string;
  import_batch_id?: string;
  error?: string;
  created_at: string;
}

export interface MailMessage {
  id: string;
  account_id: string;
  folder: string;
  uid: number;
  message_id?: string;
  subject: string;
  sender: string;
  received_at: string;
  attachment_count: number;
  csv_count: number;
  status: string;
  error?: string;
  created_at: string;
  attachments?: MailAttachment[];
}

export interface MailSyncResult {
  account_id: string;
  folders: string[];
  scanned_messages: number;
  stored_messages: number;
  skipped_messages: number;
  staged_attachments: number;
  imported_attachments: number;
  import_batches?: string[];
  errors?: string[];
  last_sync_at: string;
}

export interface MailAccountInput {
  name?: string;
  email: string;
  imap_host: string;
  imap_port?: number;
  imap_tls?: boolean;
  username?: string;
  password?: string;
  folders?: string[];
  since_days?: number;
  enabled?: boolean;
  auto_import?: boolean;
  mapping?: Record<string, string>;
  defaults?: Record<string, string>;
  type_defaults?: Record<string, Record<string, string>>;
}

export interface MailAttachmentOptions {
  mapping?: Record<string, string>;
  defaults?: Record<string, string>;
  type_defaults?: Record<string, Record<string, string>>;
  skip_rows?: number[];
  skip_suspected?: boolean;
  allow_duplicates?: boolean;
  limit?: number;
}
