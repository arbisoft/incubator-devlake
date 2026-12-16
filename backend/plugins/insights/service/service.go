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
	"fmt"
	"runtime/debug"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
)

type Deps struct {
	Scope    ProjectScope
	Reader   *gorm.DB
	Registry *Registry
	Cache    *Cache
	Now      func() time.Time
}

type Insights struct {
	scope    ProjectScope
	reader   *gorm.DB
	registry *Registry
	cache    *Cache
	now      func() time.Time
	flights  singleflight.Group
}

type flight[T any] struct {
	val T
	err errors.Error
}

// sharedRun runs fn once for concurrent callers with the same key and returns a panic in fn as an error.
func sharedRun[T any](ctx context.Context, g *singleflight.Group, key, what string, fn func() (T, errors.Error)) (T, errors.Error) {
	ch := g.DoChan(key, func() (v interface{}, _ error) {
		defer func() {
			if r := recover(); r != nil {
				v = flight[T]{err: errors.Default.New(fmt.Sprintf("%s panicked: %v\n%s", what, r, debug.Stack()))}
			}
		}()
		val, err := fn()
		return flight[T]{val: val, err: err}, nil
	})
	select {
	case <-ctx.Done():
		var zero T
		return zero, errors.Default.Wrap(ctx.Err(), "wait for the "+what)
	case res := <-ch:
		out := res.Val.(flight[T])
		return out.val, out.err
	}
}

func NewInsights(deps Deps) (*Insights, errors.Error) {
	if deps.Scope == nil {
		return nil, errors.Default.New("insights scope is required")
	}
	if deps.Reader == nil {
		return nil, errors.Default.New("insights reader is required")
	}
	if deps.Registry == nil {
		return nil, errors.Default.New("insights registry is required")
	}
	if deps.Cache == nil {
		return nil, errors.Default.New("insights cache is required")
	}
	if deps.Now == nil {
		return nil, errors.Default.New("insights clock is required")
	}
	return &Insights{
		scope:    deps.Scope,
		reader:   deps.Reader,
		registry: deps.Registry,
		cache:    deps.Cache,
		now:      deps.Now,
	}, nil
}

func (s *Insights) ListProjects(ctx context.Context, caller Caller) ([]models.ProjectSummary, errors.Error) {
	names, err := s.scope.Allowed(ctx, caller)
	if err != nil {
		return nil, err
	}
	projects := make([]models.ProjectSummary, 0, len(names))
	for _, name := range names {
		projects = append(projects, models.ProjectSummary{Name: name})
	}
	return projects, nil
}

func (s *Insights) RunQuery(ctx context.Context, caller Caller, req models.QueryRequest) (Response, errors.Error) {
	runner, ok := s.registry.Get(req.Query)
	if !ok {
		return nil, errors.BadInput.New(fmt.Sprintf("unknown query %q", req.Query))
	}
	allowed, err := s.scope.Allowed(ctx, caller)
	if err != nil {
		return nil, err
	}
	projects := resolveProjects(allowed, req.Projects)
	spec := runner.Spec()
	args, err := Bind(spec, req.Params, projects)
	if err != nil {
		return nil, err
	}
	if len(projects) == 0 {
		return runner.Empty(), nil
	}
	if cached, hit := s.cache.Get(args.Key()); hit {
		meta := cached.ResultMeta()
		meta.Cached = true
		meta.TookMs = 0
		return cached.WithMeta(meta), nil
	}
	return sharedRun(ctx, &s.flights, args.Key(), "insights query", func() (Response, errors.Error) {
		// detached: one caller leaving must not cancel the run the others wait on
		return s.runAndCache(context.Background(), runner, spec, args)
	})
}

func (s *Insights) runAndCache(ctx context.Context, runner Runner, spec Spec, args BoundArgs) (Response, errors.Error) {
	start := s.now()
	resp, err := runner.Run(ctx, s.reader, spec.SQL, spec.MaxRows, args)
	if err != nil {
		return nil, err
	}
	meta := resp.ResultMeta()
	meta.TookMs = s.now().Sub(start).Milliseconds()
	resp = resp.WithMeta(meta)
	s.cache.Set(args.Key(), resp, spec.CacheTTL)
	return resp, nil
}
