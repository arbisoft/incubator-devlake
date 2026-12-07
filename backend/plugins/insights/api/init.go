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
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
)

const (
	accessEnabledKey = "AUTH_ACCESS_ENABLED"
	cacheMaxEntries  = 500
)

type insightsService interface {
	ListProjects(ctx context.Context, user *common.User) ([]models.ProjectSummary, errors.Error)
	RunQuery(ctx context.Context, user *common.User, req models.QueryRequest) (service.Response, errors.Error)
}

var svc insightsService

func Init(basicRes corecontext.BasicRes) errors.Error {
	cfg := basicRes.GetConfigReader()
	reader, err := service.OpenReader(cfg, basicRes.GetLogger())
	if err != nil {
		return err
	}
	registry, err := service.NewRegistry(service.DefaultQueries()...)
	if err != nil {
		return err
	}
	built, err := service.NewInsights(service.Deps{
		Scope:    service.NewMappingScope(basicRes.GetDal(), cfg.GetBool(accessEnabledKey)),
		Reader:   reader,
		Registry: registry,
		Cache:    service.NewCache(time.Now, cacheMaxEntries),
		Now:      time.Now,
	})
	if err != nil {
		return err
	}
	svc = built
	return nil
}
