#
# Licensed to the Apache Software Foundation (ASF) under one or more
# contributor license agreements.  See the NOTICE file distributed with
# this work for additional information regarding copyright ownership.
# The ASF licenses this file to You under the Apache License, Version 2.0
# (the "License"); you may not use this file except in compliance with
# the License.  You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#

"""Check the Claude dashboards load as classic Grafana JSON and their drill-down links resolve.

usage: check_claude_dashboards.py <dashboards root> <checked folder>

Every dashboard under the checked folder must be classic dashboard JSON (not the v2
resource format), reference the MySQL datasource by name, and link only to dashboards,
panels and variables that exist. Link targets are looked up across the whole root.
Every repos.url in a query must be lowercased and stripped of a trailing / and .git, as the
repository_url columns it is compared with are.

The steps that link a prompt to its pull request and ticket are copied between queries, so
every query that defines candidates must give each shared step it defines the same text as
the others, comments and whitespace aside, and one that defines prompt_work must define all
of them (links is optional). works is compared among the queries with prompt_work and, apart,
among those without it, which build it from commit_prs. In the Claude folder a query must not
have an optimizer hint: Grafana strips SQL comments, so the hint never reaches MySQL. There, a
column hover whose width is set must also open left or right, or Grafana ignores the width.

There, every query of a dashboard that defines candidates or works must also read each stored
WITH step (DISTINCT, GROUP BY, an aggregate, a window, UNION, HAVING or LIMIT) at most once,
counted through the steps MySQL merges. When MySQL's temporary memory is full it moves a step
to disk, and reading that step again fails with error 1146.

They must also name the index of every read of the Claude Code events table: it is far too
large for the other indexes MySQL may pick. They must not start at the prompt's started_at: a
message sent while Claude works moves it, and the prompt's earlier events would be left out.
"""

import collections
import json
import pathlib
import re
import sys

DASHBOARD_LINK = re.compile(r"/d/([A-Za-z0-9_-]+)([^\s\"']*)")
VIEW_PANEL = re.compile(r"[?&]viewPanel=(?:panel-)?(\d+)")
VAR_PARAM = re.compile(r"[?&]var-([A-Za-z0-9_]+)=")
QUERYPARAM_VAR = re.compile(r"\$\{([A-Za-z0-9_]+):queryparam\}")
EVENTS_WITHOUT_INDEX = re.compile(r"\b_tool_claude_code_otel_events\b(?!\s+\w+\s+FORCE INDEX \()")
EVENTS_FROM_START = re.compile(r"\bevent_timestamp\s*(?:BETWEEN|>=?)\s*\w+\.started_at\b", re.IGNORECASE)
# MySQL can lose the login filter of an EXISTS in the ON of an outer join, and then it lets everything through.
OUTER_JOIN_EXISTS = re.compile(r"\bLEFT\s+(?:OUTER\s+)?JOIN\s+\w+\s+(?:AS\s+)?\w+\s+ON\s(?:(?!\b(?:JOIN|WHERE)\b).)*?\bEXISTS\s*\(\s*SELECT", re.IGNORECASE | re.DOTALL)
SQL_COMMENT = re.compile(r"--[^\n]*")
REPOS_ALIAS = re.compile(r"\brepos\s+(?:AS\s+)?(\w+)", re.IGNORECASE)
STORING_WORDS = {"DISTINCT", "GROUP", "OVER", "UNION", "HAVING", "LIMIT", "WINDOW"}
AGGREGATES = {"SUM", "MAX", "MIN", "COUNT", "AVG", "GROUP_CONCAT", "JSON_ARRAYAGG", "JSON_OBJECTAGG"}
NOT_ALIASES = {"where", "join", "on", "left", "right", "inner", "cross", "group", "order", "limit", "using", "as", "set", "from", "select", "and", "or"}
SQL_TOKEN = re.compile(r"'(?:[^'\\]|\\.|'')*'|\"(?:[^\"\\]|\\.)*\"|`[^`]*`|--[^\n]*|/\*.*?\*/|\s+|\w+|.", re.DOTALL)
REQUIRED_STEPS = ("visible_repos", "visible_boards", "session_commits", "candidates", "commit_prs", "work_refs", "work_items", "timeline", "prompt_work", "works")
SHARED_STEPS = REQUIRED_STEPS + ("links",)


def panels(items):
    """Yields every panel, including those nested in collapsed rows."""
    for panel in items:
        yield panel
        yield from panels(panel.get("panels", []))


def links(dashboard):
    """Yields (where, url) for every dashboard, panel and field link."""
    for link in dashboard.get("links", []):
        yield "dashboard link", link.get("url", "")
    for panel in panels(dashboard.get("panels", [])):
        where = f"panel {panel.get('id')} {panel.get('title', '')!r}"
        for link in panel.get("links", []):
            yield where, link.get("url", "")
        config = panel.get("fieldConfig", {})
        for link in config.get("defaults", {}).get("links", []):
            yield where, link.get("url", "")
        for override in config.get("overrides", []):
            for prop in override.get("properties", []):
                if prop.get("id") == "links":
                    for link in prop.get("value") or []:
                        yield where, link.get("url", "")


def hovers_ignoring_width(dashboard):
    """Yields (where, placement) for each column hover whose set width Grafana ignores."""
    for panel in panels(dashboard.get("panels", [])):
        props = collections.defaultdict(dict)  # column -> its overridden properties
        for override in panel.get("fieldConfig", {}).get("overrides", []):
            column = override.get("matcher", {}).get("options")
            if isinstance(column, str):
                props[column].update({p.get("id"): p.get("value") for p in override.get("properties", [])})
        for column in list(props.values()):
            tip = column.get("custom.tooltip.field")
            placement = column.get("custom.tooltip.placement")
            if tip and "custom.width" in props.get(tip, {}) and placement not in ("left", "right"):
                yield f"panel {panel.get('id')} {panel.get('title', '')!r}", placement


def queries(dashboard):
    """Yields (where, sql) for every panel target and templating variable query."""
    for panel in panels(dashboard.get("panels", [])):
        where = f"panel {panel.get('id')} {panel.get('title', '')!r}"
        for target in panel.get("targets", []):
            if isinstance(target.get("rawSql"), str):
                yield where, target["rawSql"]
    for var in dashboard.get("templating", {}).get("list", []):
        query = var.get("query")
        if isinstance(query, dict):
            query = query.get("query")
        if isinstance(query, str):
            yield f"variable {var.get('name')!r}", query


def unnormalized_repos_urls(sql):
    """Yields each repos alias whose .url appears outside the lowercased, suffix-stripped form."""
    sql = SQL_COMMENT.sub("", sql)
    for alias in sorted({m.group(1) for m in REPOS_ALIAS.finditer(sql) if m.group(1).lower() not in NOT_ALIASES}):
        normalized = f"LOWER(REGEXP_REPLACE(REGEXP_REPLACE({alias}.url, '/$', ''), '[.]git$', ''))"
        if len(re.findall(rf"\b{re.escape(alias)}\.url\b", sql)) != sql.count(normalized):
            yield alias


def sql_tokens(sql):
    """Returns the query's tokens, without comments and whitespace."""
    return [t for t in SQL_TOKEN.findall(sql) if not (t.isspace() or t.startswith(("--", "/*")))]


def closing(tokens, start):
    """Returns the index of the parenthesis that closes the one at start."""
    depth = 0
    for end in range(start, len(tokens)):
        depth += (tokens[end] == "(") - (tokens[end] == ")")
        if not depth:
            break
    return end


def shared_steps(sql):
    """Returns the text of each shared WITH step the query defines, without comments and whitespace."""
    tokens = sql_tokens(sql)
    steps = {}
    for start, name in enumerate(tokens[:-2]):
        if name in SHARED_STEPS and tokens[start + 1].upper() == "AS" and tokens[start + 2] == "(":
            steps[name] = " ".join(tokens[start + 2 : closing(tokens, start + 2) + 1])
    return steps


def is_stored(tokens, start, end):
    """Tells whether MySQL stores the step between the parentheses at start and end, rather than merging it."""
    i = start + 1
    while i < end:
        word, after = tokens[i].upper(), tokens[i + 1]
        if word == "(" and after.upper() in ("SELECT", "WITH"):
            i = closing(tokens, i)
        elif word in STORING_WORDS or (word in AGGREGATES and after == "("):
            return True
        i += 1
    return False


def steps_read_twice(sql):
    """Yields each stored WITH step that the query reads more than once."""
    tokens = sql_tokens(sql)
    steps = [
        (tokens[i], i + 2, closing(tokens, i + 2))
        for i in range(1, len(tokens) - 2)
        if tokens[i - 1].upper() in ("WITH", ",") and tokens[i + 1].upper() == "AS" and tokens[i + 2] == "("
    ]
    reads = collections.defaultdict(list)  # step index -> where it is read
    for i, word in enumerate(tokens):
        if word.upper() not in ("FROM", "JOIN"):
            continue
        at = i + 1
        while at < len(tokens):
            # A name means the latest step so called that was defined before it.
            found = [n for n, (name, _, end) in enumerate(steps) if name == tokens[at] and end < at]
            if not found:
                break
            reads[found[-1]].append(at)
            # Go on to the next table of a comma join, with or without an alias before the comma.
            at += 1 if tokens[at + 1 : at + 2] == [","] else 2
            if tokens[at : at + 1] != [","]:
                break
            at += 1
    times = {}  # how often each step's body runs
    for n in reversed(range(len(steps))):
        name, start, end = steps[n]
        total = 0
        for at in reads[n]:
            inside = [m for m, (_, s, e) in enumerate(steps) if s < at < e]
            total += times[inside[-1]] if inside else 1
        stored = is_stored(tokens, start, end)
        times[n] = min(total, 1) if stored else total
        if stored and total > 1:
            yield name


def step_differences(found):
    """Yields an error for each shared step a query lacks or words differently from most other queries."""
    for step in SHARED_STEPS:
        for from_prompts in (True, False) if step == "works" else (None,):
            having = [(name, steps) for name, steps in found if step in steps and from_prompts in (None, "prompt_work" in steps)]
            versions = collections.Counter(steps[step] for _, steps in having)
            for name, steps in having:
                if steps[step] != versions.most_common(1)[0][0]:
                    yield f"{name} defines step {step} differently from the other queries"
    for name, steps in found:
        if "prompt_work" in steps:
            for step in REQUIRED_STEPS:
                if step not in steps:
                    yield f"{name} defines prompt_work without step {step}"


def datasources(node):
    """Yields every datasource reference in the dashboard."""
    if isinstance(node, dict):
        if "datasource" in node:
            yield node["datasource"]
        for value in node.values():
            yield from datasources(value)
    elif isinstance(node, list):
        for value in node:
            yield from datasources(value)


def main(root, checked):
    errors = []
    by_uid = {}
    linking = []
    hint_free = pathlib.Path(root) / "Claude"
    for path in sorted(pathlib.Path(root).rglob("*.json")):
        try:
            dashboard = json.loads(path.read_text(encoding="utf-8"))
        except ValueError as err:
            if path.is_relative_to(checked):
                errors.append(f"{path}: invalid JSON: {err}")
            continue
        if isinstance(dashboard, dict) and dashboard.get("uid"):
            by_uid[dashboard["uid"]] = dashboard

    for path in sorted(pathlib.Path(checked).rglob("*.json")):
        try:
            dashboard = json.loads(path.read_text(encoding="utf-8"))
        except ValueError:
            continue
        if "apiVersion" in dashboard or "spec" in dashboard:
            errors.append(f"{path}: v2 resource format; export it as classic dashboard JSON")
            continue
        if not isinstance(dashboard.get("panels"), list) or not dashboard.get("uid"):
            errors.append(f"{path}: not a classic dashboard (needs uid and panels)")
            continue
        for ref in datasources(dashboard):
            if isinstance(ref, dict) and ref.get("type") == "mysql":
                errors.append(f"{path}: references the MySQL datasource by uid; use \"datasource\": \"mysql\"")
                break
        for where, url in links(dashboard):
            for match in DASHBOARD_LINK.finditer(url):
                uid, rest = match.group(1), match.group(2)
                target = by_uid.get(uid)
                if target is None:
                    errors.append(f"{path}: {where} links to unknown dashboard {uid!r}")
                    continue
                panel_ids = {panel.get("id") for panel in panels(target.get("panels", []))}
                for panel_id in VIEW_PANEL.findall(rest):
                    if int(panel_id) not in panel_ids:
                        errors.append(f"{path}: {where} opens missing panel {panel_id} of {uid!r}")
                names = {var.get("name") for var in target.get("templating", {}).get("list", [])}
                for name in VAR_PARAM.findall(rest) + QUERYPARAM_VAR.findall(rest):
                    if name not in names:
                        errors.append(f"{path}: {where} sets variable {name!r} that {uid!r} does not define")

        if path.is_relative_to(hint_free):
            for where, placement in hovers_ignoring_width(dashboard):
                errors.append(f"{path}: {where} opens its hover {placement}; Grafana ignores the width of a hover unless it opens left or right")

        read_once = path.is_relative_to(hint_free) and any(
            shared_steps(sql).keys() & {"candidates", "works"} for _, sql in queries(dashboard)
        )
        for where, sql in queries(dashboard):
            if read_once:
                for step in steps_read_twice(sql):
                    errors.append(f"{path}: {where} reads stored step {step} more than once; it can fail with error 1146")
                if EVENTS_WITHOUT_INDEX.search(SQL_COMMENT.sub("", sql)):
                    errors.append(f"{path}: {where} reads _tool_claude_code_otel_events without FORCE INDEX")
                if EVENTS_FROM_START.search(SQL_COMMENT.sub("", sql)):
                    errors.append(f"{path}: {where} reads events from started_at on; it misses the ones before a message sent mid-prompt")
            if path.is_relative_to(hint_free) and OUTER_JOIN_EXISTS.search(SQL_COMMENT.sub("", sql)):
                errors.append(f"{path}: {where} has EXISTS in the ON of a LEFT JOIN; use (SELECT 1 ... LIMIT 1) = 1, because MySQL can lose its login filter")
            steps = shared_steps(sql)
            if "candidates" in steps or "prompt_work" in steps:
                linking.append((f"{path}: {where}", steps))
            if path.is_relative_to(hint_free) and "/*+" in SQL_COMMENT.sub("", sql):
                errors.append(f"{path}: {where} has a hint; Grafana strips SQL comments, so this hint never reaches MySQL")
            for alias in unnormalized_repos_urls(sql):
                errors.append(
                    f"{path}: {where} compares repos.url without normalizing it; use "
                    f"LOWER(REGEXP_REPLACE(REGEXP_REPLACE({alias}.url, '/$', ''), '[.]git$', ''))"
                )

    errors.extend(step_differences(linking))
    for error in errors:
        print(error)
    print(f"checked {checked}: {len(errors)} problem(s)")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1], sys.argv[2]))
