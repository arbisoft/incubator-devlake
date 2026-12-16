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
	"database/sql/driver"
	"fmt"
	"time"

	"github.com/apache/incubator-devlake/core/models/common"
)

type DailyValue struct {
	ProjectName string    `gorm:"primaryKey;type:varchar(255)"`
	MetricKey   MetricKey `gorm:"primaryKey;type:varchar(64)"`
	Day         Day       `gorm:"primaryKey;type:date"`
	Value       *float64
	N           int64
	Numerator   *float64
	Denominator *float64
	common.NoPKModel
}

func (DailyValue) TableName() string { return "_tool_insights_daily_values" }

// Day is a calendar date sent to the database as YYYY-MM-DD, whatever the connection's time zone.
type Day struct{ time.Time }

// NewDay returns the UTC calendar date of t.
func NewDay(t time.Time) Day {
	u := t.UTC()
	return Day{time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)}
}

func (d Day) Value() (driver.Value, error) { return d.Time.Format("2006-01-02"), nil }

func (d *Day) Scan(src interface{}) error {
	switch v := src.(type) {
	case time.Time:
		*d = Day{time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC)}
	case []byte:
		return d.parse(string(v))
	case string:
		return d.parse(v)
	case nil:
		*d = Day{}
	default:
		return fmt.Errorf("cannot scan %T into Day", src)
	}
	return nil
}

func (d *Day) parse(s string) error {
	if len(s) > 10 {
		s = s[:10]
	}
	t, err := time.ParseInLocation("2006-01-02", s, time.UTC)
	if err != nil {
		return err
	}
	*d = Day{t}
	return nil
}
