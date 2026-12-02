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

package tasks

import (
	"testing"

	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/plugins/jira/models"
	"github.com/stretchr/testify/assert"
)

func TestResolveChangelogStatus(t *testing.T) {
	statusMap := map[string]models.JiraStatus{
		"3": {ID: "3", Name: "In Development", StatusCategory: "indeterminate"},
	}
	tests := []struct {
		name     string
		id       string
		status   string
		wantName string
		wantStd  string
		wantOk   bool
	}{
		{"known id wins over name", "3", "Done", "In Development", ticket.IN_PROGRESS, true},
		{"unknown id built-in in progress", "999", "In Progress", "In Progress", ticket.IN_PROGRESS, true},
		{"unknown id name is trimmed and case-insensitive", "999", "  in progress ", "  in progress ", ticket.IN_PROGRESS, true},
		{"unknown id built-in closed", "999", "Closed", "Closed", ticket.DONE, true},
		{"unknown id built-in open", "999", "Open", "Open", ticket.TODO, true},
		{"unknown id custom name", "999", "Ready for Dev", "", "", false},
		{"empty id", "", "Done", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, std, ok := resolveChangelogStatus(tt.id, tt.status, statusMap)
			assert.Equal(t, tt.wantName, name)
			assert.Equal(t, tt.wantStd, std)
			assert.Equal(t, tt.wantOk, ok)
		})
	}
}
