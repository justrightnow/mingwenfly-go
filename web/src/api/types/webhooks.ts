export interface Webhook {
  id: string;
  name: string;
  url: string;
  secret?: string;
  events: string[];
  active: boolean;
  created_at: string;
  updated_at?: string;
}

export interface WebhookInput {
  name: string;
  url: string;
  secret?: string;
  events?: string[];
  active?: boolean;
}

export interface WebhookDelivery {
  id: string;
  webhook_id: string;
  event: string;
  url: string;
  payload: string;
  status_code: number;
  response_body?: string;
  error?: string;
  success: boolean;
  attempts?: number;
  duration_ms: number;
  created_at: string;
}

export interface Notification {
  id: string;
  title: string;
  message: string;
  type: string;
  read: boolean;
  created_at: string;
}
