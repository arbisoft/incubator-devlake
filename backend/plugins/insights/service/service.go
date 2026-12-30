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
	"strings"
	"sync"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"gorm.io/gorm"
)

// SettingsStore is the part of the settings store the service uses.
type SettingsStore interface {
	Get(project string) (StoredSettings, errors.Error)
	Put(project string, settings ProjectSettings, updatedBy string) errors.Error
}

// HealthSettingsBackend is the part of the health settings store the service uses.
type HealthSettingsBackend interface {
	List() ([]models.HealthSetting, errors.Error)
	Apply(overrides []models.HealthSetting, updatedBy string) errors.Error
	Delete(kind, key string) errors.Error
}

type Deps struct {
	Scope    ProjectScope
	Reader   *gorm.DB
	Registry *Registry
	Cache    *Cache
	Now      func() time.Time
	Settings SettingsStore
	Logger   log.Logger

	HealthSettings HealthSettingsBackend
	Metrics        []Metric
	Facts          []Metric
	MetricRunner   MetricRunner
	StoredValues   StoredValues
	Gate           *HealthGate
	QueryGate      *HealthGate
	PipelineState  PipelineStateReader
	HealthDeadline time.Duration // 0 means defaultHealthDeadline
	QueryGateWait  time.Duration // 0 means defaultQueryGateWait

	SlotReserve func(Metric) time.Duration // nil means each metric's statement limit plus the acquire wait and slack
}

type Insights struct {
	scope    ProjectScope
	reader   *gorm.DB
	registry *Registry
	cache    *Cache
	now      func() time.Time
	settings SettingsStore
	logger   log.Logger
	flights  runGroup

	// settingsMu serializes the read, validate and write of scoring settings
	settingsMu     sync.Mutex
	healthSettings HealthSettingsBackend
	warnedSettings sync.Map // stored settings already warned about
	metrics        []Metric
	healthRunner   *HealthRunner
	pipeline       PipelineStateReader
	deadline       time.Duration
	queryGate      *HealthGate
	queryGateWait  time.Duration
	held           *heldResults
}

// runGroup shares one run per key and cancels it, unless detached, when every caller waiting on it has left.
type runGroup struct {
	mu   sync.Mutex
	runs map[string]*sharedCall
}

type sharedCall struct {
	done    chan struct{}
	val     interface{}
	err     errors.Error
	waiters int
	cancel  context.CancelFunc
	// detached runs ignore their context, so they keep their key until they finish
	detached bool
}

// join adds a waiter to the run of the key, starting the run when there is none.
func (g *runGroup) join(key string, detached bool, run func(context.Context) (interface{}, errors.Error)) *sharedCall {
	g.mu.Lock()
	defer g.mu.Unlock()
	call, ok := g.runs[key]
	if !ok {
		runCtx, cancel := context.WithCancel(context.Background())
		call = &sharedCall{done: make(chan struct{}), cancel: cancel, detached: detached}
		if g.runs == nil {
			g.runs = map[string]*sharedCall{}
		}
		g.runs[key] = call
		go func() {
			call.val, call.err = run(runCtx)
			g.mu.Lock()
			g.forget(key, call)
			g.mu.Unlock()
			cancel()
			close(call.done)
		}()
	}
	call.waiters++
	return call
}

// leave drops a waiter and, unless the run is detached, cancels it when that was the last one.
func (g *runGroup) leave(key string, call *sharedCall) {
	g.mu.Lock()
	defer g.mu.Unlock()
	call.waiters--
	if call.waiters == 0 && !call.detached {
		call.cancel()
		g.forget(key, call)
	}
}

// forget removes the key only while it still holds this call; the caller holds the lock.
func (g *runGroup) forget(key string, call *sharedCall) {
	if g.runs[key] == call {
		delete(g.runs, key)
	}
}

// sharedRun runs fn once for concurrent callers with the same key and returns a panic in fn as an error.
func sharedRun[T any](ctx context.Context, g *runGroup, key, what string, detached bool, fn func(context.Context) (T, errors.Error)) (T, errors.Error) {
	call := g.join(key, detached, func(runCtx context.Context) (v interface{}, err errors.Error) {
		defer func() {
			if r := recover(); r != nil {
				v, err = nil, errors.Default.New(fmt.Sprintf("%s panicked: %v\n%s", what, r, debug.Stack()))
			}
		}()
		return fn(runCtx)
	})
	select {
	case <-ctx.Done():
		g.leave(key, call)
		var zero T
		return zero, errors.Default.Wrap(ctx.Err(), "wait for the "+what)
	case <-call.done:
		val, _ := call.val.(T)
		return val, call.err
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
	if deps.Settings == nil {
		return nil, errors.Default.New("insights settings store is required")
	}
	if deps.Logger == nil {
		return nil, errors.Default.New("insights logger is required")
	}
	if deps.HealthSettings == nil {
		return nil, errors.Default.New("insights health settings store is required")
	}
	if len(deps.Metrics) == 0 {
		return nil, errors.Default.New("insights metrics are required")
	}
	if len(deps.Facts) == 0 {
		return nil, errors.Default.New("insights gate facts are required")
	}
	if deps.MetricRunner == nil {
		return nil, errors.Default.New("insights metric runner is required")
	}
	if deps.StoredValues == nil {
		return nil, errors.Default.New("insights stored values are required")
	}
	if deps.Gate == nil {
		return nil, errors.Default.New("insights health gate is required")
	}
	if deps.QueryGate == nil {
		return nil, errors.Default.New("insights query gate is required")
	}
	if deps.PipelineState == nil {
		return nil, errors.Default.New("insights pipeline state reader is required")
	}
	deadline := deps.HealthDeadline
	if deadline == 0 {
		deadline = defaultHealthDeadline
	}
	queryGateWait := deps.QueryGateWait
	if queryGateWait == 0 {
		queryGateWait = defaultQueryGateWait
	}
	return &Insights{
		scope:    deps.Scope,
		reader:   deps.Reader,
		registry: deps.Registry,
		cache:    deps.Cache,
		now:      deps.Now,
		settings: deps.Settings,
		logger:   deps.Logger,

		healthSettings: deps.HealthSettings,
		metrics:        deps.Metrics,
		healthRunner: newHealthRunner(healthRunnerDeps{
			Gate: deps.Gate, Runner: deps.MetricRunner, Stored: deps.StoredValues, Facts: deps.Facts, Now: deps.Now, Logger: deps.Logger,
			SlotReserve: deps.SlotReserve,
		}),
		pipeline: deps.PipelineState,
		deadline: deadline,

		queryGate:     deps.QueryGate,
		queryGateWait: queryGateWait,
		held:          newHeldResults(),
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
	if runner, ok := s.registry.Get(req.Query); ok && runner.Spec().Internal {
		return nil, unknownQuery(req.Query)
	}
	return s.runQuery(ctx, caller, req, false, true)
}

func unknownQuery(id models.QueryID) errors.Error {
	return errors.BadInput.New(fmt.Sprintf("unknown query %q", id))
}

// runQuery is RunQuery; with noCache it neither reads nor stores the result cache, and concurrent identical runs still share one flight.
// With gated, the run holds a query gate slot; callers that already hold a health slot pass false.
func (s *Insights) runQuery(ctx context.Context, caller Caller, req models.QueryRequest, noCache, gated bool) (Response, errors.Error) {
	runner, ok := s.registry.Get(req.Query)
	if !ok {
		return nil, unknownQuery(req.Query)
	}
	spec := runner.Spec()
	needsSettings := usesSettings(usedParams(spec.SQL))
	if needsSettings && len(req.Projects) != 1 {
		return nil, errors.BadInput.New("this query takes exactly one project")
	}
	allowed, err := s.scope.Allowed(ctx, caller)
	if err != nil {
		return nil, err
	}
	projects := resolveProjects(allowed, req.Projects)
	server := ServerValues{Now: s.now().UTC().Truncate(endGranularity), Logger: s.logger}
	if needsSettings && len(projects) == 1 {
		stored, err := s.settings.Get(projects[0])
		if err != nil {
			return nil, err
		}
		server.Project = projects[0]
		server.Settings = &stored.Settings
	}
	args, err := Bind(spec, req.Params, projects, server)
	if err != nil {
		return nil, err
	}
	if len(projects) == 0 {
		return runner.Empty(), nil
	}
	if !noCache {
		if cached, hit := s.cache.Get(args.Key()); hit {
			meta := cached.ResultMeta()
			meta.Cached = true
			meta.TookMs = 0
			return cached.WithMeta(meta), nil
		}
	}
	return sharedRun(ctx, &s.flights, args.Key(), "insights query", true, func(context.Context) (Response, errors.Error) {
		if gated {
			slotCtx, cancel := context.WithTimeout(context.Background(), s.queryGateWait)
			defer cancel()
			if err := s.queryGate.Acquire(slotCtx); err != nil {
				return nil, errors.Unavailable.New("the insights database is busy; try again shortly")
			}
			defer s.queryGate.Release()
		}
		// the query is detached: it runs to the end and a returning caller joins it
		return s.runAndCache(context.Background(), runner, spec, args, len(projects), noCache)
	})
}

func (s *Insights) runAndCache(ctx context.Context, runner Runner, spec Spec, args BoundArgs, projects int, noCache bool) (Response, errors.Error) {
	start := s.now()
	returned := false
	var resp Response
	var err errors.Error
	// a panic unwinds past the normal return, so the line is logged from a defer
	defer func() {
		outcome := "panic"
		if returned {
			outcome = runOutcome(err)
		}
		s.logger.Info("insights query %s projects=%d took=%dms outcome=%s", spec.ID, projects, s.now().Sub(start).Milliseconds(), outcome)
	}()
	resp, err = runner.Run(ctx, s.reader, spec.SQL, spec.MaxRows, args)
	returned = true
	took := s.now().Sub(start)
	if err != nil {
		return nil, err
	}
	meta := resp.ResultMeta()
	meta.TookMs = took.Milliseconds()
	resp = resp.WithMeta(meta)
	if !noCache {
		s.cache.Set(args.Key(), resp, spec.CacheTTL)
	}
	return resp, nil
}

func (s *Insights) requireProject(ctx context.Context, caller Caller, project string) errors.Error {
	allowed, err := s.scope.Allowed(ctx, caller)
	if err != nil {
		return err
	}
	for _, name := range allowed {
		if name == project {
			return nil
		}
	}
	return errors.NotFound.New("project not found")
}

func (s *Insights) GetProjectSettings(ctx context.Context, caller Caller, project string) (models.ProjectSettingsResponse, errors.Error) {
	if err := s.requireProject(ctx, caller, project); err != nil {
		return models.ProjectSettingsResponse{}, err
	}
	stored, err := s.settings.Get(project)
	if err != nil {
		return models.ProjectSettingsResponse{}, err
	}
	return settingsResponse(project, stored), nil
}

func (s *Insights) PutProjectSettings(ctx context.Context, caller Caller, project string, in ProjectSettings) (models.ProjectSettingsResponse, errors.Error) {
	var email string
	if caller.User != nil {
		email = strings.ToLower(strings.TrimSpace(caller.User.Email))
	}
	if email == "" {
		return models.ProjectSettingsResponse{}, errors.Forbidden.New("an email is required to change project settings")
	}
	if err := s.requireProject(ctx, caller, project); err != nil {
		return models.ProjectSettingsResponse{}, err
	}
	settings, err := ValidateProjectSettings(in)
	if err != nil {
		return models.ProjectSettingsResponse{}, err
	}
	if err := s.settings.Put(project, settings, email); err != nil {
		return models.ProjectSettingsResponse{}, err
	}
	stored, err := s.settings.Get(project)
	if err != nil {
		return models.ProjectSettingsResponse{}, err
	}
	return settingsResponse(project, stored), nil
}

func settingsResponse(project string, stored StoredSettings) models.ProjectSettingsResponse {
	return models.ProjectSettingsResponse{
		Project:                project,
		Timezone:               stored.Settings.Timezone,
		ProductionEnvironments: stored.Settings.ProductionEnvironments,
		IsDefault:              stored.IsDefault,
		UpdatedBy:              stored.UpdatedBy,
		UpdatedAt:              stored.UpdatedAt,
	}
}

// runOutcome labels a finished run; Timeout is the kind mapReadError gives a time-limit failure.
func runOutcome(err errors.Error) string {
	switch {
	case err == nil:
		return "ok"
	case err.GetType() == errors.Timeout:
		return "timeout"
	}
	return "error"
}
