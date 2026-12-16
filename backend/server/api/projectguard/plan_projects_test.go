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

package projectguard

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
)

func taskPlan(pluginName string, options map[string]interface{}) models.PipelinePlan {
	return models.PipelinePlan{{{Plugin: pluginName, Options: options}}}
}

func TestPlanProjects(t *testing.T) {
	github5 := taskPlan("github", map[string]interface{}{"connectionId": float64(5)})
	advanced := func(project string, plan models.PipelinePlan) models.Blueprint {
		return models.Blueprint{ProjectName: project, Mode: models.BLUEPRINT_MODE_ADVANCED, Plan: plan}
	}
	cases := []struct {
		name       string
		blueprints []models.Blueprint
		failure    errors.Error
		want       []string
	}{
		{name: "an ADVANCED plan", blueprints: []models.Blueprint{advanced("A", github5)}, want: []string{"A"}},
		{name: "a NORMAL blueprint's plan is ignored", blueprints: []models.Blueprint{{ProjectName: "A", Mode: models.BLUEPRINT_MODE_NORMAL, Plan: github5}}},
		{name: "a before plan", blueprints: []models.Blueprint{{ProjectName: "A", Mode: models.BLUEPRINT_MODE_NORMAL, BeforePlan: github5}}, want: []string{"A"}},
		{name: "an after plan", blueprints: []models.Blueprint{{ProjectName: "A", Mode: models.BLUEPRINT_MODE_NORMAL, AfterPlan: github5}}, want: []string{"A"}},
		{name: "the id as text", blueprints: []models.Blueprint{advanced("A", taskPlan("github", map[string]interface{}{"connectionId": "5"}))}, want: []string{"A"}},
		{name: "the id as text in hex", blueprints: []models.Blueprint{advanced("A", taskPlan("github", map[string]interface{}{"connectionId": "0x5"}))}, want: []string{"A"}},
		{name: "the key in another case", blueprints: []models.Blueprint{advanced("A", taskPlan("github", map[string]interface{}{"ConnectionID": float64(5)}))}, want: []string{"A"}},
		{name: "another id", blueprints: []models.Blueprint{advanced("A", taskPlan("github", map[string]interface{}{"connectionId": float64(6)}))}},
		{name: "another plugin with the same id", blueprints: []models.Blueprint{advanced("A", taskPlan("jira", map[string]interface{}{"connectionId": float64(5)}))}},
		{name: "github_graphql", blueprints: []models.Blueprint{advanced("A", taskPlan("github_graphql", map[string]interface{}{"connectionId": float64(5)}))}, want: []string{"A"}},
		{name: "gitextractor for github", blueprints: []models.Blueprint{advanced("A", taskPlan("gitextractor", map[string]interface{}{"pluginName": "github", "connectionId": float64(5)}))}, want: []string{"A"}},
		{name: "gitextractor for gitlab", blueprints: []models.Blueprint{advanced("A", taskPlan("gitextractor", map[string]interface{}{"pluginName": "gitlab", "connectionId": float64(5)}))}},
		{name: "no project", blueprints: []models.Blueprint{advanced("", github5)}, want: []string{""}},
		{name: "one project twice", blueprints: []models.Blueprint{advanced("A", github5), advanced("A", github5)}, want: []string{"A"}},
		{name: "nil plans, a nil stage and a nil task", blueprints: []models.Blueprint{advanced("A", nil), advanced("B", models.PipelinePlan{nil, {nil}})}},
		{name: "the database fails", failure: errors.Default.New("db")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := new(mockdal.Dal)
			db.On("All", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				*args.Get(0).(*[]models.Blueprint) = tc.blueprints
			}).Return(tc.failure)
			owners, err := NewDBOwners(db)
			if err != nil {
				t.Fatalf("NewDBOwners() error = %v", err)
			}

			got, err := owners.PlanProjects("github", 5)

			if (err != nil) != (tc.failure != nil) || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("PlanProjects() = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}
