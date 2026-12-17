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
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// IDHasher turns a contributor email or a pull request key into an opaque id. The id is a one-way function of the
// value, so it can't be reversed to the email or URL, and it is the same for the same value in every request, so a
// caller can union the ids of several windows.
//
// With a key, the id is HMAC-SHA256 of the value under that key, in lowercase hex. An attacker who sees the ids but
// not the key can't confirm a guessed email. Without a key, the id is the plain SHA-256 in lowercase hex, which anyone
// can compute for a guessed email. Configure a key wherever the ids leave a trusted network.
//
// The key is copied when the hasher is built and never changes, so the ids of one request, and of every request,
// come from one key. An IDHasher is safe for concurrent use.
type IDHasher struct {
	key []byte
}

// NewIDHasher returns a hasher that uses HMAC-SHA256 under key, or plain SHA-256 when key is empty.
func NewIDHasher(key string) *IDHasher {
	return &IDHasher{key: []byte(key)}
}

// Hash returns the lowercase hex id of value.
func (h *IDHasher) Hash(value string) string {
	if len(h.key) == 0 {
		sum := sha256.Sum256([]byte(value))
		return hex.EncodeToString(sum[:])
	}
	mac := hmac.New(sha256.New, h.key)
	// hash.Hash.Write never returns an error.
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}
