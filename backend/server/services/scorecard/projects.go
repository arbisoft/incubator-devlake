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

package scorecard

import (
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models"
)

// pluckReader is the one DAL method ProjectReader needs. dal.Dal satisfies it.
type pluckReader interface {
	Pluck(column string, dest interface{}, clauses ...dal.Clause) errors.Error
}

var _ pluckReader = (dal.Dal)(nil)

// ProjectReader lists the projects. Every project is a team.
type ProjectReader struct {
	db pluckReader
}

// NewProjectReader returns a reader over db, which must not be nil.
func NewProjectReader(db pluckReader) (*ProjectReader, errors.Error) {
	if db == nil {
		return nil, errors.Default.New("scorecard project reader: nil dependency")
	}
	return &ProjectReader{db: db}, nil
}

// ProjectNames returns the name of every project.
func (r *ProjectReader) ProjectNames() ([]string, errors.Error) {
	var names []string
	if err := r.db.Pluck("name", &names, dal.From(&models.Project{})); err != nil {
		return nil, errors.Default.Wrap(err, "list project names")
	}
	return names, nil
}
