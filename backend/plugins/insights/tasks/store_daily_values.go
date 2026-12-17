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

package tasks

import (
	"context"
	"fmt"
	"strings"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
)

const retentionDays = 400

var StoreDailyValuesMeta = plugin.SubTaskMeta{
	Name:             "storeDailyValues",
	EntryPoint:       StoreDailyValues,
	EnabledByDefault: true,
	Description:      "Store today's value of the health metrics that have no history",
	DomainTypes:      []string{plugin.DOMAIN_TYPE_CODE_QUALITY, plugin.DOMAIN_TYPE_CODE},
	ProductTables:    []string{models.DailyValue{}.TableName()},
}

func StoreDailyValues(taskCtx plugin.SubTaskContext) errors.Error {
	data, ok := taskCtx.GetData().(*TaskData)
	if !ok || data == nil {
		return errors.Default.New("insights task data has the wrong type")
	}
	return storeProjectValues(taskCtx.GetContext(), taskCtx.GetLogger(), data)
}

func storeProjectValues(ctx context.Context, logger log.Logger, data *TaskData) errors.Error {
	project := data.Options.ProjectName
	exists, err := data.Store.ProjectExists(project)
	if err != nil {
		return errors.Default.Wrap(err, fmt.Sprintf("check project %s", project))
	}
	if !exists {
		logger.Warn(nil, fmt.Sprintf("project %s no longer exists; daily values not stored", project))
		return nil
	}
	day := models.NewDay(data.Now())
	var skipped, unstored []string
	for _, metric := range data.Metrics {
		if ctx.Err() != nil {
			return errors.Default.Wrap(ctx.Err(), "daily values step cancelled")
		}
		row, err := data.Runner.Run(ctx, metric, project, service.MetricWindow{From: day.Time, To: day.AddDate(0, 0, 1)})
		if err != nil {
			if ctx.Err() != nil {
				return errors.Default.Wrap(ctx.Err(), "daily values step cancelled")
			}
			logger.Warn(err, fmt.Sprintf("metric %s for project %s skipped", metric.Key, project))
			skipped = append(skipped, string(metric.Key))
			continue
		}
		err = data.Store.Upsert(&models.DailyValue{
			ProjectName: project,
			MetricKey:   metric.Key,
			Day:         day,
			Value:       row.Value,
			N:           row.N,
			Numerator:   row.Numerator,
			Denominator: row.Denominator,
		})
		if err != nil {
			logger.Warn(err, fmt.Sprintf("metric %s for project %s not stored", metric.Key, project))
			unstored = append(unstored, string(metric.Key))
		}
	}
	if ctx.Err() != nil {
		return errors.Default.Wrap(ctx.Err(), "daily values step cancelled")
	}
	pruneErr := data.Store.PruneBefore(project, models.NewDay(day.AddDate(0, 0, -retentionDays)))
	if pruneErr != nil {
		logger.Warn(pruneErr, fmt.Sprintf("old daily values of project %s not pruned", project))
	}
	var problems []string
	if len(unstored) > 0 {
		problems = append(problems, "not stored: "+strings.Join(unstored, ", "))
	}
	if len(data.Metrics) > 0 && len(skipped) == len(data.Metrics) {
		problems = append(problems, "every metric query failed")
	}
	if pruneErr != nil {
		problems = append(problems, "old values not pruned")
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.Default.New(fmt.Sprintf("daily values for project %s: ", project) + strings.Join(problems, "; "))
}
