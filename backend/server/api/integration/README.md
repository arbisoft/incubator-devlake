<!--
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
-->
# Integration Service endpoints

These routes serve the Integration Service. They are reachable only through `/rest/...` with a DevLake API key. The
Swagger annotations on the handlers in `handlers.go` list every parameter and status.

## GitHub stats: `GET /rest/stats/{email}/github`

The window is `tf`, `since=joining`, or `from` and `to`. A window is at most 366 days (`utils.MaxRange`), so a caller
that needs a longer period calls once per slice and adds the answers.

Most fields add up across slices. Three are distinct counts and do not: `contributors` in each `byRepo` and `byTeam`
entry, `pullRequestsWithCommits` and `pullRequestsReviewed`. A person who commits in two slices counts once in each, so
adding the slices counts them twice. Ask for the ids to merge them correctly.

### `include_ids`

| Value | Result |
|---|---|
| absent, empty or `false` | The response is the same as without the parameter. No id field is present. |
| `true` | The response adds the id lists below. |
| anything else, for example `yes` or `TRUE` | `400 Bad Input`. |

With `include_ids=true`:

- Every `byRepo` and `byTeam` entry has `contributorIds`. Its length is that entry's `contributors`. It lists the
  distinct lowercased commit author emails of the entry, leaving out merge commits. A group with no commits has `[]`.
- The top level has `pullRequestsWithCommitsIds` and `pullRequestsReviewedIds`. Their lengths are
  `pullRequestsWithCommits` and `pullRequestsReviewed`. A pull request is identified by its URL, or by its id when it has
  no URL, so the same pull request collected under two connections has one id.
- Every list is sorted and has no repeats. The fields are left out of the JSON when `include_ids` is not `true`.

To count a contributor or pull request over several slices, take the union of the slices' id lists and use its size.

### How an id is made

An id is a one-way hash, in lowercase hex. It can't be turned back into the email or URL, and no raw email or URL is in
the output. The same author or pull request has the same id in every window and for every `{email}`.

- With `INTEGRATION_ID_HASH_KEY` set, the id is `HMAC-SHA256(key, value)`. Without the key, nobody can check a guessed
  email against an id.
- Without the key, the id is `SHA-256(value)`. Anyone can compute that for a guessed email, so set a key wherever the
  ids leave a trusted network. DevLake logs a warning at startup when the key is empty.
- The key is read once at startup. Changing it gives every author and pull request a new id, so do not change it while a
  caller still holds ids from before. Run every DevLake instance that serves the same caller with the same key.

Ids are never written to logs.
