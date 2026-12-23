export interface RuleTrigger {
  field: string;
  operator: string;
  value: string;
}

export interface RuleAction {
  field: string;
  value: string;
}

export interface Rule {
  id: string;
  name: string;
  field: string;
  operator: string;
  value: string;
  action_field: string;
  action_value: string;
  enabled: boolean;
  priority: number;
  rule_group_id?: string;
  stop_processing: boolean;
  any_trigger: boolean;
  triggers?: RuleTrigger[];
  actions?: RuleAction[];
}

export interface RuleInput {
  name: string;
  enabled?: boolean;
  priority?: number;
  stop_processing?: boolean;
  any_trigger?: boolean;
  triggers: RuleTrigger[];
  actions: RuleAction[];
}

export interface RuleChange {
  group_id: string;
  before_description: string;
  after_description: string;
  category_id?: string;
  budget_id?: string;
  tag_ids?: string[];
  cleared: boolean;
  reconciled?: boolean;
}

export interface RuleFieldInfo {
  key: string;
  label: string;
}

export interface RuleSchema {
  fields: RuleFieldInfo[];
  operators: RuleFieldInfo[];
  action_fields: RuleFieldInfo[];
}

export interface RuleRunResult {
  dry_run: boolean;
  matched_groups: number;
  updated_groups: number;
  updated_lines: number;
  changes?: RuleChange[];
}
