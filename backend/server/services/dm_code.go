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

package services

import (
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/domainlayer/code"
)

// GetRepos returns every repo, newest id first.
func GetRepos() ([]*code.Repo, int64, errors.Error) {
	repos := make([]*code.Repo, 0)
	err := db.All(&repos, dal.Orderby("id DESC"))
	return repos, int64(len(repos)), err
}

// repoReader is what GetReposOfProjects reads. dal.Dal satisfies it.
type repoReader interface {
	All(dst interface{}, clauses ...dal.Clause) errors.Error
}

var _ repoReader = (dal.Dal)(nil)

// GetReposOfProjects returns the repos that belong to the named projects through project_mapping, newest id first,
// read from db. An empty list of names returns no repos.
func GetReposOfProjects(db repoReader, projectNames []string) ([]*code.Repo, int64, errors.Error) {
	repos := make([]*code.Repo, 0)
	if len(projectNames) == 0 {
		return repos, 0, nil
	}
	err := db.All(&repos,
		dal.Where("id IN (SELECT pm.row_id FROM project_mapping pm WHERE pm.project_name IN ? AND pm.table = 'repos')", projectNames),
		dal.Orderby("id DESC"),
	)
	return repos, int64(len(repos)), err
}
