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

type MetricKey string

const (
	MetricTestCoveragePct  MetricKey = "test_coverage_pct"
	MetricDuplicationPct   MetricKey = "duplication_pct"
	MetricTechDebtRatio    MetricKey = "tech_debt_ratio"
	MetricSonarBugDensity  MetricKey = "sonar_bug_density"
	MetricStaleBranchShare MetricKey = "stale_branch_share"

	MetricDeployFreqPerDay  MetricKey = "deploy_freq_per_day"
	MetricLeadTimeHP50      MetricKey = "lead_time_h_p50"
	MetricDeployBatchLocP50 MetricKey = "deploy_batch_loc_p50"
	MetricPrSizeLocP50      MetricKey = "pr_size_loc_p50"
	MetricChangeFailureRate MetricKey = "change_failure_rate"
	MetricRecoveryHP50      MetricKey = "recovery_h_p50"
	MetricRollbackRate      MetricKey = "rollback_rate"
	MetricEscapedDefectRate MetricKey = "escaped_defect_rate"
	MetricReworkRate        MetricKey = "rework_rate"
	MetricCriticalVulnOpen  MetricKey = "critical_vuln_open"
	MetricVulnAgeP90Days    MetricKey = "vuln_age_p90_days"
	MetricReopenRate        MetricKey = "reopen_rate"

	MetricCiPassRate          MetricKey = "ci_pass_rate"
	MetricPipelineDurP75Min   MetricKey = "pipeline_dur_p75_min"
	MetricCiQueueP75Min       MetricKey = "ci_queue_p75_min"
	MetricCiRerunRate         MetricKey = "ci_rerun_rate"
	MetricCiCostPerPr         MetricKey = "ci_cost_per_pr"
	MetricCiBeforeMergeShare  MetricKey = "ci_before_merge_share"
	MetricUnreviewedMergeRate MetricKey = "unreviewed_merge_rate"
	MetricDirectPushShare     MetricKey = "direct_push_share"
	MetricRubberStampRate     MetricKey = "rubber_stamp_rate"

	MetricFlowEfficiencyPct MetricKey = "flow_efficiency_pct"
	MetricPickupTimeHP50    MetricKey = "pickup_time_h_p50"
	MetricWipPerDev         MetricKey = "wip_per_dev"
	MetricAgingWipShare     MetricKey = "aging_wip_share"
	MetricNetFlowRatio      MetricKey = "net_flow_ratio"
	MetricStgToProdLagH     MetricKey = "stg_to_prod_lag_h"
	MetricReviewRoundsP50   MetricKey = "review_rounds_p50"

	MetricGuardrailCoverage MetricKey = "guardrail_coverage"

	MetricSprintCompletionPct MetricKey = "sprint_completion_pct"
	MetricThroughputStability MetricKey = "throughput_stability"
	MetricVelocityStability   MetricKey = "velocity_stability"
	MetricScopeChurn          MetricKey = "scope_churn"
	MetricSleAttainment       MetricKey = "sle_attainment"
	MetricDueDateHitRate      MetricKey = "due_date_hit_rate"
	MetricCycleTimeSpread     MetricKey = "cycle_time_spread"

	MetricKnowledgeConcentration MetricKey = "knowledge_concentration"
	MetricAfterhoursShare        MetricKey = "afterhours_share"
	MetricCommitSpreadShare      MetricKey = "commit_spread_share"
	MetricReviewSpreadShare      MetricKey = "review_spread_share"

	MetricAiPrShare           MetricKey = "ai_pr_share"
	MetricAiAdoptionPct       MetricKey = "ai_adoption_pct"
	MetricAiEditAcceptRate    MetricKey = "ai_edit_accept_rate"
	MetricAiCostPerMergedPr   MetricKey = "ai_cost_per_merged_pr"
	MetricAiCacheHitRatio     MetricKey = "ai_cache_hit_ratio"
	MetricAiUnmappedRepoShare MetricKey = "ai_unmapped_repo_share"
	MetricMcpErrorRate        MetricKey = "mcp_error_rate"
	MetricAiLeadTimeRatio     MetricKey = "ai_lead_time_ratio"
	MetricAiDefectRatio       MetricKey = "ai_defect_ratio"
	MetricAiQualityDelta      MetricKey = "ai_quality_delta"
)

// Gate facts are not scored; they tell the scorecard whether a gated metric applies to a project.
const (
	FactContributors       MetricKey = "contributors"
	FactSprintsPresent     MetricKey = "sprints_present"
	FactPrsPerDeploy       MetricKey = "prs_per_deploy"
	FactActivity           MetricKey = "activity"
	FactCiOnAws            MetricKey = "ci_on_aws"
	FactPromptsWithRepoURL MetricKey = "prompts_with_repo_url"
)

// Axis groups metrics on the health scorecard.
type Axis string

const (
	AxisThroughput     Axis = "throughput"
	AxisStability      Axis = "stability"
	AxisQuality        Axis = "quality"
	AxisCIHealth       Axis = "ci_health"
	AxisFlow           Axis = "flow"
	AxisPredictability Axis = "predictability"
	AxisSustainability Axis = "sustainability"
	AxisAILeverage     Axis = "ai_leverage"
)

func Axes() []Axis {
	return []Axis{AxisThroughput, AxisStability, AxisQuality, AxisCIHealth, AxisFlow, AxisPredictability, AxisSustainability, AxisAILeverage}
}

// Kind says how a metric's value is produced.
type Kind string

const (
	KindWindow  Kind = "window"
	KindRebuilt Kind = "rebuilt"
	KindStored  Kind = "stored"
	KindFact    Kind = "fact"
)

func Kinds() []Kind { return []Kind{KindWindow, KindRebuilt, KindStored, KindFact} }

// Gate names a precondition a project must meet before a metric is scored.
type Gate string

const (
	GateScrumOnly    Gate = "scrum_only"
	GateAWSOnly      Gate = "aws_only"
	GateTeamSize     Gate = "team_size"
	GateBatch        Gate = "batch"
	GateNeedsRepoURL Gate = "needs_repo_url"
)

func Gates() []Gate {
	return []Gate{GateScrumOnly, GateAWSOnly, GateTeamSize, GateBatch, GateNeedsRepoURL}
}

// MetricRow is the one row every metric query returns.
type MetricRow struct {
	Value       *float64 `json:"value" gorm:"column:value"`
	N           int64    `json:"n" gorm:"column:n"`
	Numerator   *float64 `json:"numerator" gorm:"column:numerator"`
	Denominator *float64 `json:"denominator" gorm:"column:denominator"`

	// Extras holds the metric's declared extra columns, keyed by column name.
	Extras map[string]*float64 `json:"extras,omitempty" gorm:"-"`
}
