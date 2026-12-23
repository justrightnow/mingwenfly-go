export interface ImportFieldMeta {
  key: string;
  label: string;
  required: boolean;
}

export interface ImportParsedRow {
  date: string;
  type: string;
  source_account: string;
  destination_account: string;
  amount: string;
  currency: string;
  description: string;
  category: string;
  budget: string;
  notes: string;
  external_id: string;
  cleared: boolean;
  reconciled: boolean;
  tags?: string[];
}

export interface ImportPreviewRow {
  row_number: number;
  raw?: Record<string, string>;
  parsed: ImportParsedRow;
  errors?: string[];
  status: 'ok' | 'error' | 'duplicate' | 'suspected_duplicate' | 'skip' | string;
  duplicate_kind?: string;
  duplicate_message?: string;
  matched_group_id?: string;
  skip?: boolean;
  skip_reason?: string;
}

export interface ImportPreviewSummary {
  ok: number;
  errors: number;
  exact_duplicates: number;
  suspected_duplicates: number;
  skipped: number;
}

export interface ImportPreview {
  filename: string;
  file_sha256?: string;
  fields: ImportFieldMeta[];
  headers: string[];
  suggested_mapping: Record<string, string>;
  mapping: Record<string, string>;
  missing_fields?: string[];
  defaults?: Record<string, string>;
  type_defaults?: Record<string, Record<string, string>>;
  total_rows: number;
  truncated: boolean;
  rows: ImportPreviewRow[];
  summary: ImportPreviewSummary;
}

export interface ImportRow {
  id?: string;
  batch_id?: string;
  row_number: number;
  status: string;
  raw?: Record<string, unknown>;
  parsed?: Record<string, unknown>;
  error?: string;
  dedup_kind?: string;
  dedup_message?: string;
  matched_group_id?: string;
  transaction_group_id?: string;
  skip_reason?: string;
  created_at?: string;
}

export interface ImportBatch {
  id: string;
  source: string;
  filename: string;
  file_sha256?: string;
  mapping?: Record<string, string>;
  status: string;
  total_rows: number;
  imported_transactions: number;
  imported_journal_lines: number;
  skipped_duplicates: number;
  skipped_suspected: number;
  skipped_rows: number;
  error_count: number;
  summary?: Record<string, unknown>;
  created_at: string;
  completed_at?: string;
  rows?: ImportRow[];
}

export interface ImportOptions {
  mapping?: Record<string, string>;
  defaults?: Record<string, string>;
  typeDefaults?: Record<string, Record<string, string>>;
  skipRows?: number[];
  skipSuspected?: boolean;
  allowDuplicates?: boolean;
  limit?: number;
}
