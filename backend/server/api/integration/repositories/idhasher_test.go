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

package repositories

import (
	"regexp"
	"strings"
	"testing"
)

func TestIDHasher(t *testing.T) {
	const email = "abc@arbisoft.com"
	tests := []struct {
		name string
		key  string
		in   string
		want string
	}{
		{"no key is plain SHA-256", "", email, "a9ee50cb760f90babd7bc5a99d9960d6d04aad643f5a66d314271854c1473c89"},
		{"a key is HMAC-SHA256", "secret-key", email, "8fe3941ec6e0310fe7ad3cb535f8c12cdb242c1edb25ab17c0cea644b080ca71"},
		{"empty value still has an id", "", "", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := NewIDHasher(tc.key).Hash(tc.in); got != tc.want {
				t.Errorf("NewIDHasher(%q).Hash(%q) = %q, want %q", tc.key, tc.in, got, tc.want)
			}
		})
	}
}

func TestIDHasherIsStableAndOneWay(t *testing.T) {
	hex := regexp.MustCompile(`^[0-9a-f]{64}$`)
	h := NewIDHasher("secret-key")
	const email = "someone@example.invalid"

	first, second := h.Hash(email), h.Hash(email)

	if first != second {
		t.Errorf("Hash() twice = %q and %q, want the same id", first, second)
	}
	if !hex.MatchString(first) {
		t.Errorf("Hash() = %q, want 64 lowercase hex digits", first)
	}
	if strings.Contains(first, "someone") || h.Hash("a") == h.Hash("b") {
		t.Errorf("Hash() leaks the input or collides: %q", first)
	}
	if NewIDHasher("other-key").Hash(email) == first {
		t.Error("two keys give the same id, want different ids")
	}
}
