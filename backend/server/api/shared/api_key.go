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

package shared

import (
	"context"
	"net/http"
	"regexp"
)

// restAPIKeyKey is the request-context key of the API key that authenticated a request.
type restAPIKeyKey struct{}

// RestAPIKey is what handlers may know about the API key that authenticated a request.
type RestAPIKey struct {
	Name        string
	AllowedPath string // the regular expression of the paths the key may call
}

// SetRestAPIKey stores the authenticating API key in the request context, where it survives gin's HandleContext
// reroute like the user SetRestAuthUser stores.
func SetRestAPIKey(r *http.Request, key RestAPIKey) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), restAPIKeyKey{}, key))
}

// GetRestAPIKey returns the API key that authenticated this request, and false when none did.
func GetRestAPIKey(r *http.Request) (RestAPIKey, bool) {
	if r == nil {
		return RestAPIKey{}, false
	}
	key, ok := r.Context().Value(restAPIKeyKey{}).(RestAPIKey)
	return key, ok
}

// PathAllowed reports whether an API key's allowed path covers the whole of path. The pattern is anchored at both
// ends, so a pattern such as "/stats/.+" can't also match "/x/stats/y", and "^/(is_valid|stats/.+)$" works as written.
func PathAllowed(allowedPath, path string) (bool, error) {
	return regexp.MatchString("^(?:"+allowedPath+")$", path)
}
