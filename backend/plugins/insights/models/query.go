/*
Licensed to the Apache Software Foundation (ASF) under one or more
contributor license agreements.  See the NOTICE file distributed with
this work for additional information regarding copyright ownership.
The ASF licenses this file to You under the Apache License, Version 2.0
(the "License"); you may not use this file except in compliance with
the License.  You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package models

type QueryID string

const (
	QueryTokensByModel          QueryID = "landing.tokens_by_model"
	QueryDoraSeries             QueryID = "landing.dora_series"
	QueryDoraStages             QueryID = "landing.dora_stages"
	QueryCycleTimeHistogram     QueryID = "landing.cycle_time_histogram"
	QueryRecoverySummary        QueryID = "landing.recovery_summary"
	QueryPeriodPrs              QueryID = "landing.period_prs"
	QueryAiVsOther              QueryID = "landing.ai_vs_other"
	QueryActionQueue            QueryID = "landing.action_queue"
	QueryDataTrustChecks        QueryID = "landing.data_trust_checks"
	QueryDataTrustCiOnPrCommits QueryID = "landing.data_trust_ci_on_pr_commits"
	QueryAiAttribution          QueryID = "landing.ai_attribution"
	QueryBranchProtection       QueryID = "landing.branch_protection"
)

type Bucket string

const (
	BucketWeek  Bucket = "week"
	BucketMonth Bucket = "month"
)

type ProjectSummary struct {
	Name string `json:"name"`
}

type QueryRequest struct {
	Query    QueryID           `json:"query"`
	Projects []string          `json:"projects"`
	Params   map[string]string `json:"params"`
}

type Meta struct {
	Cached    bool  `json:"cached"`
	TookMs    int64 `json:"tookMs"`
	Truncated bool  `json:"truncated"`
}

type TokensByModelRow struct {
	Period              string  `json:"period" gorm:"column:period"`
	Model               string  `json:"model" gorm:"column:model"`
	InputTokens         int64   `json:"inputTokens" gorm:"column:input_tokens"`
	OutputTokens        int64   `json:"outputTokens" gorm:"column:output_tokens"`
	CacheReadTokens     int64   `json:"cacheReadTokens" gorm:"column:cache_read_tokens"`
	CacheCreationTokens int64   `json:"cacheCreationTokens" gorm:"column:cache_creation_tokens"`
	CostUsd             float64 `json:"costUsd" gorm:"column:cost_usd"`
}

type DoraSeriesRow struct {
	Period               string   `json:"period" gorm:"column:period"`
	Deploys              int64    `json:"deploys" gorm:"column:deploys"`
	Failures             int64    `json:"failures" gorm:"column:failures"`
	ChangeFailureRate    *float64 `json:"changeFailureRate" gorm:"column:change_failure_rate"`
	LeadTimeP50H         *float64 `json:"leadTimeP50H" gorm:"column:lead_time_p50_h"`
	RecoveryP50H         *float64 `json:"recoveryP50H" gorm:"column:recovery_p50_h"`
	PrsMerged            int64    `json:"prsMerged" gorm:"column:prs_merged"`
	DefectsProd          int64    `json:"defectsProd" gorm:"column:defects_prod"`
	DefectsStaging       int64    `json:"defectsStaging" gorm:"column:defects_staging"`
	DefectsProdPer100    *float64 `json:"defectsProdPer100" gorm:"column:defects_prod_per100"`
	DefectsStagingPer100 *float64 `json:"defectsStagingPer100" gorm:"column:defects_staging_per100"`
}

type StageWindow string

const (
	StageWindowCurrent  StageWindow = "current"
	StageWindowPrevious StageWindow = "previous"
)

type DoraStagesRow struct {
	Window  StageWindow `json:"window" gorm:"column:window"`
	CodingH *float64    `json:"codingH" gorm:"column:coding_h"`
	PickupH *float64    `json:"pickupH" gorm:"column:pickup_h"`
	ReviewH *float64    `json:"reviewH" gorm:"column:review_h"`
	DeployH *float64    `json:"deployH" gorm:"column:deploy_h"`
	N       int64       `json:"n" gorm:"column:n"`
}

type CycleTimeBucket string

const (
	CycleTimeLt1h   CycleTimeBucket = "lt_1h"
	CycleTime1hTo8h CycleTimeBucket = "1h_8h"
	CycleTime8hTo1d CycleTimeBucket = "8h_24h"
	CycleTime1dTo1w CycleTimeBucket = "1d_7d"
	CycleTime1wTo4w CycleTimeBucket = "1w_4w"
	CycleTimeGte4w  CycleTimeBucket = "gte_4w"
)

type CycleTimeHistogramRow struct {
	Bucket CycleTimeBucket `json:"bucket" gorm:"column:bucket"`
	Prs    int64           `json:"prs" gorm:"column:prs"`
	Share  float64         `json:"share" gorm:"column:share"`
}

type RecoverySummaryRow struct {
	MeanH   *float64 `json:"meanH" gorm:"column:mean_h"`
	MedianH *float64 `json:"medianH" gorm:"column:median_h"`
	WorstH  *float64 `json:"worstH" gorm:"column:worst_h"`
	N       int64    `json:"n" gorm:"column:n"`
}

type PrOutcome string

const (
	PrOutcomeFailedDeployment PrOutcome = "failed_deployment"
	PrOutcomeReworked         PrOutcome = "reworked"
	PrOutcomeNotDeployed      PrOutcome = "not_deployed"
	PrOutcomeClean            PrOutcome = "clean"
)

type PeriodPrRow struct {
	ID        string    `json:"id" gorm:"column:id"`
	Key       string    `json:"key" gorm:"column:pr_key"`
	Title     string    `json:"title" gorm:"column:title"`
	Url       string    `json:"url" gorm:"column:url"`
	Repo      string    `json:"repo" gorm:"column:repo"`
	Ai        bool      `json:"ai" gorm:"column:ai"`
	Model     string    `json:"model" gorm:"column:model"`
	LeadTimeH *float64  `json:"leadTimeH" gorm:"column:lead_time_h"`
	Outcome   PrOutcome `json:"outcome" gorm:"column:outcome"`
	Total     int64     `json:"total" gorm:"column:total"`
}

type AiVsOtherMetric string

const (
	AiVsOtherLeadTimeP50H       AiVsOtherMetric = "lead_time_p50_h"
	AiVsOtherRework             AiVsOtherMetric = "rework"
	AiVsOtherFailedDeployPer100 AiVsOtherMetric = "failed_deploy_per_100"
	AiVsOtherReviewRoundsP50    AiVsOtherMetric = "review_rounds_p50"
	AiVsOtherPrSizeLocP50       AiVsOtherMetric = "pr_size_loc_p50"
)

type AiVsOtherRow struct {
	Metric AiVsOtherMetric `json:"metric" gorm:"column:metric"`
	Ai     *float64        `json:"ai" gorm:"column:ai"`
	Other  *float64        `json:"other" gorm:"column:other"`
	AiN    int64           `json:"aiN" gorm:"column:ai_n"`
	OtherN int64           `json:"otherN" gorm:"column:other_n"`
}

type ActionType string

const (
	ActionTypePrAwaitingReview          ActionType = "pr_awaiting_review"
	ActionTypeAgingWorkItem             ActionType = "aging_work_item"
	ActionTypeFailingPipeline           ActionType = "failing_pipeline"
	ActionTypeMergedWithoutReview       ActionType = "merged_without_review"
	ActionTypeMergedWithRedCi           ActionType = "merged_with_red_ci"
	ActionTypeAiPrReworked              ActionType = "ai_pr_reworked"
	ActionTypeDominantAuthor            ActionType = "dominant_author"
	ActionTypeOpenFailedDeployment      ActionType = "open_failed_deployment"
	ActionTypeRecoveredFailedDeployment ActionType = "recovered_failed_deployment"
	ActionTypeAiPrFailedDeployment      ActionType = "ai_pr_failed_deployment"
)

type ActionItemRow struct {
	Type            ActionType `json:"type" gorm:"column:type"`
	Axis            Axis       `json:"axis" gorm:"column:axis"`
	Severity        int64      `json:"severity" gorm:"column:severity"`
	EntityId        string     `json:"entityId" gorm:"column:entity_id"`
	Title           string     `json:"title" gorm:"column:title"`
	Url             string     `json:"url" gorm:"column:url"`
	AgeDays         *float64   `json:"ageDays" gorm:"column:age_days"`
	Owner           string     `json:"owner" gorm:"column:owner"`
	Hours           *float64   `json:"hours" gorm:"column:hours"`
	Lines           *int64     `json:"lines" gorm:"column:lines"`
	Failed          *int64     `json:"failed" gorm:"column:failed"`
	Total           *int64     `json:"total" gorm:"column:total"`
	Share           *float64   `json:"share" gorm:"column:share"`
	ItemsTotal      int64      `json:"itemsTotal" gorm:"column:items_total"`
	Urgent          int64      `json:"urgent" gorm:"column:urgent"`
	FlowCount       int64      `json:"flowCount" gorm:"column:flow_count"`
	QualityCount    int64      `json:"qualityCount" gorm:"column:quality_count"`
	StabilityCount  int64      `json:"stabilityCount" gorm:"column:stability_count"`
	CiHealthCount   int64      `json:"ciHealthCount" gorm:"column:ci_health_count"`
	AiLeverageCount int64      `json:"aiLeverageCount" gorm:"column:ai_leverage_count"`
}

type AiAttributionRow struct {
	ByRepo        int64 `json:"byRepo" gorm:"column:by_repo"`
	ByConnection  int64 `json:"byConnection" gorm:"column:by_connection"`
	Attributed    int64 `json:"attributed" gorm:"column:attributed"`
	OrgPrompts    int64 `json:"orgPrompts" gorm:"column:org_prompts"`
	OrgAttributed int64 `json:"orgAttributed" gorm:"column:org_attributed"`
}

type BranchProtectionRow struct {
	DirectPushes          int64    `json:"directPushes" gorm:"column:direct_pushes"`
	MergedPrs             int64    `json:"mergedPrs" gorm:"column:merged_prs"`
	MergedWithoutApproval int64    `json:"mergedWithoutApproval" gorm:"column:merged_without_approval"`
	MeanApprovers         *float64 `json:"meanApprovers" gorm:"column:mean_approvers"`
}
