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
	"database/sql"
	"testing"
	"time"

	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
)

const testQueryID models.QueryID = "test.query"

func bindSpec() Spec {
	return Spec{
		ID:      testQueryID,
		SQL:     "SELECT 1 WHERE x IN @projects AND a >= @from AND b = @bucket AND c < @limit",
		Params:  []Param{TimeParam("from"), EnumParam("bucket", "week", "month"), IntParam("limit", 1, 100)},
		MaxRows: 10,
	}
}

func validParams() map[string]string {
	return map[string]string{"from": "2026-11-02", "bucket": "week", "limit": "5"}
}

func withParam(name, value string) map[string]string {
	params := validParams()
	params[name] = value
	return params
}

func TestBind(t *testing.T) {
	cases := []struct {
		name    string
		params  map[string]string
		mention string
	}{
		{"unknown param", withParam("extra", "1"), "extra"},
		{"missing param", map[string]string{"from": "2026-11-02", "bucket": "week"}, "limit"},
		{"empty value", withParam("bucket", ""), "bucket"},
		{"bad date", withParam("from", "02/11/2026"), "from"},
		{"enum outside the list", withParam("bucket", "day"), "bucket"},
		{"non-number int", withParam("limit", "many"), "limit"},
		{"int out of range", withParam("limit", "101"), "limit"},
		{"int below range", withParam("limit", "0"), "limit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Bind(bindSpec(), tc.params, []string{"Alpha"})
			require.Error(t, err)
			require.Equal(t, 400, err.GetType().GetHttpCode())
			require.Contains(t, err.Error(), tc.mention)
		})
	}
}

func namedValue(t *testing.T, args BoundArgs, name string) interface{} {
	for _, raw := range args.Named() {
		arg, ok := raw.(sql.NamedArg)
		require.True(t, ok)
		if arg.Name == name {
			return arg.Value
		}
	}
	require.Failf(t, "missing named arg", "%s", name)
	return nil
}

func TestBindValues(t *testing.T) {
	t.Run("date and RFC3339 bind to the same UTC time", func(t *testing.T) {
		a, err := Bind(bindSpec(), validParams(), []string{"Alpha"})
		require.NoError(t, err)
		b, err := Bind(bindSpec(), withParam("from", "2026-11-02T00:00:00Z"), []string{"Alpha"})
		require.NoError(t, err)
		want := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
		require.Equal(t, want, namedValue(t, a, "from"))
		require.Equal(t, want, namedValue(t, b, "from"))
	})
	t.Run("offset time converts to UTC", func(t *testing.T) {
		a, err := Bind(bindSpec(), withParam("from", "2026-11-02T02:00:00+02:00"), nil)
		require.NoError(t, err)
		got, ok := namedValue(t, a, "from").(time.Time)
		require.True(t, ok)
		require.Equal(t, time.UTC, got.Location())
		require.True(t, got.Equal(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)))
	})
	t.Run("enum, int and projects bind with their types", func(t *testing.T) {
		a, err := Bind(bindSpec(), validParams(), []string{"Alpha", "Beta"})
		require.NoError(t, err)
		require.Equal(t, "week", namedValue(t, a, "bucket"))
		require.Equal(t, int64(5), namedValue(t, a, "limit"))
		require.Equal(t, []string{"Alpha", "Beta"}, namedValue(t, a, "projects"))
	})
}

func TestBindKey(t *testing.T) {
	key := func(params map[string]string, projects []string) string {
		args, err := Bind(bindSpec(), params, projects)
		require.NoError(t, err)
		return args.Key()
	}
	base := key(validParams(), []string{"Alpha", "Beta"})
	require.Equal(t, base, key(validParams(), []string{"Beta", "Alpha"}))
	require.Equal(t, base, key(withParam("from", "2026-11-02T00:00:00Z"), []string{"Alpha", "Beta"}))
	require.NotEqual(t, base, key(withParam("bucket", "month"), []string{"Alpha", "Beta"}))
	require.NotEqual(t, base, key(validParams(), []string{"Alpha"}))
}
