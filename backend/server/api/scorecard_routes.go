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
	gocontext "context"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/errors"
	scorecardapi "github.com/apache/incubator-devlake/server/api/scorecard"
	"github.com/apache/incubator-devlake/server/services"
	scorecardsvc "github.com/apache/incubator-devlake/server/services/scorecard"
)

// envProductName is the product name shown on the team certificate.
const envProductName = "PRODUCT_NAME"

// registerScorecardRoutes is the composition root for the team scorecard: it serves GET /scorecard and starts the
// daily evaluation. publicURL is the mail service's MAIL_LINK_BASE_URL, so the certificate and the emails show
// the same address. Either it or PRODUCT_NAME may be empty.
func registerScorecardRoutes(r *gin.Engine, basicRes context.BasicRes, admin gin.HandlerFunc, publicURL string) {
	db := basicRes.GetDal()
	logger := basicRes.GetLogger().Nested("scorecard")

	store := errors.Must1(scorecardsvc.NewStore(db, logger))
	projects := errors.Must1(scorecardsvc.NewProjectReader(db))
	seen := errors.Must1(scorecardsvc.NewSeenReader(db))
	syncs := errors.Must1(scorecardsvc.NewSyncReader(db, scorecardsvc.RegisteredConnectionTable, logger))
	evaluator := errors.Must1(scorecardsvc.NewEvaluator(projects, seen, syncs, store, logger))
	ready := func() bool { return services.CurrentStatus() == services.SERVICE_STATUS_READY }
	scheduler := errors.Must1(scorecardsvc.NewScheduler(evaluator, store, ready, logger))
	// The server has no shutdown hook, so the scheduler lives as long as the process.
	go scheduler.Run(gocontext.Background())

	settings := scorecardapi.Settings{
		ProductName: strings.TrimSpace(basicRes.GetConfigReader().GetString(envProductName)),
		PublicURL:   publicURL,
	}
	handlers := errors.Must1(scorecardapi.NewHandlers(store, settings))
	r.GET("/scorecard", admin, handlers.Get)
}
