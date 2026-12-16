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
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/apache/incubator-devlake/core/context"
	"github.com/apache/incubator-devlake/core/dal"
	"github.com/apache/incubator-devlake/core/errors"
	"github.com/apache/incubator-devlake/core/models/common"
	"github.com/apache/incubator-devlake/core/plugin"
	serviceHelper "github.com/apache/incubator-devlake/helpers/pluginhelper/services"
	"github.com/apache/incubator-devlake/helpers/srvhelper"
	"github.com/apache/incubator-devlake/server/api/shared"
)

type ScopeRefDoc = serviceHelper.BlueprintProjectPairs

const (
	// scopeConfigIdField is the body field of a scope that names its scope config.
	scopeConfigIdField = "scopeConfigId"
	// foreignScopeConfigMessage answers both another connection's scope config and one that does not exist, so that
	// ids can't be probed.
	foreignScopeConfigMessage = "The scope config does not belong to this connection."
)

type PutScopesReqBody[T any] struct {
	Data []*T `json:"data"`
}

// storedScopeConfig returns the scope config that the stored copy of a scope body has, or 0 when it has none or the
// scope is new.
type storedScopeConfig func(row map[string]interface{}) (uint64, errors.Error)

// scopeConfigOfStored returns the scope config of a scope that was looked up, or 0 when the scope does not exist.
func scopeConfigOfStored[S plugin.ToolLayerScope](scope *S, err errors.Error) (uint64, errors.Error) {
	if err != nil {
		if err.GetType() == errors.NotFound {
			return 0, nil
		}
		return 0, err
	}
	return (*scope).ScopeScopeConfigId(), nil
}

type ScopeDetail[S plugin.ToolLayerScope, SC plugin.ToolLayerScopeConfig] srvhelper.ScopeDetail[S, SC]

type DsScopeApiHelper[C plugin.ToolLayerConnection, S plugin.ToolLayerScope, SC plugin.ToolLayerScopeConfig] struct {
	*ModelApiHelper[S]
	*srvhelper.ScopeSrvHelper[C, S, SC]
}

func NewDsScopeApiHelper[
	C plugin.ToolLayerConnection,
	S plugin.ToolLayerScope,
	SC plugin.ToolLayerScopeConfig](
	basicRes context.BasicRes,
	srvHelper *srvhelper.ScopeSrvHelper[C, S, SC],
	sterilizer func(s S) S,
) *DsScopeApiHelper[C, S, SC] {
	return &DsScopeApiHelper[C, S, SC]{
		ModelApiHelper: NewModelApiHelper[S](basicRes, srvHelper.ModelSrvHelper, []string{"connectionId", "scopeId"}, sterilizer),
		ScopeSrvHelper: srvHelper,
	}
}

func (scopeApi *DsScopeApiHelper[C, S, SC]) GetPage(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	pagination, err := parsePagination[srvhelper.ScopePagination](input)
	if err != nil {
		return nil, errors.BadInput.Wrap(err, "failed to decode pathvars into pagination")
	}
	scopes, count, err := scopeApi.ScopeSrvHelper.GetScopesPage(pagination)
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{
		Body: map[string]interface{}{
			"count":  count,
			"scopes": scopes,
		},
	}, nil
}

func (scopeApi *DsScopeApiHelper[C, S, SC]) GetScopeDetail(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	pkv, err := scopeApi.ExtractPkValues(input)
	if err != nil {
		return nil, err
	}
	scopeDetail, err := scopeApi.ScopeSrvHelper.GetScopeDetail(input.Query.Get("blueprints") == "true", pkv...)
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{
		Body: scopeDetail,
	}, nil
}

func (scopeApi *DsScopeApiHelper[C, S, SC]) GetScopeLatestSyncState(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	pkv, err := scopeApi.ExtractPkValues(input)
	if err != nil {
		return nil, err
	}
	scopeLatestSyncStates, err := scopeApi.ScopeSrvHelper.GetScopeLatestSyncState(pkv...)
	if err != nil {
		return nil, err
	}
	return &plugin.ApiResourceOutput{
		Body: scopeLatestSyncStates,
	}, nil
}

func (scopeApi *DsScopeApiHelper[C, S, SC]) PutMultiple(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	// fix data[].connectionId
	connectionId, err := extractConnectionId(input)
	if err != nil {
		return nil, err
	}
	data, ok := input.Body["data"].([]interface{})
	if !ok {
		return nil, errors.BadInput.New("invalid data")
	}
	rows := make([]map[string]interface{}, len(data))
	for i, row := range data {
		dict, ok := row.(map[string]interface{})
		if !ok {
			return nil, errors.BadInput.New("invalid data row")
		}
		dict["connectionId"] = connectionId
		rows[i] = dict
	}
	// every row, before any is saved
	stored := func(row map[string]interface{}) (uint64, errors.Error) {
		var scope S
		if err := DecodeMapStruct(row, &scope, false); err != nil {
			return 0, errors.BadInput.Wrap(err, "invalid data row")
		}
		return scopeConfigOfStored(scopeApi.ScopeSrvHelper.ModelSrvHelper.FindByPk(connectionId, scope.ScopeId()))
	}
	if err := scopeApi.checkScopeConfigs(connectionId, stored, rows...); err != nil {
		return nil, err
	}
	return scopeApi.ModelApiHelper.PutMultipleCb(input, func(m *S) errors.Error {
		ok := setRawDataOrigin(m, common.RawDataOrigin{
			RawDataTable:  fmt.Sprintf("_raw_%s_scopes", scopeApi.GetPluginName()),
			RawDataParams: plugin.MarshalScopeParams((*m).ScopeParams()),
		})
		if !ok {
			panic("set raw data origin failed")
		}
		return nil
	})
}

// Patch changes one scope. A scopeConfigId in the body must be 0, a scope config of the URL's connection, or the one
// the scope has already.
func (scopeApi *DsScopeApiHelper[C, S, SC]) Patch(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	connectionId, err := extractConnectionId(input)
	if err != nil {
		return nil, err
	}
	stored := func(map[string]interface{}) (uint64, errors.Error) {
		return scopeConfigOfStored(scopeApi.FindByPk(input))
	}
	if err := scopeApi.checkScopeConfigs(connectionId, stored, input.Body); err != nil {
		return nil, err
	}
	return scopeApi.ModelApiHelper.Patch(input)
}

// checkScopeConfigs refuses scope bodies that name a scope config of another connection. It writes each value back as
// the number it checked, so that the decoder can't read it another way ("010" is 8 to it).
func (scopeApi *DsScopeApiHelper[C, S, SC]) checkScopeConfigs(connectionId uint64, stored storedScopeConfig, rows ...map[string]interface{}) errors.Error {
	checked := map[uint64]bool{}
	for _, row := range rows {
		// the decoder matches names ignoring case, so every spelling is checked
		for key, value := range row {
			if !strings.EqualFold(key, scopeConfigIdField) || value == nil {
				continue
			}
			id, ok := toScopeConfigId(value)
			if !ok {
				return errors.BadInput.New("invalid data row")
			}
			row[key] = id
			if id == 0 || checked[id] {
				continue
			}
			if refusal := scopeApi.checkScopeConfig(connectionId, id); refusal != nil {
				if refusal.GetType() != errors.BadInput {
					return refusal
				}
				// older installs have scopes on another connection's config, and sending it back changes nothing
				current, err := stored(row)
				if err != nil {
					return err
				}
				if current != id {
					return refusal
				}
				// true for this scope only, so the id is not remembered as checked
				continue
			}
			checked[id] = true
		}
	}
	return nil
}

func (scopeApi *DsScopeApiHelper[C, S, SC]) checkScopeConfig(connectionId, scopeConfigId uint64) errors.Error {
	var scopeConfig SC
	// a plugin without scope configs has no table to look in
	if _, none := any(scopeConfig).(srvhelper.NoScopeConfig); none {
		return errors.BadInput.New(foreignScopeConfigMessage)
	}
	db := scopeApi.ModelApiHelper.basicRes.GetDal()
	if err := db.First(&scopeConfig, dal.Where("id = ?", scopeConfigId)); err != nil {
		if db.IsErrorNotFound(err) {
			return errors.BadInput.New(foreignScopeConfigMessage)
		}
		return errors.Default.Wrap(err, fmt.Sprintf("look up scope config %d", scopeConfigId))
	}
	if scopeConfig.ScopeConfigConnectionId() != connectionId {
		return errors.BadInput.New(foreignScopeConfigMessage)
	}
	return nil
}

// toScopeConfigId reads a scopeConfigId as it arrives in a body: a JSON number, a string of digits, or an integer that
// a plugin filled in. It reports false for anything that is not a non-negative whole number.
func toScopeConfigId(value interface{}) (uint64, bool) {
	switch v := value.(type) {
	case float64:
		if v < 0 || v > math.MaxInt64 || v != math.Trunc(v) {
			return 0, false
		}
		return uint64(v), true
	case string:
		id, err := strconv.ParseUint(v, 10, 64)
		return id, err == nil
	case int:
		return uint64(v), v >= 0
	case uint:
		return uint64(v), true
	case uint64:
		return v, true
	default:
		return 0, false
	}
}

func (scopeApi *DsScopeApiHelper[C, S, SC]) Delete(input *plugin.ApiResourceInput) (*plugin.ApiResourceOutput, errors.Error) {
	var scope *S
	scope, err := scopeApi.FindByPk(input)
	if err != nil {
		return nil, err
	}
	// time.Sleep(1 * time.Minute) # uncomment this line if you were to verify pipelines get blocked while deleting data
	// check referencing blueprints
	refs, err := scopeApi.ScopeSrvHelper.DeleteScope(scope, input.Query.Get("delete_data_only") == "true")
	if err != nil {
		return &plugin.ApiResourceOutput{Body: &shared.ApiBody{
			Success: false,
			Message: err.Error(),
			Data:    refs,
		}, Status: err.GetType().GetHttpCode()}, err
	}
	return &plugin.ApiResourceOutput{
		Body: scope,
	}, nil
}
