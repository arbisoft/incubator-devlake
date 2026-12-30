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
	"testing"
	"time"

	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
)

func TestDefaultQueriesRegister(t *testing.T) {
	registry, err := NewRegistry(DefaultQueries()...)
	require.NoError(t, err)
	_, found := registry.Get(models.QueryTokensByModel)
	require.True(t, found)
	keys := make([]models.MetricKey, 0)
	for _, metric := range DefaultMetrics() {
		keys = append(keys, metric.Key)
	}
	require.NoError(t, registry.CheckRelated(keys))
	for _, runner := range DefaultQueries() {
		require.Equal(t, 5*time.Minute, runner.Spec().CacheTTL, runner.Spec().ID)
	}
}

func TestDefaultQueriesKeepTheDataTrustOnesInternal(t *testing.T) {
	internal := make([]models.QueryID, 0)
	for _, runner := range DefaultQueries() {
		if runner.Spec().Internal {
			internal = append(internal, runner.Spec().ID)
		}
	}
	require.ElementsMatch(t, []models.QueryID{
		models.QueryDataTrustChecks, models.QueryDataTrustCiOnPrCommits, models.QueryAiAttribution, models.QueryBranchProtection,
	}, internal)
}
