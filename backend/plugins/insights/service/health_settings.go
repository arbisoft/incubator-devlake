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
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/plugins/insights/models"
)

const (
	maxHealthWeight = 5.0
	maxMinN         = 10000
	anchorCount     = 4
	adminActor      = "customer-admin"
)

// MetricSettings are the four scoring values of one metric.
type MetricSettings struct {
	Weight  float64
	Enabled bool
	Anchors [anchorCount]float64
	MinN    int64
}

// Overridden records which values came from stored overrides rather than the defaults.
type Overridden struct {
	Axes       map[models.Axis]bool
	Metrics    map[models.MetricKey]models.HealthMetricOverridden
	Thresholds map[string]bool
}

type ScoringSettings struct {
	AxisWeights map[models.Axis]float64
	Metrics     map[models.MetricKey]MetricSettings
	Thresholds  map[string]float64
	Overridden  Overridden
}

// GateThreshold is one tunable gate cut-off with its allowed range.
type GateThreshold struct {
	Key               string
	Default, Min, Max float64
}

func GateThresholds() []GateThreshold {
	return []GateThreshold{
		{Key: models.ThresholdTeamSize, Default: 6, Min: 1, Max: 50},
		{Key: models.ThresholdBatchPrsPerDeploy, Default: 1.5, Min: 1, Max: 20},
		{Key: models.ThresholdLowActivityCommits, Default: 5, Min: 0, Max: 100},
		{Key: models.ThresholdLowActivityPrs, Default: 2, Min: 0, Max: 100},
	}
}

func defaultAxisWeights() map[models.Axis]float64 {
	return map[models.Axis]float64{
		models.AxisThroughput:     1,
		models.AxisStability:      1.25,
		models.AxisQuality:        1.25,
		models.AxisCIHealth:       1,
		models.AxisFlow:           1,
		models.AxisPredictability: 0.75,
		models.AxisSustainability: 1,
		models.AxisAILeverage:     1,
	}
}

func newOverridden() Overridden {
	return Overridden{
		Axes:       map[models.Axis]bool{},
		Metrics:    map[models.MetricKey]models.HealthMetricOverridden{},
		Thresholds: map[string]bool{},
	}
}

// DefaultScoringSettings takes the metric values from their definitions, with every metric enabled.
func DefaultScoringSettings(metrics []Metric) ScoringSettings {
	s := ScoringSettings{
		AxisWeights: defaultAxisWeights(),
		Metrics:     make(map[models.MetricKey]MetricSettings, len(metrics)),
		Thresholds:  make(map[string]float64, len(GateThresholds())),
		Overridden:  newOverridden(),
	}
	for _, metric := range metrics {
		s.Metrics[metric.Key] = MetricSettings{Weight: metric.Weight, Enabled: true, Anchors: metric.Anchors, MinN: metric.MinN}
	}
	for _, threshold := range GateThresholds() {
		s.Thresholds[threshold.Key] = threshold.Default
	}
	return s
}

// DefaultHealthRows is DefaultScoringSettings as setting rows, the base Merge starts from.
func DefaultHealthRows(metrics []Metric) ([]models.HealthSetting, errors.Error) {
	defaults := DefaultScoringSettings(metrics)
	var rows []models.HealthSetting
	add := func(kind, key string, value interface{}) errors.Error {
		raw, err := json.Marshal(value)
		if err != nil {
			return errors.Default.Wrap(err, "encode a default scoring setting")
		}
		rows = append(rows, models.HealthSetting{Kind: kind, Key: key, Value: raw})
		return nil
	}
	for _, axis := range models.Axes() {
		if err := add(models.HealthKindAxisWeight, string(axis), defaults.AxisWeights[axis]); err != nil {
			return nil, err
		}
	}
	for _, metric := range metrics {
		m := defaults.Metrics[metric.Key]
		key := string(metric.Key)
		for _, entry := range []struct {
			kind  string
			value interface{}
		}{
			{models.HealthKindMetricWeight, m.Weight},
			{models.HealthKindMetricEnabled, m.Enabled},
			{models.HealthKindMetricAnchors, m.Anchors},
			{models.HealthKindMetricMinN, m.MinN},
		} {
			if err := add(entry.kind, key, entry.value); err != nil {
				return nil, err
			}
		}
	}
	for _, threshold := range GateThresholds() {
		if err := add(models.HealthKindGateThreshold, threshold.Key, defaults.Thresholds[threshold.Key]); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

// Merge layers the override rows over the defaults; an override must match a default row.
func Merge(defaults, overrides []models.HealthSetting) (ScoringSettings, errors.Error) {
	s := ScoringSettings{
		AxisWeights: map[models.Axis]float64{},
		Metrics:     map[models.MetricKey]MetricSettings{},
		Thresholds:  map[string]float64{},
		Overridden:  newOverridden(),
	}
	known := make(map[[2]string]bool, len(defaults))
	for _, row := range defaults {
		if err := s.apply(row, false); err != nil {
			return ScoringSettings{}, err
		}
		known[[2]string{row.Kind, row.Key}] = true
	}
	for _, row := range overrides {
		if !known[[2]string{row.Kind, row.Key}] {
			return ScoringSettings{}, errors.BadInput.New(fmt.Sprintf("unknown scoring setting %s/%s", row.Kind, row.Key))
		}
		if err := s.apply(row, true); err != nil {
			return ScoringSettings{}, err
		}
	}
	return s, nil
}

func (s *ScoringSettings) apply(row models.HealthSetting, override bool) errors.Error {
	badValue := func(what string) errors.Error {
		return errors.BadInput.New(fmt.Sprintf("the value of %s/%s must be %s", row.Kind, row.Key, what))
	}
	metricKey := models.MetricKey(row.Key)
	metric := s.Metrics[metricKey]
	flags := s.Overridden.Metrics[metricKey]
	mark := func(on *bool) { *on = *on || override }
	switch row.Kind {
	case models.HealthKindAxisWeight:
		weight, ok := decodeNumber(row.Value)
		if !ok {
			return badValue("a number")
		}
		s.AxisWeights[models.Axis(row.Key)] = weight
		if override {
			s.Overridden.Axes[models.Axis(row.Key)] = true
		}
		return nil
	case models.HealthKindGateThreshold:
		value, ok := decodeNumber(row.Value)
		if !ok {
			return badValue("a number")
		}
		s.Thresholds[row.Key] = value
		if override {
			s.Overridden.Thresholds[row.Key] = true
		}
		return nil
	case models.HealthKindMetricWeight:
		weight, ok := decodeNumber(row.Value)
		if !ok {
			return badValue("a number")
		}
		metric.Weight = weight
		mark(&flags.Weight)
	case models.HealthKindMetricEnabled:
		var enabled bool
		if !decodeStrict(row.Value, &enabled) {
			return badValue("true or false")
		}
		metric.Enabled = enabled
		mark(&flags.Enabled)
	case models.HealthKindMetricAnchors:
		var anchors []float64
		if !decodeStrict(row.Value, &anchors) || len(anchors) != anchorCount {
			return badValue("an array of four numbers")
		}
		copy(metric.Anchors[:], anchors)
		mark(&flags.Anchors)
	case models.HealthKindMetricMinN:
		var minN int64
		if !decodeStrict(row.Value, &minN) {
			return badValue("a whole number")
		}
		metric.MinN = minN
		mark(&flags.MinN)
	default:
		return errors.BadInput.New(fmt.Sprintf("unknown scoring setting kind %q", row.Kind))
	}
	s.Metrics[metricKey] = metric
	if override {
		s.Overridden.Metrics[metricKey] = flags
	}
	return nil
}

func decodeNumber(raw []byte) (float64, bool) {
	var v float64
	ok := decodeStrict(raw, &v)
	return v, ok
}

// decodeStrict rejects empty and null input, which json.Unmarshal would accept as a zero value.
func decodeStrict(raw []byte, into interface{}) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return false
	}
	return json.Unmarshal(trimmed, into) == nil
}

// ValidateScoringSettings reports every problem in one BadInput.
func ValidateScoringSettings(s ScoringSettings, metrics []Metric) errors.Error {
	var problems []string
	weighted := 0
	for _, axis := range models.Axes() {
		w := s.AxisWeights[axis]
		if !(w >= 0 && w <= maxHealthWeight) {
			problems = append(problems, fmt.Sprintf("axis %s weight %v must be between 0 and %v", axis, w, maxHealthWeight))
		}
		if w > 0 && hasScoringMetric(s, metrics, axis) {
			weighted++
		}
	}
	if weighted < MinAxesForOverall {
		problems = append(problems, fmt.Sprintf("at least %d axes need a weight above 0 and an enabled, weighted metric, got %d", MinAxesForOverall, weighted))
	}
	for _, metric := range metrics {
		problems = append(problems, validateMetricSettings(metric, s)...)
	}
	for _, threshold := range GateThresholds() {
		v := s.Thresholds[threshold.Key]
		if !(v >= threshold.Min && v <= threshold.Max) {
			problems = append(problems, fmt.Sprintf("threshold %s %v must be between %v and %v", threshold.Key, v, threshold.Min, threshold.Max))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.BadInput.New(strings.Join(problems, "; "))
}

// hasScoringMetric reports whether any metric of the axis can give it a score.
func hasScoringMetric(s ScoringSettings, metrics []Metric, axis models.Axis) bool {
	for _, metric := range metrics {
		m := s.Metrics[metric.Key]
		if metric.Axis == axis && metric.Direction != 0 && m.Enabled && m.Weight > 0 {
			return true
		}
	}
	return false
}

func validateMetricSettings(metric Metric, s ScoringSettings) []string {
	m, flags := s.Metrics[metric.Key], s.Overridden.Metrics[metric.Key]
	var problems []string
	if !(m.Weight >= 0 && m.Weight <= maxHealthWeight) {
		problems = append(problems, fmt.Sprintf("metric %s weight %v must be between 0 and %v", metric.Key, m.Weight, maxHealthWeight))
	}
	if m.MinN < 0 {
		problems = append(problems, fmt.Sprintf("metric %s min n %d must not be negative", metric.Key, m.MinN))
	}
	if m.MinN > maxMinN {
		problems = append(problems, fmt.Sprintf("metric %s minN %v must be between 0 and %d", metric.Key, m.MinN, maxMinN))
	}
	if metric.Direction == 0 {
		if flags.Anchors || flags.Weight {
			problems = append(problems, fmt.Sprintf("metric %s is descriptive, so its anchors and weight can't be overridden", metric.Key))
		}
		return problems
	}
	dir := float64(metric.Direction)
	for i := 0; i < anchorCount-1; i++ {
		if dir*m.Anchors[i] <= dir*m.Anchors[i+1] {
			problems = append(problems, fmt.Sprintf("metric %s anchors %v must go from best to worst strictly in direction %d", metric.Key, m.Anchors, metric.Direction))
			break
		}
	}
	return problems
}

// HealthSettingsStore keeps the stored overrides.
type HealthSettingsStore struct{ db dal.Dal }

func NewHealthSettingsStore(db dal.Dal) (*HealthSettingsStore, errors.Error) {
	if db == nil {
		return nil, errors.Default.New("health settings store needs a database")
	}
	return &HealthSettingsStore{db: db}, nil
}

func (s *HealthSettingsStore) List() ([]models.HealthSetting, errors.Error) {
	var rows []models.HealthSetting
	if err := s.db.All(&rows); err != nil {
		return nil, errors.Default.Wrap(err, "load health settings")
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Kind != rows[j].Kind {
			return rows[i].Kind < rows[j].Kind
		}
		return rows[i].Key < rows[j].Key
	})
	return rows, nil
}

// Apply upserts every row in one transaction, or none of them.
func (s *HealthSettingsStore) Apply(overrides []models.HealthSetting, updatedBy string) errors.Error {
	if len(overrides) == 0 {
		return nil
	}
	tx := s.db.Begin()
	for i := range overrides {
		row := overrides[i]
		row.UpdatedBy = updatedBy
		if err := tx.CreateOrUpdate(&row); err != nil {
			wrapped := errors.Default.Wrap(err, fmt.Sprintf("store health setting %s/%s", row.Kind, row.Key))
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				return errors.Default.Wrap(wrapped, "roll back health settings: "+rollbackErr.Error())
			}
			return wrapped
		}
	}
	return tx.Commit()
}

// Delete removes one override; a missing row is not an error.
func (s *HealthSettingsStore) Delete(kind, key string) errors.Error {
	if err := s.db.Delete(&models.HealthSetting{Kind: kind, Key: key}); err != nil {
		return errors.Default.Wrap(err, "delete health setting")
	}
	return nil
}

// GetHealthSettings returns the defaults with the stored overrides merged in.
func (s *Insights) GetHealthSettings(_ context.Context, _ Caller) (models.HealthSettingsResponse, errors.Error) {
	merged, err := s.mergedSettings(nil)
	if err != nil {
		return models.HealthSettingsResponse{}, err
	}
	return healthSettingsResponse(merged, s.metrics), nil
}

// PutHealthSettings stores the overrides in the request, or stores nothing when any of them is invalid.
func (s *Insights) PutHealthSettings(_ context.Context, caller Caller, req models.HealthSettingsRequest) (models.HealthSettingsResponse, errors.Error) {
	if !caller.Admin {
		return models.HealthSettingsResponse{}, errors.Forbidden.New(plugin.CustomerAdminRequiredMessage)
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	rows, err := requestRows(req)
	if err != nil {
		return models.HealthSettingsResponse{}, err
	}
	if len(rows) == 0 {
		return models.HealthSettingsResponse{}, errors.BadInput.New("the request changes no scoring setting")
	}
	merged, err := s.mergedSettings(func(stored []models.HealthSetting) []models.HealthSetting {
		return append(stored, rows...)
	})
	if err != nil {
		return models.HealthSettingsResponse{}, err
	}
	if err := ValidateScoringSettings(merged, s.metrics); err != nil {
		return models.HealthSettingsResponse{}, err
	}
	if err := s.healthSettings.Apply(rows, actorOf(caller)); err != nil {
		return models.HealthSettingsResponse{}, err
	}
	return healthSettingsResponse(merged, s.metrics), nil
}

// ResetHealthSetting removes one override, unless the settings without it would be invalid.
func (s *Insights) ResetHealthSetting(_ context.Context, caller Caller, kind, key string) (models.HealthSettingsResponse, errors.Error) {
	if !caller.Admin {
		return models.HealthSettingsResponse{}, errors.Forbidden.New(plugin.CustomerAdminRequiredMessage)
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	defaults, err := DefaultHealthRows(s.metrics)
	if err != nil {
		return models.HealthSettingsResponse{}, err
	}
	if !containsRow(defaults, kind, key) {
		return models.HealthSettingsResponse{}, errors.BadInput.New(fmt.Sprintf("unknown scoring setting %s/%s", kind, key))
	}
	merged, err := s.mergedSettings(func(stored []models.HealthSetting) []models.HealthSetting {
		kept := make([]models.HealthSetting, 0, len(stored))
		for _, row := range stored {
			if row.Kind != kind || row.Key != key {
				kept = append(kept, row)
			}
		}
		return kept
	})
	if err != nil {
		return models.HealthSettingsResponse{}, err
	}
	if err := ValidateScoringSettings(merged, s.metrics); err != nil {
		return models.HealthSettingsResponse{}, err
	}
	if err := s.healthSettings.Delete(kind, key); err != nil {
		return models.HealthSettingsResponse{}, err
	}
	return healthSettingsResponse(merged, s.metrics), nil
}

// mergedSettings merges the stored rows, after change, over the defaults.
func (s *Insights) mergedSettings(change func(stored []models.HealthSetting) []models.HealthSetting) (ScoringSettings, errors.Error) {
	defaults, err := DefaultHealthRows(s.metrics)
	if err != nil {
		return ScoringSettings{}, err
	}
	stored, err := s.healthSettings.List()
	if err != nil {
		return ScoringSettings{}, err
	}
	stored = s.dropUnknownRows(defaults, stored)
	stored = s.dropInvalidMetricRows(defaults, stored)
	if change != nil {
		stored = change(stored)
	}
	return Merge(defaults, stored)
}

// dropUnknownRows keeps the stored rows that match a default row; the rest are logged and left out.
func (s *Insights) dropUnknownRows(defaults, stored []models.HealthSetting) []models.HealthSetting {
	kept := make([]models.HealthSetting, 0, len(stored))
	for _, row := range stored {
		if !containsRow(defaults, row.Kind, row.Key) {
			s.logger.Warn(nil, "insights ignores the stored scoring setting %s/%s: it is not a known setting", row.Kind, row.Key)
			continue
		}
		kept = append(kept, row)
	}
	return kept
}

// dropInvalidMetricRows leaves out the stored overrides of any metric the current catalog rejects, logging each once.
func (s *Insights) dropInvalidMetricRows(defaults, stored []models.HealthSetting) []models.HealthSetting {
	merged, err := Merge(defaults, stored)
	if err != nil {
		return stored
	}
	rejected := map[string]string{}
	for _, metric := range s.metrics {
		if problems := validateMetricSettings(metric, merged); len(problems) > 0 {
			rejected[string(metric.Key)] = strings.Join(problems, "; ")
		}
	}
	kept := make([]models.HealthSetting, 0, len(stored))
	for _, row := range stored {
		if problems, ok := rejected[row.Key]; ok && isMetricKind(row.Kind) {
			if _, warned := s.warnedSettings.LoadOrStore(row.Kind+"/"+row.Key, true); !warned {
				s.logger.Warn(nil, "insights ignores the stored scoring setting %s/%s: the metric no longer accepts it (%s)", row.Kind, row.Key, problems)
			}
			continue
		}
		kept = append(kept, row)
	}
	return kept
}

func isMetricKind(kind string) bool {
	switch kind {
	case models.HealthKindMetricWeight, models.HealthKindMetricEnabled, models.HealthKindMetricAnchors, models.HealthKindMetricMinN:
		return true
	}
	return false
}

// EffectiveScoringSettings are the settings scoring uses; it falls back to the defaults and never fails.
func (s *Insights) EffectiveScoringSettings() ScoringSettings {
	merged, err := s.mergedSettings(nil)
	if err == nil {
		err = ValidateScoringSettings(merged, s.metrics)
	}
	if err != nil {
		s.logger.Warn(err, "insights scores with the default settings because the stored ones are unusable")
		return DefaultScoringSettings(s.metrics)
	}
	return merged
}

func containsRow(rows []models.HealthSetting, kind, key string) bool {
	for _, row := range rows {
		if row.Kind == kind && row.Key == key {
			return true
		}
	}
	return false
}

func actorOf(caller Caller) string {
	if caller.User != nil {
		if email := strings.ToLower(strings.TrimSpace(caller.User.Email)); email != "" {
			return email
		}
	}
	return adminActor
}

// requestRows turns the request into override rows in a stable order, one per field present.
func requestRows(req models.HealthSettingsRequest) ([]models.HealthSetting, errors.Error) {
	var rows []models.HealthSetting
	add := func(kind, key string, value interface{}) errors.Error {
		raw, err := json.Marshal(value)
		if err != nil {
			return errors.BadInput.Wrap(err, fmt.Sprintf("the value of %s/%s can't be stored", kind, key))
		}
		rows = append(rows, models.HealthSetting{Kind: kind, Key: key, Value: raw})
		return nil
	}
	addNumber := func(kind, key string, value *float64) errors.Error {
		if value == nil {
			return nullNumber(kind, key)
		}
		return add(kind, key, *value)
	}
	for _, axis := range sortedKeys(req.AxisWeights) {
		if err := addNumber(models.HealthKindAxisWeight, string(axis), req.AxisWeights[axis]); err != nil {
			return nil, err
		}
	}
	for _, key := range sortedKeys(req.Metrics) {
		patch := req.Metrics[key]
		if patch.Weight != nil {
			if err := add(models.HealthKindMetricWeight, string(key), *patch.Weight); err != nil {
				return nil, err
			}
		}
		if patch.Enabled != nil {
			if err := add(models.HealthKindMetricEnabled, string(key), *patch.Enabled); err != nil {
				return nil, err
			}
		}
		if patch.Anchors != nil {
			if len(*patch.Anchors) != anchorCount {
				return nil, errors.BadInput.New(fmt.Sprintf("anchors of %s must be an array of four numbers", key))
			}
			anchors := make([]float64, 0, anchorCount)
			for _, anchor := range *patch.Anchors {
				if anchor == nil {
					return nil, nullNumber(models.HealthKindMetricAnchors, string(key))
				}
				anchors = append(anchors, *anchor)
			}
			if err := add(models.HealthKindMetricAnchors, string(key), anchors); err != nil {
				return nil, err
			}
		}
		if patch.MinN != nil {
			if *patch.MinN != math.Trunc(*patch.MinN) {
				return nil, errors.BadInput.New(fmt.Sprintf("minN of %s must be a whole number", key))
			}
			if err := add(models.HealthKindMetricMinN, string(key), int64(*patch.MinN)); err != nil {
				return nil, err
			}
		}
	}
	for _, key := range sortedKeys(req.GateThresholds) {
		if err := addNumber(models.HealthKindGateThreshold, key, req.GateThresholds[key]); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func nullNumber(kind, key string) errors.Error {
	return errors.BadInput.New(fmt.Sprintf("%s/%s must be a number, not null", kind, key))
}

func sortedKeys[K ~string, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}

func healthSettingsResponse(s ScoringSettings, metrics []Metric) models.HealthSettingsResponse {
	defaults := defaultAxisWeights()
	resp := models.HealthSettingsResponse{
		Axes:           make([]models.HealthAxisSetting, 0, len(models.Axes())),
		Metrics:        make([]models.HealthMetricSetting, 0, len(metrics)),
		GateThresholds: make([]models.HealthGateThreshold, 0, len(GateThresholds())),
	}
	for _, axis := range models.Axes() {
		resp.Axes = append(resp.Axes, models.HealthAxisSetting{
			Key: axis, Weight: s.AxisWeights[axis], DefaultWeight: defaults[axis], Overridden: s.Overridden.Axes[axis],
		})
	}
	for _, metric := range metrics {
		m := s.Metrics[metric.Key]
		resp.Metrics = append(resp.Metrics, models.HealthMetricSetting{
			Key: metric.Key, Axis: metric.Axis, Label: metric.Label, Direction: metric.Direction,
			HealthMetricValues: models.HealthMetricValues{Weight: m.Weight, Enabled: m.Enabled, Anchors: m.Anchors, MinN: m.MinN},
			Defaults:           models.HealthMetricValues{Weight: metric.Weight, Enabled: true, Anchors: metric.Anchors, MinN: metric.MinN},
			Overridden:         s.Overridden.Metrics[metric.Key],
		})
	}
	for _, threshold := range GateThresholds() {
		resp.GateThresholds = append(resp.GateThresholds, models.HealthGateThreshold{
			Key: threshold.Key, Value: s.Thresholds[threshold.Key], Default: threshold.Default,
			Min: threshold.Min, Max: threshold.Max, Overridden: s.Overridden.Thresholds[threshold.Key],
		})
	}
	return resp
}
