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

package projectguard

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"github.com/apache/incubator-devlake/core/errors"
)

const (
	// CodeWebhookNameReserved is the error code of a non-admin giving a webhook a reserved name.
	CodeWebhookNameReserved    = "WEBHOOK_NAME_RESERVED"
	webhookNameReservedMessage = "Names ending in _deployments are reserved. Choose another name."
	// reservedWebhookSuffix ends the name of the webhook that a push by project name finds or creates.
	reservedWebhookSuffix = "_deployments"
)

// StoredName reads the name of a stored connection. It returns false when the connection does not exist.
type StoredName func(connectionID uint64) (name string, found bool, err errors.Error)

// WebhookName keeps a non-admin from giving a webhook a name ending in _deployments. A push by project name finds its
// webhook by that name, so it would deliver to a webhook the caller chose. Sending back the name the webhook has already
// is not a change. Admins and API keys are not checked. param is the URL parameter that holds the connection id.
func (g *Guard) WebhookName(param string, stored StoredName) gin.HandlerFunc {
	return func(c *gin.Context) {
		if viaAPIKey(c) {
			c.Next()
			return
		}
		principal, ok := g.principal(c)
		if !ok {
			return
		}
		if principal.IsAdmin() {
			c.Next()
			return
		}
		if c.ContentType() != binding.MIMEJSON {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		raw, readErr := peekBody(c)
		if readErr != nil {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		if strings.TrimSpace(string(raw)) == "" {
			c.Next()
			return
		}
		var body struct {
			Name *string `json:"name"`
		}
		if decodePeeked(raw, &body) != nil {
			abort(c, http.StatusBadRequest, bodyNotJSONMessage, "")
			return
		}
		if body.Name == nil || !strings.HasSuffix(strings.ToLower(strings.TrimSpace(*body.Name)), reservedWebhookSuffix) {
			c.Next()
			return
		}
		if id, found := parseID(c.Param(param)); found {
			name, exists, err := stored(id)
			if err != nil {
				unavailable(c, err)
				return
			}
			if exists && name == *body.Name {
				c.Next()
				return
			}
		}
		abort(c, http.StatusBadRequest, webhookNameReservedMessage, CodeWebhookNameReserved)
	}
}
