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

type QueryID string

const QueryTokensByModel QueryID = "landing.tokens_by_model"

type Bucket string

const (
	BucketWeek  Bucket = "week"
	BucketMonth Bucket = "month"
)

type ProjectSummary struct {
	Name string `json:"name"`
}

type QueryRequest struct {
	Query    QueryID           `json:"query" mapstructure:"query"`
	Projects []string          `json:"projects" mapstructure:"projects"`
	Params   map[string]string `json:"params" mapstructure:"params"`
}

type Meta struct {
	Cached    bool  `json:"cached"`
	TookMs    int64 `json:"tookMs"`
	Truncated bool  `json:"truncated"`
}

type TokensByModelRow struct {
	Period              string  `json:"period" gorm:"column:period"`
	Model               string  `json:"model" gorm:"column:model"`
	InputTokens         int64   `json:"inputTokens" gorm:"column:input_tokens"`
	OutputTokens        int64   `json:"outputTokens" gorm:"column:output_tokens"`
	CacheReadTokens     int64   `json:"cacheReadTokens" gorm:"column:cache_read_tokens"`
	CacheCreationTokens int64   `json:"cacheCreationTokens" gorm:"column:cache_creation_tokens"`
	CostUsd             float64 `json:"costUsd" gorm:"column:cost_usd"`
}
