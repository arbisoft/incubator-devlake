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
	"testing"
	"time"

	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/stretchr/testify/require"
)

type stubRow struct {
	N int64 `gorm:"column:n"`
}

func validSpec() Spec {
	return Spec{ID: "test.valid", SQL: "SELECT 1 AS n WHERE 1 IN @projects", MaxRows: 5}
}

func rangeMutate(fn func(s *Spec)) Spec {
	s := rangeSpec()
	s.Params = append([]Param{}, s.Params...)
	fn(&s)
	return s
}

func TestNewRegistryRejects(t *testing.T) {
	mutate := func(fn func(s *Spec)) Spec {
		s := validSpec()
		fn(&s)
		return s
	}
	cases := []struct {
		name  string
		specs []Spec
	}{
		{"update statement", []Spec{mutate(func(s *Spec) { s.SQL = "UPDATE projects SET name = @projects" })}},
		{"semicolon", []Spec{mutate(func(s *Spec) { s.SQL = "SELECT 1 WHERE 1 IN @projects;" })}},
		{"question mark", []Spec{mutate(func(s *Spec) { s.SQL = "SELECT 1 WHERE 1 IN @projects AND 'a' REGEXP 'https?://'" })}},
		{"optimizer hint", []Spec{mutate(func(s *Spec) { s.SQL = "SELECT /*+ MAX_EXECUTION_TIME(100000) */ 1 WHERE 1 IN @projects" })}},
		{"no projects param", []Spec{mutate(func(s *Spec) { s.SQL = "SELECT 1" })}},
		{"undeclared param", []Spec{mutate(func(s *Spec) { s.SQL = "SELECT 1 WHERE 1 IN @projects AND 2 = @other" })}},
		{"declared param unused", []Spec{mutate(func(s *Spec) { s.Params = []Param{TimeParam("from")} })}},
		{"duplicate id", []Spec{validSpec(), validSpec()}},
		{"param named query", []Spec{mutate(func(s *Spec) {
			s.SQL = "SELECT 1 AS n WHERE 1 IN @projects AND 'x' = @query"
			s.Params = []Param{EnumParam("query", "x")}
		})}},
		{"zero max rows", []Spec{mutate(func(s *Spec) { s.MaxRows = 0 })}},
		{"param named projects", []Spec{mutate(func(s *Spec) { s.Params = []Param{TimeParam("projects")} })}},
		{"tab after projects", []Spec{mutate(func(s *Spec) { s.SQL = "SELECT 1 WHERE 1 IN @projects\tAND 1 = 1" })}},
		{"minus after parameter", []Spec{mutate(func(s *Spec) {
			s.SQL = "SELECT 1 WHERE 1 IN @projects AND NOW() > @to-INTERVAL 1 DAY"
			s.Params = []Param{TimeParam("to")}
		})}},
		{"plus after parameter", []Spec{mutate(func(s *Spec) {
			s.SQL = "SELECT 1 WHERE 1 IN @projects AND col=@from+0"
			s.Params = []Param{TimeParam("from")}
		})}},
		{"empty id", []Spec{mutate(func(s *Spec) { s.ID = "" })}},
		{"negative timeout", []Spec{mutate(func(s *Spec) { s.Timeout = -1 })}},
		{"timeout below one second", []Spec{mutate(func(s *Spec) { s.Timeout = 500 * time.Millisecond })}},
		{"range names an undeclared param", []Spec{rangeMutate(func(s *Spec) { s.Range.From = "nope" })}},
		{"range names a non-time param", []Spec{rangeMutate(func(s *Spec) { s.Range.To = "bucket" })}},
		{"range bucket is not an enum", []Spec{rangeMutate(func(s *Spec) { s.Range.Bucket = "from" })}},
		{"range bucket allows other values", []Spec{rangeMutate(func(s *Spec) {
			s.Params[2] = EnumParam("bucket", "week", "day")
		})}},
		{"range without a max span", []Spec{rangeMutate(func(s *Spec) { s.Range.MaxSpan = 0 })}},
		{"negative ttl", []Spec{mutate(func(s *Spec) { s.CacheTTL = -1 })}},
		{"enum without values", []Spec{mutate(func(s *Spec) {
			s.SQL = "SELECT 1 WHERE 1 IN @projects AND @e = 1"
			s.Params = []Param{EnumParam("e")}
		})}},
		{"int with inverted bounds", []Spec{mutate(func(s *Spec) {
			s.SQL = "SELECT 1 WHERE 1 IN @projects AND @n = 1"
			s.Params = []Param{IntParam("n", 5, 1)}
		})}},
		{"param named now", []Spec{mutate(func(s *Spec) {
			s.SQL = "SELECT 1 WHERE 1 IN @projects AND @now IS NOT NULL"
			s.Params = []Param{TimeParam("now")}
		})}},
		{"param named prod_pattern", []Spec{mutate(func(s *Spec) {
			s.SQL = "SELECT 1 WHERE 1 IN @projects AND 'x' REGEXP @prod_pattern"
			s.Params = []Param{EnumParam("prod_pattern", "x")}
		})}},
		{"param named utc_offset_s", []Spec{mutate(func(s *Spec) {
			s.SQL = "SELECT 1 WHERE 1 IN @projects AND 0 < @utc_offset_s"
			s.Params = []Param{IntParam("utc_offset_s", 0, 5)}
		})}},
		{"range bucket names an undeclared param", []Spec{rangeMutate(func(s *Spec) { s.Range.Bucket = "nope" })}},
		{"duplicate param names", []Spec{mutate(func(s *Spec) {
			s.SQL = "SELECT 1 WHERE 1 IN @projects AND @n = 1"
			s.Params = []Param{IntParam("n", 1, 5), IntParam("n", 1, 5)}
		})}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runners := make([]Runner, 0, len(tc.specs))
			for _, spec := range tc.specs {
				runners = append(runners, DefineQuery[stubRow](spec))
			}
			registry, err := NewRegistry(runners...)
			require.Error(t, err)
			require.Nil(t, registry)
		})
	}
}

func TestNewRegistryAccepts(t *testing.T) {
	spec := validSpec()
	spec.SQL = "\n  with x AS (SELECT 1 AS n) SELECT n FROM x WHERE n IN @projects"
	registry, err := NewRegistry(DefineQuery[stubRow](spec))
	require.NoError(t, err)
	runner, ok := registry.Get("test.valid")
	require.True(t, ok)
	require.Equal(t, models.QueryID("test.valid"), runner.Spec().ID)
}

func TestNewRegistryAcceptsServerParams(t *testing.T) {
	spec := validSpec()
	spec.SQL = "SELECT 1 AS n WHERE 1 IN @projects AND NOW() < @now AND 'x' REGEXP @prod_pattern AND 0 < @utc_offset_s"
	_, err := NewRegistry(DefineQuery[stubRow](spec))
	require.NoError(t, err)
}

func TestNewRegistryAcceptsRangeWithoutBucket(t *testing.T) {
	spec := noBucketSpec()
	_, err := NewRegistry(DefineQuery[stubRow](spec))
	require.NoError(t, err)
}

func TestCheckRelated(t *testing.T) {
	build := func(related ...models.MetricKey) *Registry {
		spec := validSpec()
		spec.Related = related
		registry, err := NewRegistry(DefineQuery[stubRow](spec))
		require.NoError(t, err)
		return registry
	}
	known := []models.MetricKey{models.MetricLeadTimeHP50, models.MetricReworkRate}
	require.NoError(t, build(models.MetricLeadTimeHP50).CheckRelated(known))
	require.NoError(t, build().CheckRelated(known))
	err := build(models.MetricLeadTimeHP50, "nope").CheckRelated(known)
	require.Error(t, err)
	require.Contains(t, err.Error(), "test.valid")
	require.Contains(t, err.Error(), "nope")
}

func TestNewRegistryAcceptsRange(t *testing.T) {
	_, err := NewRegistry(DefineQuery[stubRow](rangeSpec()))
	require.NoError(t, err)
}

func TestNewRegistryAcceptsTimeouts(t *testing.T) {
	for _, timeout := range []time.Duration{0, time.Second} {
		spec := validSpec()
		spec.Timeout = timeout
		_, err := NewRegistry(DefineQuery[stubRow](spec))
		require.NoError(t, err, timeout.String())
	}
}

func TestNewRegistryAcceptsTerminators(t *testing.T) {
	cases := []struct {
		name string
		sql  string
		args []Param
	}{
		{"parameter at the very end", "SELECT 1 WHERE 1 IN @projects AND 2 = @n", []Param{IntParam("n", 1, 5)}},
		{"parameter before a closing bracket", "SELECT 1 WHERE (1 IN @projects)", nil},
		{"parameter before a line break", "SELECT 1 WHERE 1 IN @projects\nAND 1 = 1", nil},
		{"parameter before a comma", "SELECT @n, 1 WHERE 1 IN @projects", []Param{IntParam("n", 1, 5)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := validSpec()
			spec.SQL, spec.Params = tc.sql, tc.args
			_, err := NewRegistry(DefineQuery[stubRow](spec))
			require.NoError(t, err)
		})
	}
}

func TestResultMeta(t *testing.T) {
	result := Result[stubRow]{Rows: []stubRow{{N: 1}}}
	changed := result.WithMeta(models.Meta{Cached: true, TookMs: 7})
	require.Equal(t, models.Meta{}, result.ResultMeta())
	require.Equal(t, models.Meta{Cached: true, TookMs: 7}, changed.ResultMeta())
	require.Equal(t, result.Rows, changed.(Result[stubRow]).Rows)
}

func TestValidateSQLOptionalNames(t *testing.T) {
	cases := []struct {
		name     string
		sql      string
		optional []string
		wantOK   bool
	}{
		{"optional name used", "SELECT 1 WHERE 1 IN @projects AND NOW() < @to", []string{"from", "to"}, true},
		{"optional name unused", "SELECT 1 WHERE 1 IN @projects", []string{"from", "to"}, true},
		{"both optional names used", "SELECT 1 WHERE 1 IN @projects AND @from < @to", []string{"from", "to"}, true},
		{"undeclared non-optional name", "SELECT 1 WHERE 1 IN @projects AND 2 = @other", []string{"from", "to"}, false},
		{"optional list empty", "SELECT 1 WHERE 1 IN @projects AND NOW() < @to", nil, false},
		{"projects still required", "SELECT 1 WHERE NOW() < @to", []string{"to"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason := validateSQL(tc.sql, nil, tc.optional)
			if tc.wantOK {
				require.Empty(t, reason)
			} else {
				require.NotEmpty(t, reason)
			}
		})
	}
}

func TestPresentWindowRegistry(t *testing.T) {
	present := func(sqlText string, mutate func(s *Spec)) Spec {
		spec := validSpec()
		spec.SQL = sqlText
		spec.PresentWindow = 90 * 24 * time.Hour
		if mutate != nil {
			mutate(&spec)
		}
		return spec
	}
	const usesWindow = "SELECT 1 AS n WHERE 1 IN @projects AND NOW() >= @from AND NOW() < @to"
	t.Run("sql may use from and to without declaring them", func(t *testing.T) {
		_, err := NewRegistry(DefineQuery[stubRow](present(usesWindow, nil)))
		require.NoError(t, err)
	})
	t.Run("sql may leave them unused", func(t *testing.T) {
		_, err := NewRegistry(DefineQuery[stubRow](present("SELECT 1 AS n WHERE 1 IN @projects", nil)))
		require.NoError(t, err)
	})
	t.Run("without a present window from is undeclared", func(t *testing.T) {
		spec := present(usesWindow, func(s *Spec) { s.PresentWindow = 0 })
		_, err := NewRegistry(DefineQuery[stubRow](spec))
		require.Error(t, err)
		require.Contains(t, err.Error(), "undeclared parameter")
	})
	t.Run("declaring from or to is rejected", func(t *testing.T) {
		for _, name := range []string{"from", "to"} {
			spec := present(usesWindow, func(s *Spec) { s.Params = []Param{TimeParam(name)} })
			_, err := NewRegistry(DefineQuery[stubRow](spec))
			require.Error(t, err, name)
			require.Contains(t, err.Error(), "reserved", name)
		}
	})
	t.Run("a present window with a range is rejected", func(t *testing.T) {
		spec := rangeMutate(func(s *Spec) { s.PresentWindow = time.Hour })
		_, err := NewRegistry(DefineQuery[stubRow](spec))
		require.Error(t, err)
		require.Contains(t, err.Error(), "range")
	})
	t.Run("a negative present window is rejected", func(t *testing.T) {
		_, err := NewRegistry(DefineQuery[stubRow](present(usesWindow, func(s *Spec) { s.PresentWindow = -time.Hour })))
		require.Error(t, err)
	})
}
