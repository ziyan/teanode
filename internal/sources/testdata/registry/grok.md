---
name: grok
description: Conversations with Grok, read from local session updates with jq.
requires: [jq]

settings:
  - name: path
    description: Grok's folder on this computer
    type: path
    default: "~/.grok"
  - name: exclude
    description: Skip working directories matching this regular expression and sessions with no known directory when set
    type: string
    default: ""

lookups:
  summaries:
    files: {in: "{{settings.path}}", match: "sessions/*/*/summary.json"}
    key: "{{item.directory}}"

containers:
  - files: {in: "{{settings.path}}", match: "sessions/*/*/updates.jsonl"}
    name: "{{item.path}}"
    fields:
      absolute: "{{item.absolute}}"
      summary: "{{lookup.summaries[item.directory].absolute | or '/dev/null'}}"
      modifiedAt: "{{item.modifiedAt}}"
      summaryModifiedAt: "{{lookup.summaries[item.directory].modifiedAt | or item.modifiedAt}}"
    gone: keep

records:
  - command:
      - jq
      - -Rnc
      - --rawfile
      - summary
      - "{{container.summary}}"
      - --arg
      - exclude
      - "({{settings.exclude}})"
      - |
        (($summary | fromjson? | objects) // {}) as $meta
        | ($meta["info"].cwd // "") as $directory
        | select($exclude == "()" or ($directory != "" and ($directory | test($exclude) | not)))
        | [inputs | fromjson? | objects | select(.method == "session/update")
           | .params.update as $update
           | select($update.sessionUpdate == "user_message_chunk" or $update.sessionUpdate == "agent_message_chunk")
           | select($update.content.type == "text" and ($update.content.text | type == "string"))
           | select($update.content.text | test("\\S"))
           | {id: "line-\(input_line_number)", at: (.timestamp_us / 1000000 | floor | todateiso8601),
              author: (if $update.sessionUpdate == "user_message_chunk" then "@you" else "Grok" end),
              text: $update.content.text}] as $posts
        | ([$posts[] | select(.author == "@you") | .text] | first // "Grok" | gsub("\\s+"; " ") | .[0:60]) as $title
        | $posts[] + {channel: $title, directory: $directory, branch: ($meta.head_branch // "")}
      - "{{container.absolute}}"
    parse: jsonl
    since: {first: "2000-01-01T00:00:00Z", unchangedWhen: "{{container.modifiedAt}} <= {{pass.since}} && {{container.summaryModifiedAt}} <= {{pass.since}}"}
    record:
      id: "{{item.id}}"
      kind: chat
      channel: "{{item.channel}}"
      at: "{{item.at}}"
      modifiedAt: "{{container.modifiedAt}}"
      author: "{{item.author}}"
      text: "{{item.text}}"
    metadata:
      assistant: Grok
      directory: "{{item.directory}}"
      branch: "{{item.branch}}"
---

# Grok

Enable this source to search past conversations and include them in the journal.
It keeps requests and visible replies, omitting thoughts and tool traffic.
Without a session summary the directory is unknown. Setting an exclusion skips
such sessions too. Deleting a transcript leaves the indexed copy in place.
Subagents are not shown because their relationship to a session is unverified.
