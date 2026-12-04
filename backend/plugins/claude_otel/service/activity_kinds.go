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
	"regexp"
	"strings"
)

// activityKind is the bucket a tool call counts toward in a session slot.
type activityKind string

const (
	activityEdit        activityKind = "edit"
	activityResearch    activityKind = "research"
	activityShellGit    activityKind = "shell_git"
	activityShellTest   activityKind = "shell_test"
	activityShellBuild  activityKind = "shell_build"
	activityShellOther  activityKind = "shell_other"
	activitySubagent    activityKind = "subagent"
	activitySkill       activityKind = "skill"
	activityTicketRead  activityKind = "ticket_read"
	activityTicketWrite activityKind = "ticket_write"
	activityGitHostMCP  activityKind = "git_host_mcp"
	activityBrowserMCP  activityKind = "browser_mcp"
	activityOtherMCP    activityKind = "other_mcp"
	activityOtherTool   activityKind = "other_tool"
)

// toolCall is the part of a tool_result that decides its activityKind.
type toolCall struct {
	toolName       string
	mcpServerName  string
	mcpToolName    string
	bashProgram    string
	bashSubcommand string
}

var (
	activityBrowserServerParts   = []string{"chrome", "browser", "playwright", "puppeteer"}
	activityGitHostServerParts   = []string{"github", "gitlab", "bitbucket"}
	activityGitHostServers       = stringSet("ccd_pr")
	activityTicketServerParts    = []string{"atlassian", "jira", "plane", "linear"}
	activityAzureDevOpsTokens    = stringSet("ado", "azure")
	activityAzureDevOpsRepoTool  = "repo_"
	activityAzureDevOpsWorkTool  = "wit_"
	activityConfluenceToolPart   = "confluence"
	activityTicketWritePrefixes  = []string{"create", "edit", "update", "add", "transition", "delete", "assign", "link", "set", "move", "remove"}
	activityTicketWriteToolNames = stringSet("executewrite", "executedestructive")
	activityMCPToolNameSeparator = "__"
	activityNonAlphanumeric      = regexp.MustCompile(`[^a-z0-9]+`)

	activityEditTools     = stringSet("Edit", "Write", "MultiEdit", "NotebookEdit")
	activityResearchTools = stringSet("Read", "Grep", "Glob", "LS", "WebFetch", "WebSearch")

	activityGitPrograms         = stringSet("git", "gh", "glab")
	activityTestPrograms        = stringSet("pytest", "py.test", "jest", "vitest", "mocha", "playwright", "cypress", "rspec", "phpunit", "tox", "nox", "karma", "ava", "ctest")
	activityTestSubcommands     = stringSet("test", "verify", "run test", "run verify", "jest", "vitest", "mocha", "playwright", "cypress", "pytest")
	activityBuildPrograms       = stringSet("tsc", "webpack", "esbuild", "rollup", "gcc", "g++", "clang", "clang++", "javac", "cmake", "ninja", "msbuild", "xcodebuild")
	activityBuildSubcommands    = stringSet("build", "compile", "package", "install", "ci", "check", "run build", "run compile", "run package", "run install", "run ci", "run check", "tsc", "webpack", "esbuild", "rollup")
	activityMCPToolNamePrefix   = "mcp"
	activityGenericMCPToolName  = "mcp_tool"
	activityMCPToolNamePartsLen = 3
)

// classifyToolCall maps a tool_result to the activityKind it counts toward.
func classifyToolCall(call toolCall) activityKind {
	if server, tool, ok := mcpCall(call); ok {
		return classifyMCPCall(server, tool)
	}
	switch {
	case inSet(activityEditTools, call.toolName):
		return activityEdit
	case inSet(activityResearchTools, call.toolName):
		return activityResearch
	case inSet(subagentToolNames, call.toolName):
		return activitySubagent
	case call.toolName == skillToolName:
		return activitySkill
	case call.toolName == bashToolName:
		return classifyBashCall(call.bashProgram, call.bashSubcommand)
	}
	return activityOtherTool
}

// mcpCall returns the server and tool of an MCP tool call, or false for any other call.
func mcpCall(call toolCall) (string, string, bool) {
	server, tool := call.mcpServerName, call.mcpToolName
	parts := strings.SplitN(call.toolName, activityMCPToolNameSeparator, activityMCPToolNamePartsLen)
	if len(parts) == activityMCPToolNamePartsLen && parts[0] == activityMCPToolNamePrefix {
		if server == "" {
			server = parts[1]
		}
		if tool == "" {
			tool = parts[2]
		}
	} else if tool == "" && call.toolName != activityGenericMCPToolName {
		tool = call.toolName
	}
	return server, tool, server != ""
}

func classifyMCPCall(server, tool string) activityKind {
	server, tool = strings.ToLower(server), strings.ToLower(tool)
	azureDevOps := false
	for _, token := range activityNonAlphanumeric.Split(server, -1) {
		azureDevOps = azureDevOps || inSet(activityAzureDevOpsTokens, token)
	}
	switch {
	case containsAny(server, activityBrowserServerParts):
		return activityBrowserMCP
	case containsAny(server, activityGitHostServerParts), inSet(activityGitHostServers, server),
		azureDevOps && strings.HasPrefix(tool, activityAzureDevOpsRepoTool):
		return activityGitHostMCP
	case azureDevOps && !strings.HasPrefix(tool, activityAzureDevOpsWorkTool):
		return activityOtherMCP
	case containsAny(server, activityTicketServerParts) || azureDevOps:
		// Azure DevOps names its work item tools wit_<verb>_…, so the verb follows the prefix.
		tool = strings.TrimPrefix(tool, activityAzureDevOpsWorkTool)
		if strings.Contains(tool, activityConfluenceToolPart) {
			return activityOtherMCP
		}
		if inSet(activityTicketWriteToolNames, tool) || hasAnyPrefix(tool, activityTicketWritePrefixes) {
			return activityTicketWrite
		}
		return activityTicketRead
	}
	return activityOtherMCP
}

func classifyBashCall(program, subcommand string) activityKind {
	switch {
	case inSet(activityGitPrograms, program):
		return activityShellGit
	case inSet(activityTestPrograms, program), inSet(activityTestSubcommands, subcommand):
		return activityShellTest
	case inSet(activityBuildPrograms, program), inSet(activityBuildSubcommands, subcommand):
		return activityShellBuild
	}
	return activityShellOther
}

func containsAny(value string, parts []string) bool {
	for _, part := range parts {
		if strings.Contains(value, part) {
			return true
		}
	}
	return false
}

func hasAnyPrefix(value string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}
