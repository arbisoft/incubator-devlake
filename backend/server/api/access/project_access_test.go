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

package access

import (
	"reflect"
	"testing"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
	"github.com/stretchr/testify/mock"
)

// onCount mocks Count for the mock's two shapes: each clause as an argument, or all clauses in one slice.
func onCount(db *mockdal.Dal, count int64, err errors.Error) {
	db.On("Count", mock.Anything).Return(count, err)
	db.On("Count", mock.Anything, mock.Anything).Return(count, err)
}

// clausesOf returns the clauses a recorded Count call got, in either shape.
func clausesOf(call mock.Call) []dal.Clause {
	var clauses []dal.Clause
	for _, arg := range call.Arguments {
		switch typed := arg.(type) {
		case dal.Clause:
			clauses = append(clauses, typed)
		case []dal.Clause:
			clauses = append(clauses, typed...)
		}
	}
	return clauses
}

func TestNewProjectAccessRejectsNil(t *testing.T) {
	if _, err := NewProjectAccess(nil); err == nil {
		t.Error("NewProjectAccess(nil) error = nil, want an error")
	}
}

func TestCanAccessProject(t *testing.T) {
	cases := []struct {
		name      string
		principal *Principal
		project   string
		count     int64
		countErr  errors.Error
		want      bool
		wantQuery bool
		wantErr   bool
	}{
		{name: "no principal", project: "P"},
		{name: "an admin reaches any project, existing or not", principal: &Principal{Role: RoleCustomerAdmin}, project: "ghost", want: true},
		{name: "an editor with a mapping", principal: &Principal{Role: RoleEditor, Email: "a@x.com"}, project: "P", count: 1, want: true, wantQuery: true},
		{name: "a viewer with a mapping", principal: &Principal{Role: RoleViewer, Email: "a@x.com"}, project: "P", count: 1, want: true, wantQuery: true},
		{name: "no mapping or no such project", principal: &Principal{Role: RoleEditor, Email: "a@x.com"}, project: "P", wantQuery: true},
		{name: "a principal with no email", principal: &Principal{Role: RoleEditor}, project: "P"},
		{name: "an empty project name", principal: &Principal{Role: RoleEditor, Email: "a@x.com"}},
		{name: "a failed lookup refuses and reports", principal: &Principal{Role: RoleEditor, Email: "a@x.com"}, project: "P",
			countErr: errors.Default.New("db down"), wantQuery: true, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := &mockdal.Dal{}
			onCount(db, tc.count, tc.countErr)
			svc, _ := NewProjectAccess(db)

			got, err := svc.CanAccessProject(tc.principal, tc.project)

			if (err != nil) != tc.wantErr || got != tc.want {
				t.Errorf("CanAccessProject() = %v, %v, want %v (error %v)", got, err, tc.want, tc.wantErr)
			}
			if queried := len(db.Calls) > 0; queried != tc.wantQuery {
				t.Errorf("queried the database = %v, want %v", queried, tc.wantQuery)
			}
		})
	}
}

func TestCanAccessProjectMatchesTheEmailInLowerCase(t *testing.T) {
	db := &mockdal.Dal{}
	onCount(db, 1, nil)
	svc, _ := NewProjectAccess(db)

	svc.CanAccessProject(&Principal{Role: RoleEditor, Email: " Ali@Example.COM "}, "P")

	var where dal.DalClause
	for _, clause := range clausesOf(db.Calls[0]) {
		if clause.Type == dal.WhereClause {
			where = clause.Data.(dal.DalClause)
		}
	}
	if len(where.Params) == 0 || where.Params[0] != "ali@example.com" {
		t.Errorf("the query asked for %v, want the lower-case email", where.Params)
	}
}

func TestAllowedProjects(t *testing.T) {
	cases := []struct {
		name      string
		principal *Principal
		stored    []string
		pluckErr  errors.Error
		want      []string
		wantAll   bool
		wantQuery bool
		wantErr   bool
	}{
		{name: "no principal", want: []string{}},
		{name: "an admin sees all", principal: &Principal{Role: RoleCustomerAdmin}, wantAll: true},
		{name: "a viewer sees the mapped projects", principal: &Principal{Role: RoleViewer, Email: "a@x.com"}, stored: []string{"A", "B"}, want: []string{"A", "B"}, wantQuery: true},
		{name: "an editor with none", principal: &Principal{Role: RoleEditor, Email: "a@x.com"}, want: []string{}, wantQuery: true},
		{name: "no email sees nothing", principal: &Principal{Role: RoleEditor}, want: []string{}},
		{name: "a failed lookup", principal: &Principal{Role: RoleEditor, Email: "a@x.com"}, pluckErr: errors.Default.New("db down"), wantQuery: true, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := &mockdal.Dal{}
			for clauses := 1; clauses <= 3; clauses++ { // each clause is its own argument, or all share one slice
				args := []interface{}{"project_name", mock.Anything}
				for i := 0; i < clauses; i++ {
					args = append(args, mock.Anything)
				}
				db.On("Pluck", args...).
					Run(func(args mock.Arguments) { *args.Get(1).(*[]string) = append([]string{}, tc.stored...) }).Return(tc.pluckErr)
			}
			svc, _ := NewProjectAccess(db)

			names, all, err := svc.AllowedProjects(tc.principal)

			if (err != nil) != tc.wantErr || all != tc.wantAll || (!tc.wantErr && !tc.wantAll && !reflect.DeepEqual(names, tc.want)) {
				t.Errorf("AllowedProjects() = %q, %v, %v, want %q, %v (error %v)", names, all, err, tc.want, tc.wantAll, tc.wantErr)
			}
			if queried := len(db.Calls) > 0; queried != tc.wantQuery {
				t.Errorf("queried the database = %v, want %v", queried, tc.wantQuery)
			}
		})
	}
}
