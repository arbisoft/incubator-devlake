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
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/apache/incubator-devlake/core/errors"
)

// ByName finds the project from the URL parameter param, for example "projectName".
func ByName(param string) Resolver {
	return func(c *gin.Context) (string, errors.Error) { return c.Param(param), nil }
}

// ByBlueprint finds the project of the blueprint whose id is in the URL parameter param.
func (g *Guard) ByBlueprint(param string) Resolver {
	return func(c *gin.Context) (string, errors.Error) {
		id, ok := parseID(c.Param(param))
		if !ok {
			return "", nil
		}
		return g.owners.BlueprintProject(id)
	}
}

// ByPipeline finds the project of the pipeline whose id is in the URL parameter param, through its blueprint.
func (g *Guard) ByPipeline(param string) Resolver {
	return func(c *gin.Context) (string, errors.Error) {
		id, ok := parseID(c.Param(param))
		if !ok {
			return "", nil
		}
		return g.owners.PipelineProject(id)
	}
}

// ByTask finds the project of the task whose id is in the URL parameter param, through its pipeline.
func (g *Guard) ByTask(param string) Resolver {
	return func(c *gin.Context) (string, errors.Error) {
		id, ok := parseID(c.Param(param))
		if !ok {
			return "", nil
		}
		return g.owners.TaskProject(id)
	}
}

// ByBodyProject finds the project from the projectName field of a JSON body.
func ByBodyProject() Resolver {
	return func(c *gin.Context) (string, errors.Error) {
		var body struct {
			ProjectName string `json:"projectName"`
		}
		if err := peekJSON(c, &body); err != nil {
			return "", nil
		}
		return body.ProjectName, nil
	}
}

// ByBodyBlueprint finds the project of the blueprint named by the blueprintId field of a JSON body. A body without
// one names no project.
func (g *Guard) ByBodyBlueprint() Resolver {
	return func(c *gin.Context) (string, errors.Error) {
		var body struct {
			BlueprintId uint64 `json:"blueprintId"`
		}
		if err := peekJSON(c, &body); err != nil || body.BlueprintId == 0 {
			return "", nil
		}
		return g.owners.BlueprintProject(body.BlueprintId)
	}
}

func parseID(raw string) (uint64, bool) {
	id, err := strconv.ParseUint(raw, 10, 64)
	return id, err == nil
}

// peekJSON decodes the request body into out and puts the body back, so the handler can read it again. A body that
// is missing, too large or not JSON is an error, and the caller treats it as naming nothing.
func peekJSON(c *gin.Context, out interface{}) error {
	if c.Request.Body == nil {
		return io.EOF
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxPeekedBody))
	if err != nil {
		return err
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	return json.Unmarshal(raw, out)
}
