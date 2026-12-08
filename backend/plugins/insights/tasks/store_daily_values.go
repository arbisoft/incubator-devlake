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
	"time"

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
	storeProjectValues(taskCtx.GetContext(), taskCtx.GetLogger(), data)
	return nil
}

func storeProjectValues(ctx context.Context, logger log.Logger, data *TaskData) {
	project := data.Options.ProjectName
	now := data.Now().UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for _, metric := range data.Metrics {
		row, err := data.Runner.Run(ctx, metric, project, service.MetricWindow{From: now, To: now})
		if err != nil {
			logger.Warn(err, fmt.Sprintf("metric %s for project %s skipped", metric.Key, project))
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
		}
	}
	if err := data.Store.PruneBefore(project, day.AddDate(0, 0, -retentionDays)); err != nil {
		logger.Warn(err, fmt.Sprintf("old daily values of project %s not pruned", project))
	}
}
