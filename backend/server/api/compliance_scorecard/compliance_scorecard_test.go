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

package compliancescorecard

import (
	"reflect"
	"testing"

	"github.com/apache/incubator-devlake/server/api/shared"
	"github.com/apache/incubator-devlake/server/services"
)

func TestInScope(t *testing.T) {
	rows := []services.ComplianceScorecardRow{{Project: "A"}, {Project: "B"}, {Project: "C"}}
	cases := []struct {
		name  string
		scope shared.ProjectScope
		want  []services.ComplianceScorecardRow
	}{
		{name: "all projects", scope: shared.AllProjects(), want: rows},
		{name: "two of three", scope: shared.ProjectScope{Names: []string{"A", "C"}}, want: []services.ComplianceScorecardRow{{Project: "A"}, {Project: "C"}}},
		{name: "none", scope: shared.ProjectScope{}, want: []services.ComplianceScorecardRow{}},
		{name: "a name with no row", scope: shared.ProjectScope{Names: []string{"Z"}}, want: []services.ComplianceScorecardRow{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := inScope(rows, tc.scope); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("inScope() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
