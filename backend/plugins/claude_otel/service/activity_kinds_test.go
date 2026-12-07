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

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClassifyToolCall(t *testing.T) {
	mcp := func(server, tool string) toolCall {
		return toolCall{toolName: "mcp_tool", mcpServerName: server, mcpToolName: tool}
	}
	bash := func(program, subcommand string) toolCall {
		return toolCall{toolName: "Bash", bashProgram: program, bashSubcommand: subcommand}
	}
	tests := []struct {
		name string
		call toolCall
		want activityKind
	}{
		{"jira read", mcp("atlassian", "getJiraIssue"), activityTicketRead},
		{"jira create", mcp("claude_ai_Atlassian", "createJiraIssue"), activityTicketWrite},
		{"jira comment", mcp("claude_ai_Atlassian", "addOrEditJiraIssueComment"), activityTicketWrite},
		{"jira transition", mcp("claude_ai_Atlassian", "transitionJiraIssue"), activityTicketWrite},
		{"jira executeWrite", mcp("claude_ai_Atlassian", "executeWrite"), activityTicketWrite},
		{"jira executeDestructive", mcp("atlassian", "executeDestructive"), activityTicketWrite},
		{"confluence read", mcp("claude_ai_Atlassian", "getConfluencePage"), activityOtherMCP},
		{"confluence update", mcp("atlassian-rovo-mcp", "updateConfluencePage"), activityOtherMCP},
		{"plane create", mcp("plane", "create_work_item"), activityTicketWrite},
		{"plane workitem", mcp("plane", "workitem"), activityTicketRead},
		{"plane arbisoft", mcp("plane-arbisoft", "retrieve_work_item_by_identifier"), activityTicketRead},
		{"plane list", mcp("plane", "list_modules"), activityTicketRead},
		{"ado repo", mcp("ado", "repo_pull_request_write"), activityGitHostMCP},
		{"ado work item", mcp("ado", "wit_get_work_item"), activityTicketRead},
		{"ado work item create", mcp("ado", "wit_create_work_item"), activityTicketWrite},
		{"ado work item comment", mcp("azure-devops", "wit_add_work_item_comment"), activityTicketWrite},
		{"ado build is not a ticket", mcp("ado", "build_run_build"), activityOtherMCP},
		{"ado wiki is not a ticket", mcp("ado", "wiki_get_page"), activityOtherMCP},
		{"github", mcp("github", "pull_request_read"), activityGitHostMCP},
		{"gitlab", mcp("gitlab", "list_projects"), activityGitHostMCP},
		{"ccd_pr", mcp("ccd_pr", "get_status"), activityGitHostMCP},
		{"chrome extension", mcp("claude-in-chrome", ""), activityBrowserMCP},
		{"claude browser", mcp("Claude Browser", "tabs"), activityBrowserMCP},
		{"chrome devtools", mcp("chrome-devtools", "click"), activityBrowserMCP},
		{"playwright", mcp("playwright", "browser_click"), activityBrowserMCP},
		{"google drive", mcp("claude_ai_Google_Drive", "search"), activityOtherMCP},
		{"adobe is not azure devops", mcp("adobe-express", "create_design"), activityOtherMCP},
		{"planetscale list_databases is not a known server", mcp("planetscale", "list_databases"), activityOtherMCP},
		{"planetscale create_branch is not a known server", mcp("planetscale", "create_branch"), activityOtherMCP},
		{"airplane get_task is not a known server", mcp("airplane", "get_task"), activityOtherMCP},
		{"browserstack run_tests is not a known server", mcp("browserstack", "run_tests"), activityOtherMCP},
		{"linearb get_metrics is not a known server", mcp("linearb", "get_metrics"), activityOtherMCP},
		{"gitlabber list_repos is not a known server", mcp("gitlabber", "list_repos"), activityOtherMCP},
		{"mcp tool name form", toolCall{toolName: "mcp__linear__create_issue"}, activityTicketWrite},
		{"mcp tool name form github", toolCall{toolName: "mcp__github__get_file"}, activityGitHostMCP},
		{"server without tool", toolCall{toolName: "mcp_tool", mcpServerName: "memory"}, activityOtherMCP},
		{"bash git", bash("git", ""), activityShellGit},
		{"bash gh", bash("gh", ""), activityShellGit},
		{"bash npm run test", bash("npm", "run test"), activityShellTest},
		{"bash go test", bash("go", "test"), activityShellTest},
		{"bash jest runner", bash("npx", "jest"), activityShellTest},
		{"bash go build", bash("go", "build"), activityShellBuild},
		{"bash npm run build", bash("npm", "run build"), activityShellBuild},
		{"bash tsc runner", bash("npx", "tsc"), activityShellBuild},
		{"bash go without subcommand", bash("go", ""), activityShellOther},
		{"bash pytest", bash("pytest", ""), activityShellTest},
		{"bash tsc", bash("tsc", ""), activityShellBuild},
		{"bash ls", bash("ls", ""), activityShellOther},
		{"edit", toolCall{toolName: "Edit"}, activityEdit},
		{"write", toolCall{toolName: "Write"}, activityEdit},
		{"read", toolCall{toolName: "Read"}, activityResearch},
		{"web search", toolCall{toolName: "WebSearch"}, activityResearch},
		{"agent", toolCall{toolName: "Agent"}, activitySubagent},
		{"task", toolCall{toolName: "Task"}, activitySubagent},
		{"skill", toolCall{toolName: "Skill"}, activitySkill},
		{"tool search", toolCall{toolName: "ToolSearch"}, activityOtherTool},
		{"empty", toolCall{}, activityOtherTool},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, classifyToolCall(test.call))
		})
	}
}
