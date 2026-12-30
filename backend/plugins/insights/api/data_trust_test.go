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

package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	"github.com/apache/incubator-devlake/plugins/insights/models"
	"github.com/apache/incubator-devlake/plugins/insights/service"
	"github.com/stretchr/testify/require"
)

type fakeTrustService struct {
	resp    models.DataTrustResponse
	err     errors.Error
	ctx     context.Context
	caller  service.Caller
	project string
}

func (f *fakeTrustService) DataTrust(ctx context.Context, caller service.Caller, project string) (models.DataTrustResponse, errors.Error) {
	f.ctx, f.caller, f.project = ctx, caller, project
	if f.err != nil {
		return models.DataTrustResponse{}, f.err
	}
	return f.resp, nil
}

func useTrustFake(t *testing.T, f *fakeTrustService) {
	previous := trustSvc
	trustSvc = f
	t.Cleanup(func() { trustSvc = previous })
}

func TestGetDataTrust(t *testing.T) {
	user := &common.User{Email: "dev@example.test"}
	cases := []struct {
		name       string
		err        errors.Error
		wantStatus int
	}{
		{"ok", nil, 200},
		{"out of scope", errors.NotFound.New("project not found"), 404},
		{"bad input", errors.BadInput.New("bad"), 400},
		{"failure", errors.Default.New("boom"), 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeTrustService{resp: models.DataTrustResponse{Project: "alpha"}, err: tc.err}
			useTrustFake(t, fake)
			req, _ := http.NewRequestWithContext(context.WithValue(context.Background(), ctxKey{}, "marker"), http.MethodGet, "/", nil)
			out, err := GetDataTrust(&plugin.ApiResourceInput{Request: req, Params: map[string]string{"project": "alpha"}, User: user, IsCustomerAdmin: true})
			require.Equal(t, "alpha", fake.project)
			require.Same(t, user, fake.caller.User)
			require.True(t, fake.caller.Admin)
			require.Equal(t, "marker", fake.ctx.Value(ctxKey{}))
			if tc.wantStatus != 200 {
				require.Nil(t, out)
				require.Error(t, err)
				require.Equal(t, tc.wantStatus, err.GetType().GetHttpCode())
				return
			}
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, out.Status)
			require.Equal(t, models.DataTrustResponse{Project: "alpha"}, out.Body)
		})
	}
}
