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
	"context"
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	coremodels "github.com/apache/incubator-devlake/core/models"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/helpers/e2ehelper"
	"github.com/apache/incubator-devlake/plugins/insights/impl"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type world struct {
	t      *testing.T
	tester *e2ehelper.DataFlowTester
	db     *gorm.DB
}

func newWorld(t *testing.T) *world {
	tester := e2ehelper.NewDataFlowTester(t, "insights", impl.Insights{})
	t.Cleanup(func() { closePool(tester.Db) })
	tester.FlushTabler(&coremodels.Project{})
	tester.FlushTabler(&coremodels.UserProjectMapping{})
	return &world{t: t, tester: tester}
}

func (w *world) seedProjectsAndMappings() {
	for _, name := range []string{"Alpha", "Beta", "Gamma"} {
		require.NoError(w.t, w.tester.Dal.Create(&coremodels.Project{BaseProject: coremodels.BaseProject{Name: name}}))
	}
	for _, m := range []coremodels.UserProjectMapping{
		{UserLogin: "dev@example.test", ProjectName: "Alpha"},
		{UserLogin: "dev@example.test", ProjectName: "Beta"},
		{UserLogin: "Mixed.Case@Example.test", ProjectName: "Gamma"},
		{UserLogin: "dev@example.test", ProjectName: "Deleted"},
	} {
		mapping := m
		require.NoError(w.t, w.tester.Dal.Create(&mapping))
	}
}

func TestMappingScopeAllowed(t *testing.T) {
	w := newWorld(t)
	w.seedProjectsAndMappings()
	var db dal.Dal = w.tester.Dal
	cases := []struct {
		name   string
		caller service.Caller
		want   []string
	}{
		{"mapped projects without the deleted one", service.Caller{User: &common.User{Email: "dev@example.test"}}, []string{"Alpha", "Beta"}},
		{"email case is ignored", service.Caller{User: &common.User{Email: "DEV@Example.Test"}}, []string{"Alpha", "Beta"}},
		{"stored login case is ignored", service.Caller{User: &common.User{Email: "mixed.case@example.test"}}, []string{"Gamma"}},
		{"unmapped user sees nothing", service.Caller{User: &common.User{Email: "nobody@example.test"}}, []string{}},
		{"nil user sees nothing", service.Caller{}, []string{}},
		{"blank email sees nothing", service.Caller{User: &common.User{Email: "  "}}, []string{}},
		{"admin without mappings sees every project", service.Caller{User: &common.User{Email: "nobody@example.test"}, Admin: true}, []string{"Alpha", "Beta", "Gamma"}},
		{"admin without a user sees every project", service.Caller{Admin: true}, []string{"Alpha", "Beta", "Gamma"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := service.NewMappingScope(db).Allowed(context.Background(), tc.caller)
			require.NoError(t, err)
			require.NotNil(t, got)
			require.Equal(t, tc.want, got)
		})
	}
}
