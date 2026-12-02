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
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/domainlayer/ticket"
	"github.com/apache/incubator-devlake/helpers/pluginhelper/api"
	"github.com/apache/incubator-devlake/plugins/jira/models"
	"net/http"
	"strings"
)

func GetTotalPagesFromResponse(res *http.Response, args *api.ApiCollectorArgs) (int, errors.Error) {
	body := &JiraPagination{}
	err := api.UnmarshalResponse(res, body)
	if err != nil {
		return 0, err
	}
	pages := body.Total / args.PageSize
	if body.Total%args.PageSize > 0 {
		pages++
	}
	return pages, nil
}

func getStdStatus(statusKey string) string {
	if statusKey == "done" {
		return ticket.DONE
	} else if statusKey == "new" {
		return ticket.TODO
	} else {
		return ticket.IN_PROGRESS
	}
}

// builtinStatusStdStatus maps Jira's default status names to standard statuses, for statuses deleted from Jira.
var builtinStatusStdStatus = map[string]string{
	"to do":       ticket.TODO,
	"open":        ticket.TODO,
	"reopened":    ticket.TODO,
	"backlog":     ticket.TODO,
	"in progress": ticket.IN_PROGRESS,
	"done":        ticket.DONE,
	"closed":      ticket.DONE,
	"resolved":    ticket.DONE,
}

// resolveChangelogStatus returns the status name and standard status for a changelog status, by ID or by built-in name.
func resolveChangelogStatus(id, name string, statusMap map[string]models.JiraStatus) (string, string, bool) {
	if status, ok := statusMap[id]; ok {
		return status.Name, getStdStatus(status.StatusCategory), true
	}
	if id == "" {
		return "", "", false
	}
	if std, ok := builtinStatusStdStatus[strings.ToLower(strings.TrimSpace(name))]; ok {
		return name, std, true
	}
	return "", "", false
}
