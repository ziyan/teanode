---
name: antigravity
description: Conversations with Antigravity, read from local CLI transcripts with jq.
requires: [jq]

settings:
  - name: path
    description: Antigravity CLI's folder on this computer
    type: path
    default: "~/.gemini/antigravity-cli"
  - name: exclude
    description: Skip transcripts whose relative file path matches this regular expression
    type: string
    default: ""

containers:
  - files: {in: "{{settings.path}}", match: "brain/*/.system_generated/logs/transcript_full.jsonl"}
    name: "{{item.path}}"
    fields: {path: "{{item.path}}", absolute: "{{item.absolute}}", modifiedAt: "{{item.modifiedAt}}"}
    gone: keep

records:
  - command:
      - jq
      - -Rnc
      - --arg
      - file
      - "{{container.path}}"
      - --arg
      - exclude
      - "({{settings.exclude}})"
      - |
        select($exclude == "()" or ($file | test($exclude) | not))
        | [inputs | fromjson? | objects | select(.content | type == "string")
           | if .type == "USER_INPUT" and .source == "USER_EXPLICIT" then
               {author: "@you", text: (.content | capture("^\\s*<USER_REQUEST>(?<request>.*?)</USER_REQUEST>"; "m").request)}
             elif .type == "PLANNER_RESPONSE" and .source == "MODEL" then
               {author: "Antigravity", text: .content}
             else empty end + {id: "line-\(input_line_number)", at: .created_at}
           | .text |= gsub("^\\s+|\\s+$"; "") | select(.text != "")] as $posts
        | ([$posts[] | select(.author == "@you") | .text] | first // "Antigravity" | gsub("\\s+"; " ") | .[0:60]) as $title
        | $posts[] + {channel: $title}
      - "{{container.absolute}}"
    parse: jsonl
    since: {first: "2000-01-01T00:00:00Z", unchangedWhen: "{{container.modifiedAt}} <= {{pass.since}}"}
    record:
      id: "{{item.id}}"
      kind: chat
      channel: "{{item.channel}}"
      at: "{{item.at}}"
      modifiedAt: "{{container.modifiedAt}}"
      author: "{{item.author}}"
      text: "{{item.text}}"
    metadata:
      assistant: Antigravity
---

# Antigravity

Enable this source to search past conversations and include them in the journal.
It keeps explicit requests and visible replies, omitting context, thoughts and
tool traffic. Transcripts do not identify a working directory. Use the relative
path to exclude sessions. Deleting a transcript leaves the indexed copy in place.
Subagents are not shown because their relationship to a session is unverified.
