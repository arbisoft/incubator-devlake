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
	"embed"
	"time"

	"github.com/apache/incubator-devlake/plugins/insights/models"
)

//go:embed sql
var sqlFiles embed.FS

func mustSQL(path string) string {
	content, err := sqlFiles.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return string(content)
}

func DefaultQueries() []Runner {
	return []Runner{
		DefineQuery[models.TokensByModelRow](Spec{
			ID:  models.QueryTokensByModel,
			SQL: mustSQL("sql/landing/tokens_by_model.sql"),
			Params: []Param{
				TimeParam("from"),
				TimeParam("to"),
				EnumParam("bucket", string(models.BucketWeek), string(models.BucketMonth)),
			},
			Range:    &RangeRule{From: "from", To: "to", Bucket: "bucket", MaxSpan: 366 * 24 * time.Hour},
			CacheTTL: 5 * time.Minute,
			MaxRows:  2000,
		}),
	}
}
