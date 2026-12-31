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
			_, err := Bind(bindSpec(), tc.params, []string{"Alpha"}, ServerValues{})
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
		a, err := Bind(bindSpec(), validParams(), []string{"Alpha"}, ServerValues{})
		require.NoError(t, err)
		b, err := Bind(bindSpec(), withParam("from", "2026-11-02T00:00:00Z"), []string{"Alpha"}, ServerValues{})
		require.NoError(t, err)
		want := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
		require.Equal(t, want, namedValue(t, a, "from"))
		require.Equal(t, want, namedValue(t, b, "from"))
	})
	t.Run("offset time converts to UTC", func(t *testing.T) {
		a, err := Bind(bindSpec(), withParam("from", "2026-11-02T02:00:00+02:00"), nil, ServerValues{})
		require.NoError(t, err)
		got, ok := namedValue(t, a, "from").(time.Time)
		require.True(t, ok)
		require.Equal(t, time.UTC, got.Location())
		require.True(t, got.Equal(time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)))
	})
	t.Run("enum, int and projects bind with their types", func(t *testing.T) {
		a, err := Bind(bindSpec(), validParams(), []string{"Alpha", "Beta"}, ServerValues{})
		require.NoError(t, err)
		require.Equal(t, "week", namedValue(t, a, "bucket"))
		require.Equal(t, int64(5), namedValue(t, a, "limit"))
		require.Equal(t, []string{"Alpha", "Beta"}, namedValue(t, a, "projects"))
	})
}

func TestBindKey(t *testing.T) {
	key := func(params map[string]string, projects []string) string {
		args, err := Bind(bindSpec(), params, projects, ServerValues{})
		require.NoError(t, err)
		return args.Key()
	}
	base := key(validParams(), []string{"Alpha", "Beta"})
	require.Equal(t, base, key(validParams(), []string{"Beta", "Alpha"}))
	require.Equal(t, base, key(withParam("from", "2026-11-02T00:00:00Z"), []string{"Alpha", "Beta"}))
	require.NotEqual(t, base, key(withParam("bucket", "month"), []string{"Alpha", "Beta"}))
	require.NotEqual(t, base, key(validParams(), []string{"Alpha"}))
}

func rangeSpec() Spec {
	return Spec{
		ID:      testQueryID,
		SQL:     "SELECT 1 WHERE x IN @projects AND a >= @from AND a < @to AND b = @bucket",
		Params:  []Param{TimeParam("from"), TimeParam("to"), EnumParam("bucket", "week", "month")},
		MaxRows: 10,
		Range:   &RangeRule{From: "from", To: "to", Bucket: "bucket", MaxSpan: 366 * 24 * time.Hour},
	}
}

func rangeParams(from, to, bucket string) map[string]string {
	return map[string]string{"from": from, "to": to, "bucket": bucket}
}

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func TestBindRange(t *testing.T) {
	cases := []struct {
		name     string
		params   map[string]string
		wantFrom time.Time
		wantTo   time.Time
		badInput bool
	}{
		{"week from snaps and to stays", rangeParams("2026-11-04", "2026-11-11", "week"), day(2026, 11, 2), day(2026, 11, 11), false},
		{"week to already on a Monday stays", rangeParams("2026-11-04", "2026-11-16", "week"), day(2026, 11, 2), day(2026, 11, 16), false},
		{"month from snaps and to stays", rangeParams("2026-11-15", "2026-12-15", "month"), day(2026, 11, 1), day(2026, 12, 15), false},
		{"month to already on the 1st stays", rangeParams("2026-11-15", "2026-12-01", "month"), day(2026, 11, 1), day(2026, 12, 1), false},
		{"span of 366 days is accepted", rangeParams("2026-01-01", "2027-01-02", "week"), day(2025, 12, 29), day(2027, 1, 2), false},
		{"from equal to to", rangeParams("2026-11-02", "2026-11-02", "week"), time.Time{}, time.Time{}, true},
		{"from after to", rangeParams("2026-11-09", "2026-11-02", "week"), time.Time{}, time.Time{}, true},
		{"span of 367 days", rangeParams("2026-01-01", "2027-01-03", "week"), time.Time{}, time.Time{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args, err := Bind(rangeSpec(), tc.params, []string{"Alpha"}, ServerValues{})
			if tc.badInput {
				require.Error(t, err)
				require.Equal(t, 400, err.GetType().GetHttpCode())
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantFrom, namedValue(t, args, "from"))
			require.Equal(t, tc.wantTo, namedValue(t, args, "to"))
		})
	}

	t.Run("different to values in one week have different keys", func(t *testing.T) {
		a, err := Bind(rangeSpec(), rangeParams("2026-11-02", "2026-11-11", "week"), []string{"Alpha"}, ServerValues{})
		require.NoError(t, err)
		b, err := Bind(rangeSpec(), rangeParams("2026-11-02", "2026-11-13", "week"), []string{"Alpha"}, ServerValues{})
		require.NoError(t, err)
		require.NotEqual(t, a.Key(), b.Key())
	})
}

func noBucketSpec() Spec {
	return Spec{
		ID:      testQueryID,
		SQL:     "SELECT 1 WHERE x IN @projects AND a >= @from AND a < @to",
		Params:  []Param{TimeParam("from"), TimeParam("to")},
		MaxRows: 10,
		Range:   &RangeRule{From: "from", To: "to", MaxSpan: 366 * 24 * time.Hour},
	}
}

func TestBindRangeWithoutBucket(t *testing.T) {
	params := func(from, to string) map[string]string { return map[string]string{"from": from, "to": to} }
	t.Run("from and to stay unsnapped", func(t *testing.T) {
		args, err := Bind(noBucketSpec(), params("2026-11-04", "2026-11-11"), []string{"Alpha"}, ServerValues{})
		require.NoError(t, err)
		require.Equal(t, day(2026, 11, 4), namedValue(t, args, "from"))
		require.Equal(t, day(2026, 11, 11), namedValue(t, args, "to"))
	})
	t.Run("from not before to is rejected", func(t *testing.T) {
		_, err := Bind(noBucketSpec(), params("2026-11-11", "2026-11-11"), []string{"Alpha"}, ServerValues{})
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
	})
	t.Run("span over the maximum is rejected", func(t *testing.T) {
		_, err := Bind(noBucketSpec(), params("2026-01-01", "2027-01-03"), []string{"Alpha"}, ServerValues{})
		require.Error(t, err)
		require.Equal(t, 400, err.GetType().GetHttpCode())
	})
}

func serverSpec(sqlText string) Spec {
	return Spec{ID: testQueryID, SQL: sqlText, MaxRows: 10}
}

func TestBindServerValues(t *testing.T) {
	now := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	settings := ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod", "live"}}
	nowSQL := "SELECT 1 WHERE x IN @projects AND y < @now"
	settingsSQL := "SELECT 1 WHERE x IN @projects AND z REGEXP @prod_pattern AND 0 < @utc_offset_s"

	t.Run("now is bound and keyed", func(t *testing.T) {
		a, err := Bind(serverSpec(nowSQL), nil, []string{"Alpha"}, ServerValues{Now: now})
		require.NoError(t, err)
		require.Equal(t, now, namedValue(t, a, "now"))
		b, err := Bind(serverSpec(nowSQL), nil, []string{"Alpha"}, ServerValues{Now: now.Add(15 * time.Minute)})
		require.NoError(t, err)
		require.NotEqual(t, a.Key(), b.Key())
	})
	t.Run("now is not bound when the sql does not use it", func(t *testing.T) {
		a, err := Bind(serverSpec("SELECT 1 WHERE x IN @projects"), nil, []string{"Alpha"}, ServerValues{Now: now})
		require.NoError(t, err)
		b, err := Bind(serverSpec("SELECT 1 WHERE x IN @projects"), nil, []string{"Alpha"}, ServerValues{Now: now.Add(time.Hour)})
		require.NoError(t, err)
		require.Equal(t, a.Key(), b.Key())
		require.Len(t, a.Named(), 1)
	})
	t.Run("settings bind the pattern and offset", func(t *testing.T) {
		args, err := Bind(serverSpec(settingsSQL), nil, []string{"Alpha"}, ServerValues{Now: now, Project: "Alpha", Settings: &settings})
		require.NoError(t, err)
		require.Equal(t, ProductionPattern([]string{"prod", "live"}), namedValue(t, args, "prod_pattern"))
		require.Equal(t, 0, namedValue(t, args, "utc_offset_s"))
	})
	t.Run("a changed setting changes the key", func(t *testing.T) {
		other := ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod"}}
		a, err := Bind(serverSpec(settingsSQL), nil, []string{"Alpha"}, ServerValues{Now: now, Project: "Alpha", Settings: &settings})
		require.NoError(t, err)
		b, err := Bind(serverSpec(settingsSQL), nil, []string{"Alpha"}, ServerValues{Now: now, Project: "Alpha", Settings: &other})
		require.NoError(t, err)
		require.NotEqual(t, a.Key(), b.Key())
	})
	t.Run("missing settings with a project is an error", func(t *testing.T) {
		_, err := Bind(serverSpec(settingsSQL), nil, []string{"Alpha"}, ServerValues{Now: now})
		require.Error(t, err)
		require.Contains(t, err.Error(), "query needs project settings")
	})
	t.Run("missing settings without projects binds nothing", func(t *testing.T) {
		args, err := Bind(serverSpec(settingsSQL), nil, nil, ServerValues{Now: now})
		require.NoError(t, err)
		require.Len(t, args.Named(), 1)
	})
}

func TestBindPresentWindow(t *testing.T) {
	now := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	spec := serverSpec("SELECT 1 WHERE x IN @projects AND y >= @from AND y < @to")
	spec.PresentWindow = 90 * 24 * time.Hour

	t.Run("binds the window ending now", func(t *testing.T) {
		args, err := Bind(spec, nil, []string{"Alpha"}, ServerValues{Now: now})
		require.NoError(t, err)
		require.Equal(t, now, namedValue(t, args, "to"))
		require.Equal(t, now.AddDate(0, 0, -90), namedValue(t, args, "from"))
	})
	t.Run("the window is UTC", func(t *testing.T) {
		zone := time.FixedZone("x", 5*3600)
		args, err := Bind(spec, nil, []string{"Alpha"}, ServerValues{Now: now.In(zone)})
		require.NoError(t, err)
		require.Equal(t, time.UTC, namedValue(t, args, "to").(time.Time).Location())
	})
	t.Run("now is part of the key even when the sql does not use it", func(t *testing.T) {
		a, err := Bind(spec, nil, []string{"Alpha"}, ServerValues{Now: now})
		require.NoError(t, err)
		b, err := Bind(spec, nil, []string{"Alpha"}, ServerValues{Now: now.Add(15 * time.Minute)})
		require.NoError(t, err)
		require.NotEqual(t, a.Key(), b.Key())
	})
	t.Run("a query without a present window is unchanged", func(t *testing.T) {
		plain := serverSpec("SELECT 1 WHERE x IN @projects")
		a, err := Bind(plain, nil, []string{"Alpha"}, ServerValues{Now: now})
		require.NoError(t, err)
		b, err := Bind(plain, nil, []string{"Alpha"}, ServerValues{Now: now.Add(time.Hour)})
		require.NoError(t, err)
		require.Equal(t, a.Key(), b.Key())
	})
}
