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
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
	mockdal "github.com/apache/incubator-devlake/mocks/core/dal"
	"github.com/stretchr/testify/mock"
)

func ownersWith(stored []string, err errors.Error) *DBOwners {
	db := &mockdal.Dal{}
	// the mock takes each clause as its own argument, or all in one slice; cover every arity the lookups use
	for clauses := 1; clauses <= 5; clauses++ {
		args := []interface{}{mock.Anything, mock.Anything}
		for i := 0; i < clauses; i++ {
			args = append(args, mock.Anything)
		}
		db.On("Pluck", args...).
			Run(func(args mock.Arguments) { *args.Get(1).(*[]string) = stored }).Return(err)
	}
	owners, _ := NewDBOwners(db)
	return owners
}

func TestDBOwnersProjectLookups(t *testing.T) {
	lookups := map[string]func(*DBOwners, uint64) (string, errors.Error){
		"blueprint": (*DBOwners).BlueprintProject,
		"pipeline":  (*DBOwners).PipelineProject,
		"task":      (*DBOwners).TaskProject,
	}
	for name, lookup := range lookups {
		t.Run(name+" found", func(t *testing.T) {
			if got, err := lookup(ownersWith([]string{"Mine"}, nil), 7); err != nil || got != "Mine" {
				t.Errorf("got %q, %v, want Mine", got, err)
			}
		})
		t.Run(name+" missing gives an empty name", func(t *testing.T) {
			if got, err := lookup(ownersWith(nil, nil), 7); err != nil || got != "" {
				t.Errorf("got %q, %v, want an empty name", got, err)
			}
		})
		t.Run(name+" database failure", func(t *testing.T) {
			if _, err := lookup(ownersWith(nil, errors.Default.New("db")), 7); err == nil {
				t.Error("error = nil, want the failure")
			}
		})
	}
}

func TestDBOwnersBlueprintConnections(t *testing.T) {
	db := &mockdal.Dal{}
	db.On("All", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		*args.Get(0).(*[]models.BlueprintConnection) = []models.BlueprintConnection{
			{PluginName: "webhook", ConnectionId: 1}, {PluginName: "jira", ConnectionId: 2},
		}
	}).Return(nil).Once()
	db.On("All", mock.Anything, mock.Anything).Return(errors.Default.New("db")).Once()
	owners, _ := NewDBOwners(db)

	got, err := owners.BlueprintConnections(7)

	if err != nil || len(got) != 2 || got[0] != (Connection{PluginName: "webhook", ConnectionId: 1}) || got[1] != (Connection{PluginName: "jira", ConnectionId: 2}) {
		t.Errorf("got %+v, %v, want the two connections", got, err)
	}
	if _, err := owners.BlueprintConnections(7); err == nil {
		t.Error("error = nil on a database failure")
	}
}

func TestDBOwnersBlueprintScopes(t *testing.T) {
	db := &mockdal.Dal{}
	db.On("All", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		*args.Get(0).(*[]models.BlueprintScope) = []models.BlueprintScope{{BlueprintId: 7, PluginName: "github", ConnectionId: 2, ScopeId: "s1"}}
	}).Return(nil).Once()
	db.On("All", mock.Anything, mock.Anything).Return(errors.Default.New("db")).Once()
	owners, _ := NewDBOwners(db)

	got, err := owners.BlueprintScopes(7)

	if want := (BlueprintScope{Connection: Connection{PluginName: "github", ConnectionId: 2}, ScopeId: "s1"}); err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("got %+v, %v, want only %+v", got, err, want)
	}
	if _, err := owners.BlueprintScopes(7); err == nil {
		t.Error("error = nil on a database failure")
	}
}

func TestDBOwnersBlueprintPlans(t *testing.T) {
	before := models.PipelinePlan{{{Plugin: "org"}}}
	notFound := errors.NotFound.New("no blueprint")
	cases := []struct {
		name    string
		findErr errors.Error
		want    *BlueprintPlans
		wantErr bool
	}{
		{name: "found", want: &BlueprintPlans{Mode: "NORMAL", BeforePlan: before}},
		{name: "missing", findErr: notFound},
		{name: "database failure", findErr: errors.Default.New("db"), wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := &mockdal.Dal{}
			db.On("First", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				bp := args.Get(0).(*models.Blueprint)
				bp.Mode, bp.BeforePlan = "NORMAL", before
			}).Return(tc.findErr)
			db.On("IsErrorNotFound", mock.Anything).Return(func(err error) bool { return err == notFound })
			owners, _ := NewDBOwners(db)

			got, err := owners.BlueprintPlans(7)

			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, want error %v", err, tc.wantErr)
			}
			if tc.want == nil && got != nil {
				t.Errorf("got %+v, want nil", got)
			}
			if tc.want != nil && (got == nil || got.Mode != tc.want.Mode || len(got.BeforePlan) != 1) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
