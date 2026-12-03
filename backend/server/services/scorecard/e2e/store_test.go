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

package e2e

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/helpers/e2ehelper"
	"github.com/apache/incubator-devlake/impls/logruslog"
	otelimpl "github.com/apache/incubator-devlake/plugins/claude_otel/impl"
	"github.com/apache/incubator-devlake/server/services/scorecard"
)

// TestSaveOverlappingRunsKeepOneRow starts several evaluations of one project at the same moment. The unique
// project_name index and the row lock must leave exactly one row, with the last level change recorded once.
func TestSaveOverlappingRunsKeepOneRow(t *testing.T) {
	tester := e2ehelper.NewDataFlowTester(t, "scorecard", otelimpl.ClaudeOtel{})
	tester.FlushTabler(&models.TeamLevel{})
	store, err := scorecard.NewStore(tester.Dal, logruslog.Global)
	require.Nil(t, err)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	live := scorecard.LastSeen{}
	for _, c := range scorecard.Categories {
		live[c] = now.Add(-time.Hour)
	}

	const runs = 8
	var wg sync.WaitGroup
	errs := make(chan error, runs)
	for i := 0; i < runs; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if saveErr := store.Save("overlap", live, "", now); saveErr != nil {
				errs <- saveErr
			}
		}()
	}
	wg.Wait()
	close(errs)

	for saveErr := range errs {
		t.Errorf("overlapping Save failed: %v", saveErr)
	}
	var rows []models.TeamLevel
	require.Nil(t, tester.Dal.All(&rows, dal.Where("project_name = ?", "overlap")))
	require.Len(t, rows, 1, "one row per project")
	assert.Equal(t, scorecard.LevelOne, rows[0].Level)
	assert.Equal(t, scorecard.LevelZero, rows[0].PreviousLevel)
}
