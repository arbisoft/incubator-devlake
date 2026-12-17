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
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	helper "github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
)

type Options struct {
	ProjectName string `json:"projectName" mapstructure:"projectName"`
}

func DecodeAndValidateTaskOptions(options map[string]interface{}) (*Options, errors.Error) {
	var op Options
	if err := helper.Decode(options, &op, nil); err != nil {
		return nil, errors.Default.Wrap(err, "error decoding insights task options")
	}
	if strings.TrimSpace(op.ProjectName) == "" {
		return nil, errors.BadInput.New("projectName is required")
	}
	return &op, nil
}

type MetricRunner interface {
	Run(ctx context.Context, metric service.Metric, project string, window service.MetricWindow) (models.MetricRow, errors.Error)
}

type ValueStore interface {
	Upsert(value *models.DailyValue) errors.Error
	PruneBefore(project string, cutoff models.Day) errors.Error
	ProjectExists(project string) (bool, errors.Error)
}

type TaskData struct {
	Options *Options
	Metrics []service.Metric
	Runner  MetricRunner
	Store   ValueStore
	Now     func() time.Time
}
