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

package models

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewDay(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	orig := time.Local
	time.Local = ny
	t.Cleanup(func() { time.Local = orig })
	cases := []struct {
		name string
		in   time.Time
		want string
	}{
		{"zone ahead of UTC uses the UTC date", time.Date(2026, 12, 16, 3, 0, 0, 0, time.FixedZone("plus5", 5*3600)), "2026-12-15"},
		{"UTC midnight is kept under a non-UTC local zone", time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC), "2026-12-16"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewDay(tc.in).Value()
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestDayScan(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	cases := []struct {
		name string
		src  interface{}
		want interface{}
	}{
		{"time in a non-UTC zone keeps its date", time.Date(2026, 12, 16, 0, 0, 0, 0, ny), "2026-12-16"},
		{"bytes", []byte("2026-12-16"), "2026-12-16"},
		{"string with time part", "2026-12-16 00:00:00", "2026-12-16"},
		{"nil is the zero day", nil, "0001-01-01"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var d Day
			require.NoError(t, d.Scan(tc.src))
			if tc.src == nil {
				require.True(t, d.IsZero())
				return
			}
			got, err := d.Value()
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
	var d Day
	require.Error(t, d.Scan(42))
}
