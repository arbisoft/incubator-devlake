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

import "time"

// HealthAxisSetting is one axis weight with its default.
type HealthAxisSetting struct {
	Key           Axis    `json:"key"`
	Weight        float64 `json:"weight"`
	DefaultWeight float64 `json:"defaultWeight"`
	Overridden    bool    `json:"overridden"`
}

// HealthMetricValues are the four scoring values a metric carries.
type HealthMetricValues struct {
	Weight  float64    `json:"weight"`
	Enabled bool       `json:"enabled"`
	Anchors [4]float64 `json:"anchors"`
	MinN    int64      `json:"minN"`
}

// HealthMetricOverridden says which of a metric's values are overridden.
type HealthMetricOverridden struct {
	Weight  bool `json:"weight"`
	Enabled bool `json:"enabled"`
	Anchors bool `json:"anchors"`
	MinN    bool `json:"minN"`
}

type HealthMetricSetting struct {
	Key       MetricKey `json:"key"`
	Axis      Axis      `json:"axis"`
	Label     string    `json:"label"`
	Direction int       `json:"direction"`
	HealthMetricValues
	Defaults   HealthMetricValues     `json:"defaults"`
	Overridden HealthMetricOverridden `json:"overridden"`
}

type HealthGateThreshold struct {
	Key        string  `json:"key"`
	Value      float64 `json:"value"`
	Default    float64 `json:"default"`
	Min        float64 `json:"min"`
	Max        float64 `json:"max"`
	Overridden bool    `json:"overridden"`
}

type HealthSettingsResponse struct {
	Axes           []HealthAxisSetting   `json:"axes"`
	Metrics        []HealthMetricSetting `json:"metrics"`
	GateThresholds []HealthGateThreshold `json:"gateThresholds"`
}

// HealthMetricPatch carries any subset of a metric's four values; nil means leave as is.
type HealthMetricPatch struct {
	Weight  *float64    `json:"weight" mapstructure:"weight"`
	Enabled *bool       `json:"enabled" mapstructure:"enabled"`
	Anchors *[]*float64 `json:"anchors" mapstructure:"anchors"`
	MinN    *float64    `json:"minN" mapstructure:"minN"`
}

// HealthSettingsRequest is the PUT body; every part is optional.
type HealthSettingsRequest struct {
	AxisWeights    map[Axis]*float64               `json:"axisWeights" mapstructure:"axisWeights"`
	Metrics        map[MetricKey]HealthMetricPatch `json:"metrics" mapstructure:"metrics"`
	GateThresholds map[string]*float64             `json:"gateThresholds" mapstructure:"gateThresholds"`
}

// HealthGateOutcome says why a metric is not scored.
type HealthGateOutcome struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

// HealthPeriod is one metric in one period.
type HealthPeriod struct {
	End         time.Time           `json:"end"`
	Value       *float64            `json:"value"`
	N           int64               `json:"n"`
	Numerator   *float64            `json:"numerator"`
	Denominator *float64            `json:"denominator"`
	Extras      map[string]*float64 `json:"extras"`
	Score       *float64            `json:"score"`
	Band        *string             `json:"band"`
	Gate        *HealthGateOutcome  `json:"gate"`
	State       string              `json:"state"`
	Error       string              `json:"error"`
}

type HealthMetric struct {
	Key         MetricKey    `json:"key"`
	Label       string       `json:"label"`
	Unit        string       `json:"unit"`
	Direction   int          `json:"direction"`
	Kind        Kind         `json:"kind"`
	Approximate bool         `json:"approximate"`
	WindowDays  int          `json:"windowDays"`
	Formula     string       `json:"formula"`
	Source      string       `json:"source"`
	MinN        int64        `json:"minN"`
	Current     HealthPeriod `json:"current"`
	Previous    HealthPeriod `json:"previous"`
}

type HealthAxis struct {
	Key               Axis           `json:"key"`
	Label             string         `json:"label"`
	Weight            float64        `json:"weight"`
	Disabled          bool           `json:"disabled"`
	Score             *float64       `json:"score"`
	PreviousScore     *float64       `json:"previousScore"`
	Band              *string        `json:"band"`
	Coverage          float64        `json:"coverage"`
	SuppressedReason  string         `json:"suppressedReason"`
	Incomplete        bool           `json:"incomplete"`
	Change            *float64       `json:"change"`
	ComparableMetrics []MetricKey    `json:"comparableMetrics"`
	Metrics           []HealthMetric `json:"metrics"`
}

type HealthOverall struct {
	Score            *float64 `json:"score"`
	Change           *float64 `json:"change"`
	AxesScored       int      `json:"axesScored"`
	SuppressedReason string   `json:"suppressedReason"`
}

// HealthLastRun is how the project's latest finished pipeline ended.
type HealthLastRun struct {
	FinishedAt time.Time `json:"finishedAt"`
	Status     string    `json:"status"`
}

type HealthWindow struct {
	End  time.Time `json:"end"`
	AsOf *string   `json:"asOf"`
}

type HealthResponse struct {
	Project    string         `json:"project"`
	ComputedAt time.Time      `json:"computedAt"`
	TookMs     int64          `json:"tookMs"`
	Cached     bool           `json:"cached"`
	Refreshing bool           `json:"refreshing"`
	LastRun    *HealthLastRun `json:"lastRun"`
	Window     HealthWindow   `json:"window"`
	Liveness   string         `json:"liveness"`
	Target     float64        `json:"target"`
	Overall    *HealthOverall `json:"overall"`
	Axes       []HealthAxis   `json:"axes"`
}

type TrendMetric struct {
	Key   MetricKey          `json:"key"`
	Value *float64           `json:"value"`
	N     int64              `json:"n"`
	Score *float64           `json:"score"`
	Band  *string            `json:"band"`
	Gate  *HealthGateOutcome `json:"gate"`
	State string             `json:"state"`
	Error string             `json:"error"`
}

type TrendPoint struct {
	End              time.Time     `json:"end"`
	Score            *float64      `json:"score"`
	Band             *string       `json:"band"`
	Coverage         float64       `json:"coverage"`
	SuppressedReason string        `json:"suppressedReason"`
	Incomplete       bool          `json:"incomplete"`
	Metrics          []TrendMetric `json:"metrics"`
}

type TrendResponse struct {
	Project    string         `json:"project"`
	Axis       Axis           `json:"axis"`
	ComputedAt time.Time      `json:"computedAt"`
	TookMs     int64          `json:"tookMs"`
	Refreshing bool           `json:"refreshing"`
	LastRun    *HealthLastRun `json:"lastRun"`
	Points     []TrendPoint   `json:"points"`
}
