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

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	gormLogger "gorm.io/gorm/logger"
)

func TestReaderLogLevel(t *testing.T) {
	cases := []struct {
		name  string
		value string
		set   bool
		want  gormLogger.LogLevel
	}{
		{"unset defaults to error", "", false, gormLogger.Error},
		{"silent", "silent", true, gormLogger.Silent},
		{"upper-case warn", "WARN", true, gormLogger.Warn},
		{"info", "info", true, gormLogger.Info},
		{"unknown value defaults to error", "verbose", true, gormLogger.Error},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := viper.New()
			if tc.set {
				cfg.Set("DB_LOGGING_LEVEL", tc.value)
			}
			require.Equal(t, tc.want, readerLogLevel(cfg))
		})
	}
}
