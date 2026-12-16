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
	"context"
	"testing"

	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/stretchr/testify/require"
)

func TestResolveProjects(t *testing.T) {
	cases := []struct {
		name     string
		allowed  []string
		selected []string
		want     []string
	}{
		{"none selected returns all allowed", []string{"Alpha", "Beta"}, nil, []string{"Alpha", "Beta"}},
		{"name outside allowed is dropped", []string{"Alpha", "Beta"}, []string{"Alpha", "Zeta"}, []string{"Alpha"}},
		{"duplicates collapse", []string{"Alpha", "Beta"}, []string{"Beta", "Beta", "Beta"}, []string{"Beta"}},
		{"result follows allowed order", []string{"Alpha", "Beta", "Gamma"}, []string{"Gamma", "Alpha"}, []string{"Alpha", "Gamma"}},
		{"empty allowed gives empty", []string{}, []string{"Alpha"}, []string{}},
		{"empty allowed and none selected gives empty", []string{}, nil, []string{}},
		{"match is exact", []string{"Alpha"}, []string{"alpha"}, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveProjects(tc.allowed, tc.selected)
			require.NotNil(t, got)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestResolveProjectsReturnsCopy(t *testing.T) {
	allowed := []string{"Alpha", "Beta"}
	got := resolveProjects(allowed, nil)
	got[0] = "changed"
	require.Equal(t, []string{"Alpha", "Beta"}, allowed)
}

func TestMappingScopeWithoutIdentity(t *testing.T) {
	cases := []struct {
		name string
		user *common.User
	}{
		{"nil user", nil},
		{"blank email", &common.User{Email: "   "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scope := NewMappingScope(nil)
			got, err := scope.Allowed(context.Background(), Caller{User: tc.user})
			require.NoError(t, err)
			require.NotNil(t, got)
			require.Empty(t, got)
		})
	}
}
