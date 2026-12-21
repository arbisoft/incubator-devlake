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
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // zone lookups must work without OS zone files
	"unicode"
	"unicode/utf8"

	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/plugins/insights/models"
)

const (
	DefaultTimezone = "Asia/Karachi"

	maxProductionEnvironments = 20
	maxEnvironmentLength      = 64
	localTimezone             = "Local"
)

var defaultProductionEnvironments = []string{"prod"}

type ProjectSettings struct {
	Timezone               string
	ProductionEnvironments []string
}

// StoredSettings is a project's settings plus where they came from.
type StoredSettings struct {
	Settings  ProjectSettings
	IsDefault bool
	UpdatedBy string
	UpdatedAt *time.Time
}

type ProjectSettingsStore struct{ db dal.Dal }

func NewProjectSettingsStore(db dal.Dal) (*ProjectSettingsStore, errors.Error) {
	if db == nil {
		return nil, errors.Default.New("project settings store needs a database")
	}
	return &ProjectSettingsStore{db: db}, nil
}

// Get returns the project's row, or the defaults when it has none.
func (s *ProjectSettingsStore) Get(project string) (StoredSettings, errors.Error) {
	var row models.ProjectSetting
	if err := s.db.First(&row, dal.Where("project_name = ?", project)); err != nil {
		if s.db.IsErrorNotFound(err) {
			return StoredSettings{
				Settings:  ProjectSettings{Timezone: DefaultTimezone, ProductionEnvironments: append([]string{}, defaultProductionEnvironments...)},
				IsDefault: true,
			}, nil
		}
		return StoredSettings{}, errors.Default.Wrap(err, "load project settings")
	}
	var envs []string
	if err := json.Unmarshal(row.ProductionEnvironments, &envs); err != nil {
		return StoredSettings{}, errors.Default.Wrap(err, "decode stored production environments")
	}
	updatedAt := row.UpdatedAt
	return StoredSettings{
		Settings:  ProjectSettings{Timezone: row.Timezone, ProductionEnvironments: envs},
		UpdatedBy: row.UpdatedBy,
		UpdatedAt: &updatedAt,
	}, nil
}

func (s *ProjectSettingsStore) Put(project string, settings ProjectSettings, updatedBy string) errors.Error {
	envs, err := json.Marshal(settings.ProductionEnvironments)
	if err != nil {
		return errors.Default.Wrap(err, "encode production environments")
	}
	row := &models.ProjectSetting{
		ProjectName:            project,
		Timezone:               settings.Timezone,
		ProductionEnvironments: envs,
		UpdatedBy:              updatedBy,
	}
	if err := s.db.CreateOrUpdate(row); err != nil {
		return errors.Default.Wrap(err, "store project settings")
	}
	return nil
}

func RenameProjectSettingsInTransaction(tx dal.Transaction, oldName, newName string) errors.Error {
	// core refuses renames onto an existing project, so rows under newName are orphans
	if err := tx.Delete(&models.ProjectSetting{}, dal.Where("project_name = ?", newName)); err != nil {
		return errors.Default.Wrap(err, "clear orphan project settings")
	}
	err := tx.UpdateColumn(&models.ProjectSetting{}, "project_name", newName, dal.Where("project_name = ?", oldName))
	if err != nil {
		return errors.Default.Wrap(err, "rename project settings")
	}
	return nil
}

func DeleteProjectSettingsInTransaction(tx dal.Transaction, projectName string) errors.Error {
	err := tx.Delete(&models.ProjectSetting{}, dal.Where("project_name = ?", projectName))
	if err != nil {
		return errors.Default.Wrap(err, "delete project settings")
	}
	return nil
}

// ValidateProjectSettings returns the normalised settings or a BadInput naming the bad field.
func ValidateProjectSettings(in ProjectSettings) (ProjectSettings, errors.Error) {
	zone := strings.TrimSpace(in.Timezone)
	if _, err := loadZone(zone); err != nil {
		return ProjectSettings{}, err
	}
	envs, err := normaliseEnvironments(in.ProductionEnvironments)
	if err != nil {
		return ProjectSettings{}, err
	}
	return ProjectSettings{Timezone: zone, ProductionEnvironments: envs}, nil
}

func loadZone(zone string) (*time.Location, errors.Error) {
	if zone == "" {
		return nil, errors.BadInput.New("timezone is required")
	}
	if zone == localTimezone {
		return nil, errors.BadInput.New("timezone must be an IANA zone name, not Local")
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, errors.BadInput.New(fmt.Sprintf("timezone %q is not a known IANA zone", zone))
	}
	return loc, nil
}

func normaliseEnvironments(in []string) ([]string, errors.Error) {
	if len(in) < 1 || len(in) > maxProductionEnvironments {
		return nil, errors.BadInput.New(fmt.Sprintf("productionEnvironments needs 1 to %d entries", maxProductionEnvironments))
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		env := strings.ToLower(strings.TrimSpace(raw))
		if n := utf8.RuneCountInString(env); n < 1 || n > maxEnvironmentLength {
			return nil, errors.BadInput.New(fmt.Sprintf("productionEnvironments entries must be 1 to %d characters", maxEnvironmentLength))
		}
		if strings.IndexFunc(env, unicode.IsControl) >= 0 {
			return nil, errors.BadInput.New("productionEnvironments entries must not contain control characters")
		}
		if _, dup := seen[env]; dup {
			continue
		}
		seen[env] = struct{}{}
		out = append(out, env)
	}
	return out, nil
}

// ProductionPattern builds one regular expression matching the environments at the start of a word.
func ProductionPattern(envs []string) string {
	quoted := make([]string, 0, len(envs))
	for _, env := range envs {
		quoted = append(quoted, regexp.QuoteMeta(env))
	}
	return "(^|[^a-z0-9])(?:" + strings.Join(quoted, "|") + ")"
}

// UTCOffsetSeconds is the zone's offset from UTC at the given instant.
func UTCOffsetSeconds(tz string, at time.Time) (int, errors.Error) {
	loc, err := loadZone(strings.TrimSpace(tz))
	if err != nil {
		return 0, err
	}
	_, offset := at.In(loc).Zone()
	return offset, nil
}
