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
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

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

// projectNamesIn reads the list of project names in field of the JSON body.
func projectNamesIn(c *gin.Context, field string) ([]string, error) {
	if c.ContentType() != binding.MIMEJSON {
		return nil, errNotJSON
	}
	var body map[string]json.RawMessage
	if err := peekJSON(c, &body); err != nil {
		return nil, err
	}
	for key, raw := range body {
		if !strings.EqualFold(key, field) {
			continue
		}
		var names []string
		if err := json.Unmarshal(raw, &names); err != nil {
			return nil, err
		}
		return names, nil
	}
	return nil, nil
}

func parseID(raw string) (uint64, bool) {
	id, err := strconv.ParseUint(raw, 10, 64)
	return id, err == nil
}

// errNotJSON reports a request body sent with a Content-Type other than JSON.
var errNotJSON = errors.BadInput.New("the request body is not JSON")

// errAmbiguousKeys reports a JSON object with two keys that differ only in case.
var errAmbiguousKeys = errors.BadInput.New("the JSON body has keys that differ only in case")

// peekJSON decodes the request body into out and puts the body back, so the handler can read it again. A body that
// is missing, too large or not JSON is an error, and the caller treats it as naming nothing.
//
// A body with keys that differ only in case is an error too. encoding/json takes the last of them, but the handlers
// decode with mapstructure, which prefers the key that matches the Go field name exactly. With both keys present,
// this guard and the handler would read different values.
func peekJSON(c *gin.Context, out interface{}) error {
	raw, err := peekBody(c)
	if err != nil {
		return err
	}
	return decodePeeked(raw, out)
}

// PeekJSON decodes the request body into out and puts the body back, with the checks of peekJSON. It is for the
// resolvers that routes build from a plugin's types.
func PeekJSON(c *gin.Context, out interface{}) error { return peekJSON(c, out) }

// peekBody reads the request body and puts it back, so the handler can read it again.
func peekBody(c *gin.Context) ([]byte, error) {
	if c.Request.Body == nil {
		return nil, io.EOF
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxPeekedBody))
	if err != nil {
		return nil, err
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))
	return raw, nil
}

// decodePeeked decodes a body read by peekBody, with the same refusal of keys that differ only in case as peekJSON.
func decodePeeked(raw []byte, out interface{}) error {
	ambiguous, err := hasKeysDifferingInCase(raw)
	if err != nil {
		return err
	}
	if ambiguous {
		return errAmbiguousKeys
	}
	return json.Unmarshal(raw, out)
}

// hasKeysDifferingInCase reports whether any object in the JSON document raw, at any depth, has two keys that are
// equal when case is ignored. Exact duplicates are not reported: every decoder keeps the last of those. Case is
// ignored as encoding/json and mapstructure ignore it, through Unicode simple folding, so "projectNameſ" (long s)
// and "sKip" (Kelvin sign) count as "projectNames" and "skip".
func hasKeysDifferingInCase(raw []byte) (bool, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	// seen maps each key read so far in one object, folded to lower case, to the key as written. Arrays push nil.
	type seen map[string]string
	var stack []seen
	// expectKey is true when the next string token inside the innermost object is a key.
	var expectKey []bool
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		top := len(stack) - 1
		switch v := tok.(type) {
		case json.Delim:
			switch v {
			case '{':
				if top >= 0 && stack[top] != nil {
					expectKey[top] = true
				}
				stack = append(stack, seen{})
				expectKey = append(expectKey, true)
			case '[':
				if top >= 0 && stack[top] != nil {
					expectKey[top] = true
				}
				stack = append(stack, nil)
				expectKey = append(expectKey, false)
			default:
				stack = stack[:top]
				expectKey = expectKey[:top]
				if top-1 >= 0 && stack[top-1] != nil {
					expectKey[top-1] = true
				}
			}
		default:
			if top < 0 || stack[top] == nil {
				continue
			}
			if !expectKey[top] {
				expectKey[top] = true
				continue
			}
			key, _ := v.(string)
			folded := foldKey(key)
			if previous, ok := stack[top][folded]; ok && previous != key {
				return true, nil
			}
			stack[top][folded] = key
			expectKey[top] = false
		}
	}
}

// foldKey returns key with each rune replaced by the smallest rune of its Unicode simple-folding orbit. Two keys fold
// to the same string exactly when strings.EqualFold reports them equal, which is how the decoders match keys to
// fields. strings.ToLower is not enough: it leaves "ſ" (U+017F) and "K" (U+212A) apart from "s" and "k".
func foldKey(key string) string {
	var folded strings.Builder
	folded.Grow(len(key))
	for _, r := range key {
		smallest := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < smallest {
				smallest = next
			}
		}
		folded.WriteRune(smallest)
	}
	return folded.String()
}
