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

package impl

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMakeMetricPluginPipelinePlanV200(t *testing.T) {
	plan, err := Insights{}.MakeMetricPluginPipelinePlanV200("alpha", []byte(`{"ignored":true}`))
	require.NoError(t, err)
	require.Len(t, plan, 1)
	require.Len(t, plan[0], 1)
	task := plan[0][0]
	require.Equal(t, "insights", task.Plugin)
	require.Equal(t, map[string]interface{}{"projectName": "alpha"}, task.Options)
	require.Equal(t, []string{"storeDailyValues"}, task.Subtasks)
}
