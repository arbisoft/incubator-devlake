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

package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/server/api/shared"
	"github.com/gin-gonic/gin"
)

func TestRequireSession(t *testing.T) {
	cases := []struct {
		name     string
		apiKey   bool
		wantCode int
	}{
		{name: "a session passes", wantCode: http.StatusNoContent},
		{name: "an API key is refused", apiKey: true, wantCode: http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			r := gin.New()
			if tc.apiKey {
				r.Use(func(c *gin.Context) {
					c.Request = shared.SetRestAuthUser(c.Request, &common.User{Name: "bot"})
					c.Next()
				})
			}
			reached := false
			r.POST("/x", RequireSession(), func(c *gin.Context) {
				reached = true
				c.Status(http.StatusNoContent)
			})
			resp := httptest.NewRecorder()

			r.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/x", nil))

			if resp.Code != tc.wantCode || reached != (tc.wantCode == http.StatusNoContent) {
				t.Errorf("got %d reached=%v, want %d", resp.Code, reached, tc.wantCode)
			}
		})
	}
}
