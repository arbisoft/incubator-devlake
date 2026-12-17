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

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/server/api/integration/services"
	"github.com/apache/incubator-devlake/server/api/integration/utils"
)

// periodStats records the whole period the GitHub route passed on.
type periodStats struct {
	fakeStats
	period utils.Period
}

func (f *periodStats) GitHub(email string, p utils.Period) (*services.GitHubStats, errors.Error) {
	f.period = p
	return f.fakeStats.GitHub(email, p)
}

func TestGitHubStatsPassesIncludeIDsToTheService(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		{"", ""},
		{"&include_ids=true", "true"},
		{"&include_ids=false", "false"},
		{"&include_ids=yes", "yes"}, // the service rejects it, so the handler must not guess
		{"&include_ids=", ""},
	}
	for _, tc := range tests {
		t.Run(tc.query, func(t *testing.T) {
			stats := &periodStats{}

			resp := get(newTestRouter(t, stats, true), "/stats/abc@arbisoft.com/github?tf=1w"+tc.query)

			if resp.Code != http.StatusOK {
				t.Fatalf("status = %d %s, want 200", resp.Code, resp.Body.String())
			}
			if stats.period.IncludeIDs != tc.want || stats.period.TimeFrame != "1w" {
				t.Errorf("service got period %+v, want IncludeIDs %q and tf 1w", stats.period, tc.want)
			}
		})
	}
}

func TestGitHubStatsReturns400ForABadIncludeIDsValue(t *testing.T) {
	stats := &fakeStats{err: errors.BadInput.New("include_ids must be true or false")}

	resp := get(newTestRouter(t, stats, true), "/stats/abc@arbisoft.com/github?tf=1w&include_ids=yes")

	if resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), "include_ids must be true or false") {
		t.Errorf("GET = %d %s, want 400 naming include_ids", resp.Code, resp.Body.String())
	}
}

func TestOtherStatsRoutesIgnoreIncludeIDs(t *testing.T) {
	for _, path := range []string{"jira", "ai_usage", "ai_cost"} {
		t.Run(path, func(t *testing.T) {
			resp := get(newTestRouter(t, &fakeStats{}, true), "/stats/abc@arbisoft.com/"+path+"?tf=1w&include_ids=yes")

			if resp.Code != http.StatusOK {
				t.Errorf("GET /stats/.../%s?include_ids=yes = %d %s, want 200: the parameter is GitHub only", path, resp.Code, resp.Body.String())
			}
		})
	}
}
