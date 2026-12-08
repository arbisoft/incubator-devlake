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

package access

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// A nil Service stands for access.Init not having run. Every call that would admit someone refuses with 503.
func TestNilServiceAdmitsNobody(t *testing.T) {
	var s *Service
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	SetIdentity(c, Identity{Issuer: "https://issuer", Subject: "sub", Email: "a@example.com"})

	if principal, err := s.CurrentPrincipal(c); err == nil || err.GetType().GetHttpCode() != http.StatusServiceUnavailable {
		t.Errorf("CurrentPrincipal() = %v, %v, want 503", principal, err)
	}
	if principal, err := s.RequireAdmin(c); err == nil || err.GetType().GetHttpCode() != http.StatusServiceUnavailable {
		t.Errorf("RequireAdmin() = %v, %v, want 503", principal, err)
	}
	if providers, err := s.LinkableOIDCProviders(1); err == nil || err.GetType().GetHttpCode() != http.StatusServiceUnavailable {
		t.Errorf("LinkableOIDCProviders() = %v, %v, want 503", providers, err)
	}
}

func TestNilServiceStillReadsTheStoredPrincipal(t *testing.T) {
	var s *Service
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	SetPrincipal(c, &Principal{UserID: 1, Role: RoleViewer})

	if principal, err := s.CurrentPrincipal(c); err != nil || principal.Role != RoleViewer {
		t.Errorf("CurrentPrincipal() = %v, %v, want the principal already on the request", principal, err)
	}
}
