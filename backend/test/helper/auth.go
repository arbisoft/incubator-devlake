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

package helper

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/apache/incubator-devlake/helpers/apikeyhelper"
	"github.com/stretchr/testify/require"
)

const (
	// e2eSessionSecret signs the e2e server's sessions. It is a test value: production reads its own from the env.
	e2eSessionSecret = "e2e-test-session-secret-not-for-production-use"
	// e2eRateLimitKey keys the local login throttle of the e2e server. It is a test value like e2eSessionSecret.
	e2eRateLimitKey = "e2e-test-local-login-rate-limit-key-not-for-production"
	// e2eAPIKeyPaths lets the e2e client's API key call every route.
	e2eAPIKeyPaths = ".*"
	// e2eAPIKeyType is the type of the e2e client's API key, as a key made in the UI has.
	e2eAPIKeyType = "devlake"
)

// configureAuth gives the e2e server the smallest login setup it starts with. Access management is always on, so
// DevLake needs a session secret and one interactive login method; values already set, in .env for example, stay.
// The auth service reads its tables while the server starts, so the migration runs then instead of waiting to be
// confirmed.
func (d *DevlakeClient) configureAuth() {
	d.cfg.Set("AUTH_ENABLED", true)
	if !d.cfg.GetBool("OIDC_ENABLED") && !d.cfg.GetBool("AUTH_LOCAL_ENABLED") {
		d.cfg.Set("AUTH_LOCAL_ENABLED", true)
	}
	if d.cfg.GetString("SESSION_SECRET") == "" {
		d.cfg.Set("SESSION_SECRET", e2eSessionSecret)
	}
	if d.cfg.GetBool("AUTH_LOCAL_ENABLED") && d.cfg.GetString("AUTH_LOCAL_RATE_LIMIT_KEY") == "" {
		d.cfg.Set("AUTH_LOCAL_RATE_LIMIT_KEY", e2eRateLimitKey)
	}
	d.cfg.Set("FORCE_MIGRATION", true)
}

// signInWithAPIKey creates an API key that may call every route, and makes the client send every request through
// /rest with it. The server answers a request that has neither a session nor a key with 401.
func (d *DevlakeClient) signInWithAPIKey() {
	d.testCtx.Helper()
	keys := apikeyhelper.NewApiKeyHelper(d.basicRes, d.log)
	tx := d.basicRes.GetDal().Begin()
	key, err := keys.Create(tx, nil, fmt.Sprintf("e2e-test-%d", time.Now().UnixNano()), nil, e2eAPIKeyPaths, e2eAPIKeyType, "")
	if err != nil {
		// the create error is the one to report
		_ = tx.Rollback()
		require.NoError(d.testCtx, err)
	}
	require.NoError(d.testCtx, tx.Commit())
	d.Endpoint += "/rest"
	d.authorization = "Bearer " + key.ApiKey
}

// NewRequest builds a request to path on the server, signed in the way the client's own calls are. Tests that send
// requests themselves use it, so they don't need to know how the server checks who is calling.
func (d *DevlakeClient) NewRequest(method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, d.Endpoint+path, body)
	if err != nil {
		return nil, err
	}
	if d.authorization != "" {
		req.Header.Set("Authorization", d.authorization)
	}
	return req, nil
}
