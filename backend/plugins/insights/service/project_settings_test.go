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
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestValidateProjectSettings(t *testing.T) {
	cases := []struct {
		name    string
		in      ProjectSettings
		want    ProjectSettings
		wantErr string
	}{
		{"good zone", ProjectSettings{Timezone: " Europe/Paris ", ProductionEnvironments: []string{"prod"}}, ProjectSettings{Timezone: "Europe/Paris", ProductionEnvironments: []string{"prod"}}, ""},
		{"empty zone", ProjectSettings{Timezone: "  ", ProductionEnvironments: []string{"prod"}}, ProjectSettings{}, "timezone"},
		{"local zone", ProjectSettings{Timezone: "Local", ProductionEnvironments: []string{"prod"}}, ProjectSettings{}, "timezone"},
		{"unknown zone", ProjectSettings{Timezone: "Mars/Base", ProductionEnvironments: []string{"prod"}}, ProjectSettings{}, "timezone"},
		{"no patterns", ProjectSettings{Timezone: "UTC"}, ProjectSettings{}, "productionEnvironments"},
		{"21 patterns", ProjectSettings{Timezone: "UTC", ProductionEnvironments: manyEnvs(21)}, ProjectSettings{}, "productionEnvironments"},
		{"20 patterns", ProjectSettings{Timezone: "UTC", ProductionEnvironments: manyEnvs(20)}, ProjectSettings{Timezone: "UTC", ProductionEnvironments: manyEnvs(20)}, ""},
		{"65 character pattern", ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{strings.Repeat("a", 65)}}, ProjectSettings{}, "productionEnvironments"},
		{"64 character pattern", ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{strings.Repeat("a", 64)}}, ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{strings.Repeat("a", 64)}}, ""},
		{"empty after trim", ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod", "   "}}, ProjectSettings{}, "productionEnvironments"},
		{"control character", ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"pr\nod"}}, ProjectSettings{}, "productionEnvironments"},
		{"lower-case and dedupe keep first order", ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{" Prod ", "LIVE", "prod", "live", "eu"}}, ProjectSettings{Timezone: "UTC", ProductionEnvironments: []string{"prod", "live", "eu"}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateProjectSettings(tc.in)
			if tc.wantErr != "" {
				require.Error(t, err)
				require.Equal(t, 400, err.GetType().GetHttpCode())
				require.Contains(t, err.Messages().Format(), tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func manyEnvs(n int) []string {
	envs := make([]string, 0, n)
	for i := 0; i < n; i++ {
		envs = append(envs, string(rune('a'+i)))
	}
	return envs
}

func TestProductionPattern(t *testing.T) {
	cases := []struct {
		name string
		envs []string
		want string
	}{
		{"single", []string{"prod"}, `(^|[^a-z0-9])(?:prod)`},
		{"metacharacters are quoted", []string{"a.b"}, `(^|[^a-z0-9])(?:a\.b)`},
		{"joined with a bar", []string{"prod", "live"}, `(^|[^a-z0-9])(?:prod|live)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, ProductionPattern(tc.envs))
		})
	}
}

func TestProductionPatternMatchesNamesAtTheStartOfAWord(t *testing.T) {
	cases := []struct {
		envs  []string
		value string
		want  bool
	}{
		{[]string{"prod"}, "production", true},
		{[]string{"prod"}, "prod-us", true},
		{[]string{"prod"}, "hks-prod", true},
		{[]string{"prod"}, "sophia-prod", true},
		{[]string{"prod"}, "non-prod", true},
		{[]string{"prod"}, "preprod", false},
		{[]string{"prod"}, "nonprod", false},
		{[]string{"mit"}, "summit-staging", false},
		{[]string{"mit"}, "mit-production", true},
	}
	for _, tc := range cases {
		t.Run(tc.value, func(t *testing.T) {
			got, err := regexp.MatchString(ProductionPattern(tc.envs), tc.value)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestUTCOffsetSeconds(t *testing.T) {
	cases := []struct {
		name    string
		tz      string
		at      time.Time
		want    int
		wantErr bool
	}{
		{"Karachi", "Asia/Karachi", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 18000, false},
		{"New York winter", "America/New_York", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), -18000, false},
		{"New York summer", "America/New_York", time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC), -14400, false},
		{"unknown zone", "Mars/Base", time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC), 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := UTCOffsetSeconds(tc.tz, tc.at)
			if tc.wantErr {
				require.Error(t, err)
				require.Equal(t, 400, err.GetType().GetHttpCode())
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
