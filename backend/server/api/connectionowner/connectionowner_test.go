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

package connectionowner

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
)

type fakeStore struct{ owner string }

func (f *fakeStore) GetConnectionOwner(string, uint64) (string, errors.Error) { return f.owner, nil }

func (f *fakeStore) SetConnectionOwner(_ string, _ uint64, projectName string) errors.Error {
	if projectName == "nope" {
		return errors.BadInput.New("project not found: nope")
	}
	f.owner = projectName
	return nil
}

func TestHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const get, put = http.MethodGet, http.MethodPut
	cases := []struct {
		name   string
		method string
		target string
		body   string
		want   int
		answer string
	}{
		{name: "get", method: get, target: "/o/github/1", want: http.StatusOK, answer: `{"projectName":"Mine"}`},
		{name: "get a missing connection", method: get, target: "/o/github/2", want: http.StatusNotFound},
		{name: "get a bad id", method: get, target: "/o/github/x", want: http.StatusNotFound},
		{name: "set", method: put, target: "/o/github/1", body: `{"projectName":"Other"}`, want: http.StatusOK, answer: `{"projectName":"Other"}`},
		{name: "clear", method: put, target: "/o/github/1", body: `{"projectName":""}`, want: http.StatusOK, answer: `{"projectName":""}`},
		{name: "unknown project", method: put, target: "/o/github/1", body: `{"projectName":"nope"}`, want: http.StatusBadRequest},
		{name: "no projectName", method: put, target: "/o/github/1", body: `{}`, want: http.StatusBadRequest},
		{name: "not JSON", method: put, target: "/o/github/1", body: `{`, want: http.StatusBadRequest},
		{name: "claude_otel", method: put, target: "/o/claude_otel/1", body: `{"projectName":"Mine"}`, want: http.StatusBadRequest},
		{name: "set on a missing connection", method: put, target: "/o/github/2", body: `{"projectName":"Mine"}`, want: http.StatusNotFound},
		{name: "a failed lookup", method: get, target: "/o/github/3", want: http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handlers, err := NewHandlers(&fakeStore{owner: "Mine"}, func(_ string, id uint64) (bool, errors.Error) {
				if id == 3 {
					return false, errors.Default.New("db")
				}
				return id == 1, nil
			})
			if err != nil {
				t.Fatalf("NewHandlers() error = %v", err)
			}
			router := gin.New()
			router.GET("/o/:plugin/:connectionId", handlers.Get)
			router.PUT("/o/:plugin/:connectionId", handlers.Put)
			response := httptest.NewRecorder()

			router.ServeHTTP(response, httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body)))

			if response.Code != tc.want {
				t.Fatalf("status = %d body=%s, want %d", response.Code, response.Body.String(), tc.want)
			}
			if tc.answer != "" && response.Body.String() != tc.answer {
				t.Errorf("body = %s, want %s", response.Body.String(), tc.answer)
			}
		})
	}
}

func TestNewHandlersRejectsNil(t *testing.T) {
	if _, err := NewHandlers(nil, nil); err == nil {
		t.Error("NewHandlers(nil, nil) gave no error")
	}
}
