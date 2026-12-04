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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/apache/incubator-devlake/core/errors"
)

func TestNewSeenReaderRejectsNil(t *testing.T) {
	_, err := NewSeenReader(nil)
	assert.NotNil(t, err)
}

func TestSeenReaderLastSeen(t *testing.T) {
	sonarDate := december(10)
	vcsDate := december(18)
	answer := func(dst interface{}, from string) errors.Error {
		rows := dst.(*[]seenRow)
		switch {
		case from == "(\n"+sonarSeenSQL+"\n) q":
			*rows = []seenRow{{ProjectName: "alpha", LastSeen: &sonarDate}, {ProjectName: "beta", LastSeen: &sonarDate}}
		case from == "(\n"+vcsSeenSQL+"\n) q":
			*rows = []seenRow{{ProjectName: "alpha", LastSeen: &vcsDate}, {ProjectName: "gamma", LastSeen: nil}}
		}
		return nil
	}
	fake := &fakeAll{answer: answer}
	reader, err := NewSeenReader(fake)
	require.Nil(t, err)

	got, err := reader.LastSeen()

	require.Nil(t, err)
	assert.Equal(t, map[string]LastSeen{
		"alpha": {CategorySonar: sonarDate, CategoryVCS: vcsDate},
		"beta":  {CategorySonar: sonarDate},
	}, got, "a null date is no data, so a project with only null dates is left out")
	assert.Len(t, fake.froms, len(Categories), "one query per category for all projects, not per project")
}

func TestSeenReaderReturnsReadErrors(t *testing.T) {
	reader, err := NewSeenReader(&fakeAll{answer: func(interface{}, string) errors.Error { return errors.Default.New("db down") }})
	require.Nil(t, err)

	_, err = reader.LastSeen()

	assert.NotNil(t, err)
}

func TestCategoryQueriesCoverEveryCategoryOnce(t *testing.T) {
	var got []Category
	for _, q := range categoryQueries {
		got = append(got, q.category)
		assert.Contains(t, q.sql, "project_name", q.category)
		assert.Contains(t, q.sql, "last_seen", q.category)
	}
	assert.Equal(t, Categories, got)
}
