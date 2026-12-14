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
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/log"
	"github.com/apache/incubator-devlake/plugins/insights/models"
)

const keySeparator = "\x00"

type BoundArgs struct {
	named []interface{}
	key   string
}

func (a BoundArgs) Named() []interface{} { return a.named }

func (a BoundArgs) Key() string { return a.key }

// ServerValues are the values the server binds itself, not the caller.
type ServerValues struct {
	Now      time.Time        // already rounded by the caller
	Project  string           // the one project, when settings are used
	Settings *ProjectSettings // nil unless the SQL uses settings
	Logger   log.Logger
}

func Bind(spec Spec, params map[string]string, projects []string, server ServerValues) (BoundArgs, errors.Error) {
	declared := make(map[string]struct{}, len(spec.Params))
	for _, param := range spec.Params {
		declared[param.Name] = struct{}{}
	}
	unknown := make([]string, 0)
	for name := range params {
		if _, ok := declared[name]; !ok {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return BoundArgs{}, errors.BadInput.New(fmt.Sprintf("unknown parameter %q", unknown[0]))
	}

	values := make(map[string]interface{}, len(spec.Params))
	canonicals := make(map[string]string, len(spec.Params))
	for _, param := range spec.Params {
		raw := params[param.Name]
		if raw == "" {
			return BoundArgs{}, errors.BadInput.New(fmt.Sprintf("parameter %q is required", param.Name))
		}
		value, canonical, err := bindValue(param, raw)
		if err != nil {
			return BoundArgs{}, err
		}
		values[param.Name] = value
		canonicals[param.Name] = canonical
	}
	if spec.Range != nil {
		if err := snapRange(spec.Range, values, canonicals); err != nil {
			return BoundArgs{}, err
		}
	}

	named := make([]interface{}, 0, len(spec.Params)+1)
	keyParts := make([]string, 0, len(spec.Params))
	for _, param := range spec.Params {
		named = append(named, sql.Named(param.Name, values[param.Name]))
		keyParts = append(keyParts, param.Name+"="+canonicals[param.Name])
	}
	sort.Strings(keyParts)

	used := usedParams(spec.SQL)
	now := server.Now.UTC()
	if _, ok := used[nowParam]; ok {
		named = append(named, sql.Named(nowParam, now))
	}
	if _, ok := used[nowParam]; ok || spec.PresentWindow > 0 {
		keyParts = append(keyParts, "@now="+now.Format(time.RFC3339))
	}
	if spec.PresentWindow > 0 {
		named = append(named, presentWindowArgs(used, now, spec.PresentWindow)...)
	}
	if usesSettings(used) {
		if server.Settings == nil && len(projects) > 0 {
			return BoundArgs{}, errors.Default.New("query needs project settings")
		}
		if server.Settings != nil {
			named = append(named, settingArgs(server.Logger, server.Project, *server.Settings, server.Now, used)...)
			keyParts = append(keyParts, "@settings="+settingsHash(*server.Settings))
		}
	}

	sortedProjects := append([]string{}, projects...)
	sort.Strings(sortedProjects)
	named = append(named, sql.Named(projectsParam, projects))

	parts := append([]string{string(spec.ID)}, keyParts...)
	parts = append(parts, sortedProjects...)
	return BoundArgs{named: named, key: strings.Join(parts, keySeparator)}, nil
}

// presentWindowArgs binds @from and @to to the window that ends at now, for the ones the SQL uses.
func presentWindowArgs(used map[string]struct{}, now time.Time, window time.Duration) []interface{} {
	args := make([]interface{}, 0, 2)
	if _, ok := used[toParam]; ok {
		args = append(args, sql.Named(toParam, now))
	}
	if _, ok := used[fromParam]; ok {
		args = append(args, sql.Named(fromParam, now.Add(-window)))
	}
	return args
}

// snapRange validates the requested range, then widens it to whole buckets when the rule has a bucket.
func snapRange(rule *RangeRule, values map[string]interface{}, canonicals map[string]string) errors.Error {
	from, to := values[rule.From].(time.Time), values[rule.To].(time.Time)
	if !from.Before(to) {
		return errors.BadInput.New(fmt.Sprintf("parameter %q must be before %q", rule.From, rule.To))
	}
	if to.Sub(from) > rule.MaxSpan {
		return errors.BadInput.New(fmt.Sprintf("the time range must be at most %d days", int64(rule.MaxSpan/(24*time.Hour))))
	}
	if rule.Bucket == "" {
		return nil
	}
	bucket := models.Bucket(values[rule.Bucket].(string))
	from, to = bucketStart(from, bucket), bucketEnd(to, bucket)
	values[rule.From], canonicals[rule.From] = from, from.Format(time.RFC3339)
	values[rule.To], canonicals[rule.To] = to, to.Format(time.RFC3339)
	return nil
}

func bucketStart(t time.Time, bucket models.Bucket) time.Time {
	t = t.UTC()
	if bucket == models.BucketMonth {
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}

func bucketEnd(t time.Time, bucket models.Bucket) time.Time {
	start := bucketStart(t, bucket)
	if start.Equal(t) {
		return start
	}
	if bucket == models.BucketMonth {
		return start.AddDate(0, 1, 0)
	}
	return start.AddDate(0, 0, 7)
}

func bindValue(param Param, raw string) (interface{}, string, errors.Error) {
	switch param.Kind {
	case ParamTime:
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			parsed, err = time.Parse(time.RFC3339, raw)
		}
		if err != nil {
			return nil, "", errors.BadInput.New(fmt.Sprintf("parameter %q must be a date (YYYY-MM-DD) or an RFC 3339 time", param.Name))
		}
		parsed = parsed.UTC()
		return parsed, parsed.Format(time.RFC3339), nil
	case ParamEnum:
		for _, allowed := range param.Allowed {
			if raw == allowed {
				return raw, raw, nil
			}
		}
		return nil, "", errors.BadInput.New(fmt.Sprintf("parameter %q must be one of: %s", param.Name, strings.Join(param.Allowed, ", ")))
	case ParamInt:
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed < param.Min || parsed > param.Max {
			return nil, "", errors.BadInput.New(fmt.Sprintf("parameter %q must be a whole number between %d and %d", param.Name, param.Min, param.Max))
		}
		return parsed, strconv.FormatInt(parsed, 10), nil
	}
	return nil, "", errors.Default.New(fmt.Sprintf("parameter %q has an unsupported kind", param.Name))
}
