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

package service

import (
	"embed"
	"time"

	"github.com/apache/incubator-devlake/plugins/insights/models"
)

//go:embed sql
var sqlFiles embed.FS

func mustSQL(path string) string {
	content, err := sqlFiles.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return string(content)
}

func mustLandingSQL(name string) string {
	return ExpandFragments(mustSQL("sql/landing/" + name + ".sql"))
}

const maxLandingSpan = 366 * 24 * time.Hour

func timeRange() []Param { return []Param{TimeParam("from"), TimeParam("to")} }

func DefaultQueries() []Runner {
	return []Runner{
		DefineQuery[models.TokensByModelRow](Spec{
			ID:  models.QueryTokensByModel,
			SQL: mustLandingSQL("tokens_by_model"),
			Params: []Param{
				TimeParam("from"),
				TimeParam("to"),
				EnumParam("bucket", string(models.BucketWeek), string(models.BucketMonth)),
			},
			Range:    &RangeRule{From: "from", To: "to", Bucket: "bucket", MaxSpan: maxLandingSpan},
			CacheTTL: 5 * time.Minute,
			MaxRows:  2000,
		}),
		DefineQuery[models.DoraSeriesRow](Spec{
			ID:       models.QueryDoraSeries,
			SQL:      mustLandingSQL("dora_series"),
			Params:   append(timeRange(), EnumParam("bucket", string(models.BucketWeek), string(models.BucketMonth))),
			Range:    &RangeRule{From: "from", To: "to", Bucket: "bucket", MaxSpan: maxLandingSpan},
			CacheTTL: 5 * time.Minute,
			MaxRows:  100,
			Related: []models.MetricKey{
				models.MetricLeadTimeHP50, models.MetricDeployFreqPerDay, models.MetricChangeFailureRate,
				models.MetricRecoveryHP50, models.MetricEscapedDefectRate,
			},
		}),
		DefineQuery[models.DoraStagesRow](Spec{
			ID:       models.QueryDoraStages,
			SQL:      mustLandingSQL("dora_stages"),
			Params:   timeRange(),
			Range:    &RangeRule{From: "from", To: "to", MaxSpan: maxLandingSpan},
			CacheTTL: 5 * time.Minute,
			MaxRows:  2,
			Related:  []models.MetricKey{models.MetricLeadTimeHP50, models.MetricPickupTimeHP50},
		}),
		DefineQuery[models.CycleTimeHistogramRow](Spec{
			ID:       models.QueryCycleTimeHistogram,
			SQL:      mustLandingSQL("cycle_time_histogram"),
			Params:   timeRange(),
			Range:    &RangeRule{From: "from", To: "to", MaxSpan: maxLandingSpan},
			CacheTTL: 5 * time.Minute,
			MaxRows:  6,
			Related:  []models.MetricKey{models.MetricCycleTimeSpread},
		}),
		DefineQuery[models.RecoverySummaryRow](Spec{
			ID:       models.QueryRecoverySummary,
			SQL:      mustLandingSQL("recovery_summary"),
			Params:   timeRange(),
			Range:    &RangeRule{From: "from", To: "to", MaxSpan: maxLandingSpan},
			CacheTTL: 5 * time.Minute,
			MaxRows:  1,
			Related:  []models.MetricKey{models.MetricRecoveryHP50},
		}),
		DefineQuery[models.PeriodPrRow](Spec{
			ID:       models.QueryPeriodPrs,
			SQL:      mustLandingSQL("period_prs"),
			Params:   append(timeRange(), IntParam("limit", 1, 50), IntParam("offset", 0, 10000)),
			Range:    &RangeRule{From: "from", To: "to", MaxSpan: 62 * 24 * time.Hour},
			CacheTTL: 5 * time.Minute,
			MaxRows:  50,
			Related:  []models.MetricKey{models.MetricLeadTimeHP50, models.MetricAiDefectRatio, models.MetricReworkRate},
		}),
		DefineQuery[models.AiVsOtherRow](Spec{
			ID:       models.QueryAiVsOther,
			SQL:      mustLandingSQL("ai_vs_other"),
			Params:   timeRange(),
			Range:    &RangeRule{From: "from", To: "to", MaxSpan: maxLandingSpan},
			CacheTTL: 5 * time.Minute,
			MaxRows:  5,
			Related: []models.MetricKey{
				models.MetricAiLeadTimeRatio, models.MetricReworkRate, models.MetricAiDefectRatio,
				models.MetricReviewRoundsP50, models.MetricPrSizeLocP50,
			},
		}),
		DefineQuery[models.ActionItemRow](Spec{
			ID:  models.QueryActionQueue,
			SQL: mustLandingSQL("action_queue"),
			Params: []Param{
				EnumParam("axis", "all", string(models.AxisFlow), string(models.AxisQuality), string(models.AxisStability), string(models.AxisCIHealth), string(models.AxisAILeverage)),
				IntParam("limit", 1, 100),
				IntParam("offset", 0, 100000),
			},
			PresentWindow: 90 * 24 * time.Hour,
			CacheTTL:      5 * time.Minute,
			MaxRows:       100,
			Timeout:       20 * time.Second,
			Related: []models.MetricKey{
				models.MetricUnreviewedMergeRate, models.MetricCiPassRate, models.MetricCiBeforeMergeShare, models.MetricAgingWipShare,
				models.MetricKnowledgeConcentration, models.MetricReworkRate, models.MetricAiDefectRatio, models.MetricChangeFailureRate,
				models.MetricRecoveryHP50, models.MetricPickupTimeHP50,
			},
		}),
		DefineQuery[models.DataTrustCheckRow](Spec{
			ID:            models.QueryDataTrustChecks,
			Internal:      true,
			SQL:           mustLandingSQL("data_trust_checks"),
			CacheTTL:      5 * time.Minute,
			PresentWindow: 90 * 24 * time.Hour,
			MaxRows:       12,
			Timeout:       45 * time.Second,
		}),
		DefineQuery[models.DataTrustCheckRow](Spec{
			ID:            models.QueryDataTrustCiOnPrCommits,
			Internal:      true,
			SQL:           mustLandingSQL("data_trust_ci_on_pr_commits"),
			CacheTTL:      5 * time.Minute,
			PresentWindow: 90 * 24 * time.Hour,
			MaxRows:       1,
			Timeout:       10 * time.Second,
		}),
		DefineQuery[models.AiAttributionRow](Spec{
			ID:            models.QueryAiAttribution,
			Internal:      true,
			SQL:           mustLandingSQL("ai_attribution"),
			CacheTTL:      5 * time.Minute,
			PresentWindow: 28 * 24 * time.Hour,
			MaxRows:       1,
			Related:       []models.MetricKey{models.MetricAiUnmappedRepoShare},
		}),
		DefineQuery[models.BranchProtectionRow](Spec{
			ID:            models.QueryBranchProtection,
			Internal:      true,
			SQL:           mustLandingSQL("branch_protection"),
			CacheTTL:      5 * time.Minute,
			PresentWindow: 28 * 24 * time.Hour,
			MaxRows:       1,
			Related:       []models.MetricKey{models.MetricDirectPushShare, models.MetricUnreviewedMergeRate},
		}),
	}
}
