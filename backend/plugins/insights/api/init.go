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

package api

import (
	"context"
	"time"

	corecontext "github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"gorm.io/gorm"
)

const (
	cacheMaxEntries = 500
	healthGateSlots = 6
	queryGateSlots  = 4
)

type insightsService interface {
	ListProjects(ctx context.Context, caller service.Caller) ([]models.ProjectSummary, errors.Error)
	RunQuery(ctx context.Context, caller service.Caller, req models.QueryRequest) (service.Response, errors.Error)
	GetProjectSettings(ctx context.Context, caller service.Caller, project string) (models.ProjectSettingsResponse, errors.Error)
	PutProjectSettings(ctx context.Context, caller service.Caller, project string, in service.ProjectSettings) (models.ProjectSettingsResponse, errors.Error)
}

type healthSettingsService interface {
	GetHealthSettings(ctx context.Context, caller service.Caller) (models.HealthSettingsResponse, errors.Error)
	PutHealthSettings(ctx context.Context, caller service.Caller, req models.HealthSettingsRequest) (models.HealthSettingsResponse, errors.Error)
	ResetHealthSetting(ctx context.Context, caller service.Caller, kind, key string) (models.HealthSettingsResponse, errors.Error)
}

type healthScoreService interface {
	Health(ctx context.Context, caller service.Caller, project, asOf, axis string) (models.HealthResponse, errors.Error)
	Trend(ctx context.Context, caller service.Caller, project, axis, asOf string) (models.TrendResponse, errors.Error)
	ForgetProject(project string)
}

var (
	svc       insightsService
	healthSvc healthSettingsService
	scoreSvc  healthScoreService
)

func Init(basicRes corecontext.BasicRes, reader *gorm.DB) errors.Error {
	registry, err := service.NewRegistry(service.DefaultQueries()...)
	if err != nil {
		return err
	}
	metrics := service.DefaultMetrics()
	known := make([]models.MetricKey, 0, len(metrics))
	for _, metric := range metrics {
		known = append(known, metric.Key)
	}
	if err = registry.CheckRelated(known); err != nil {
		return err
	}
	settings, err := service.NewProjectSettingsStore(basicRes.GetDal())
	if err != nil {
		return err
	}
	healthSettings, err := service.NewHealthSettingsStore(basicRes.GetDal())
	if err != nil {
		return err
	}
	metricReader, err := service.NewMetricReader(reader, basicRes.GetLogger(), time.Now, settings)
	if err != nil {
		return err
	}
	dailyValues, err := service.NewDailyValueStore(basicRes.GetDal())
	if err != nil {
		return err
	}
	built, err := service.NewInsights(service.Deps{
		Scope:    service.NewMappingScope(basicRes.GetDal()),
		Reader:   reader,
		Registry: registry,
		Cache:    service.NewCache(time.Now, cacheMaxEntries),
		Now:      time.Now,
		Settings: settings,
		Logger:   basicRes.GetLogger(),

		HealthSettings: healthSettings,
		Metrics:        metrics,
		Facts:          service.DefaultFacts(),
		MetricRunner:   metricReader,
		StoredValues:   dailyValues,
		Gate:           service.NewHealthGate(healthGateSlots),
		QueryGate:      service.NewHealthGate(queryGateSlots),
		PipelineState:  service.NewPipelineStateReader(reader),
	})
	if err != nil {
		return err
	}
	svc = built
	healthSvc = built
	scoreSvc = built
	trustSvc = built
	return nil
}
