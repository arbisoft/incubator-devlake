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

type clock struct{ now time.Time }

func (c *clock) Now() time.Time          { return c.now }
func (c *clock) advance(d time.Duration) { c.now = c.now.Add(d) }

func newClock() *clock { return &clock{now: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)} }

func respond(took int64) Response {
	return Result[stubRow]{Rows: []stubRow{}, Meta: models.Meta{TookMs: took}}
}

func TestCacheHitAndExpiry(t *testing.T) {
	clk := newClock()
	cache := NewCache(clk.Now, 10)
	cache.Set("k", respond(1), time.Minute)

	got, ok := cache.Get("k")
	require.True(t, ok)
	require.Equal(t, int64(1), got.ResultMeta().TookMs)

	clk.advance(time.Minute + time.Second)
	_, ok = cache.Get("k")
	require.False(t, ok)
}

func TestCacheNonPositiveTTLNotStored(t *testing.T) {
	for _, ttl := range []time.Duration{0, -time.Second} {
		cache := NewCache(newClock().Now, 10)
		cache.Set("k", respond(1), ttl)
		_, ok := cache.Get("k")
		require.False(t, ok)
	}
}

func TestCacheEviction(t *testing.T) {
	t.Run("expired entry goes first", func(t *testing.T) {
		clk := newClock()
		cache := NewCache(clk.Now, 2)
		cache.Set("short", respond(1), time.Minute)
		cache.Set("long", respond(2), time.Hour)
		clk.advance(2 * time.Minute)
		cache.Set("new", respond(3), time.Hour)
		_, ok := cache.Get("short")
		require.False(t, ok)
		_, ok = cache.Get("long")
		require.True(t, ok)
		_, ok = cache.Get("new")
		require.True(t, ok)
	})
	t.Run("earliest expiry goes when none expired", func(t *testing.T) {
		clk := newClock()
		cache := NewCache(clk.Now, 2)
		cache.Set("later", respond(1), time.Hour)
		cache.Set("sooner", respond(2), time.Minute)
		cache.Set("new", respond(3), time.Hour)
		_, ok := cache.Get("sooner")
		require.False(t, ok)
		_, ok = cache.Get("later")
		require.True(t, ok)
		_, ok = cache.Get("new")
		require.True(t, ok)
	})
	t.Run("replacing an existing key does not evict", func(t *testing.T) {
		clk := newClock()
		cache := NewCache(clk.Now, 2)
		cache.Set("a", respond(1), time.Hour)
		cache.Set("b", respond(2), time.Hour)
		cache.Set("a", respond(3), time.Hour)
		_, ok := cache.Get("b")
		require.True(t, ok)
		got, ok := cache.Get("a")
		require.True(t, ok)
		require.Equal(t, int64(3), got.ResultMeta().TookMs)
	})
}
