/*
 * Licensed to the Apache Software Foundation (ASF) under one or more
 * contributor license agreements.  See the NOTICE file distributed with
 * this work for additional information regarding copyright ownership.
 * The ASF licenses this file to You under the Apache License, Version 2.0
 * (the "License"); you may not use this file except in compliance with
 * the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */

export const INSIGHTS_BASE_PATH = '/plugins/insights';

export const QUERY_ID = {
  TOKENS_BY_MODEL: 'landing.tokens_by_model',
  DORA_SERIES: 'landing.dora_series',
  DORA_STAGES: 'landing.dora_stages',
  CYCLE_TIME_HISTOGRAM: 'landing.cycle_time_histogram',
  RECOVERY_SUMMARY: 'landing.recovery_summary',
  PERIOD_PRS: 'landing.period_prs',
  AI_VS_OTHER: 'landing.ai_vs_other',
  ACTION_QUEUE: 'landing.action_queue',
} as const;

export const AXIS = {
  THROUGHPUT: 'throughput',
  STABILITY: 'stability',
  QUALITY: 'quality',
  CI_HEALTH: 'ci_health',
  FLOW: 'flow',
  PREDICTABILITY: 'predictability',
  SUSTAINABILITY: 'sustainability',
  AI_LEVERAGE: 'ai_leverage',
} as const;

export const BAND = { ELITE: 'elite', HIGH: 'high', MEDIUM: 'medium', LOW: 'low' } as const;

export const METRIC_STATE = { OK: 'ok', NO_DATA: 'no_data', TIMED_OUT: 'timed_out', ERROR: 'error' } as const;

export const GATE_TYPE = { NA: 'na', INSUFFICIENT: 'insufficient', NO_DATA: 'no_data' } as const;

export const LIVENESS = {
  UNKNOWN: 'unknown',
  DORMANT: 'dormant',
  IN_FLIGHT_NOT_LANDING: 'in_flight_not_landing',
  PLANNING_ONLY: 'planning_only',
  SHIPPING_UNTRACKED: 'shipping_untracked',
  LOW: 'low',
  ACTIVE: 'active',
} as const;

export const KIND = { WINDOW: 'window', REBUILT: 'rebuilt', STORED: 'stored', FACT: 'fact' } as const;

export const ACTION_TYPE = {
  PR_AWAITING_REVIEW: 'pr_awaiting_review',
  AGING_WORK_ITEM: 'aging_work_item',
  FAILING_PIPELINE: 'failing_pipeline',
  MERGED_WITHOUT_REVIEW: 'merged_without_review',
  MERGED_WITH_RED_CI: 'merged_with_red_ci',
  AI_PR_REWORKED: 'ai_pr_reworked',
  DOMINANT_AUTHOR: 'dominant_author',
  OPEN_FAILED_DEPLOYMENT: 'open_failed_deployment',
  RECOVERED_FAILED_DEPLOYMENT: 'recovered_failed_deployment',
  AI_PR_FAILED_DEPLOYMENT: 'ai_pr_failed_deployment',
} as const;

export const DATA_TRUST_CHECK = {
  GIT_COMMITS_FRESHNESS: 'git_commits_freshness',
  PULL_REQUESTS_FRESHNESS: 'pull_requests_freshness',
  ISSUE_CHANGELOGS_PRESENT: 'issue_changelogs_present',
  PR_DEPLOYMENT_LINK: 'pr_deployment_link',
  CLAUDE_IDENTITY_JOIN: 'claude_identity_join',
  CI_QUEUE_TIME: 'ci_queue_time',
  OTEL_REPO_ATTRIBUTION: 'otel_repo_attribution',
  CLAUDE_EVENTS_LANDED: 'claude_events_landed',
  REPO_SCOPE_COVERAGE: 'repo_scope_coverage',
  SONAR_FRESHNESS: 'sonar_freshness',
  PRODUCTION_DEPLOYMENTS: 'production_deployments',
  CI_ON_PR_COMMITS: 'ci_on_pr_commits',
  REVIEW_DATA: 'review_data',
} as const;

export const DATA_TRUST_STATUS = {
  OK: 'ok',
  PARTIAL: 'partial',
  STALE: 'stale',
  MISSING: 'missing',
  DEAD: 'dead',
} as const;

export const DATA_TRUST_NOTE = { NONE: '', EXPECTED_WITHOUT_AWS: 'expected_without_aws' } as const;

export const PART_STATE = { OK: 'ok', TIMED_OUT: 'timed_out', ERROR: 'error' } as const;

export const PR_OUTCOME = {
  FAILED_DEPLOYMENT: 'failed_deployment',
  REWORKED: 'reworked',
  NOT_DEPLOYED: 'not_deployed',
  CLEAN: 'clean',
} as const;

export const CYCLE_BUCKET = {
  LT_1H: 'lt_1h',
  H1_TO_H8: '1h_8h',
  H8_TO_D1: '8h_24h',
  D1_TO_W1: '1d_7d',
  W1_TO_W4: '1w_4w',
  GTE_4W: 'gte_4w',
} as const;

export const STAGE_WINDOW = { CURRENT: 'current', PREVIOUS: 'previous' } as const;

export const AI_VS_OTHER_METRIC = {
  LEAD_TIME_P50_H: 'lead_time_p50_h',
  REWORK: 'rework',
  FAILED_DEPLOY_PER_100: 'failed_deploy_per_100',
  REVIEW_ROUNDS_P50: 'review_rounds_p50',
  PR_SIZE_LOC_P50: 'pr_size_loc_p50',
} as const;

export const HEALTH_SETTING_KIND = {
  AXIS_WEIGHT: 'axis_weight',
  METRIC_WEIGHT: 'metric_weight',
  METRIC_ENABLED: 'metric_enabled',
  METRIC_ANCHORS: 'metric_anchors',
  METRIC_MIN_N: 'metric_min_n',
  GATE_THRESHOLD: 'gate_threshold',
} as const;

export const BUSY_STATUS = 503;
export const UINT32_RANGE = 2 ** 32;
export const RETRY_DELAY_MS = 1500;
export const RETRY_JITTER_MS = 500;
export const HEALTH_TIMEOUT_MS = 120000;
export const QUERY_TIMEOUT_MS = 60000;
