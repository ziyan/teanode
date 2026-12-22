---
name: confluence-api
description: A Confluence Cloud site's pages, blog posts and comments, read with its web API and an API token of the person's own, each one's text as it is stored.
runs: [computer, server]
# The site counts calls; a steady pace stays well under it.
pace: 100ms

settings:
  - name: domain
    description: the site's own domain, without https:// or a path
    type: string
    pattern: "^[a-z0-9][a-z0-9.-]*\\.[a-z]{2,}$"
  - name: email
    description: the email address the API token belongs to
    type: string
    pattern: "^[^ @]+@[^ @]+$"
  - name: spaces
    description: the spaces read, by key; empty reads the whole site
    type: array
    items: {type: string, pattern: "^[A-Za-z0-9~][A-Za-z0-9_-]*$"}
    default: []

secrets:
  - key: apiToken
    description: an API token made in the Atlassian account of the email above
    scope: person

authenticationProfiles:
  site:
    type: basic
    username: "{{settings.email}}"
    password: "{{secret:apiToken}}"

containers:
  # Each space is a container, so a space's pages are read and kept
  # together and a site of any size is never held at once. The API pages
  # the list of spaces by giving the next page's address, from the root of
  # the site: read against _links.base it would name /wiki twice.
  - request:
      url: "https://{{settings.domain}}/wiki/api/v2/spaces?limit=250"
      auth: site
    parse: {json: {items: results}}
    paging: {link: {field: _links.next}}
    skip: "!({{settings.spaces | empty}} || {{item.key}} in {{settings.spaces}})"
    name: "{{item.key}}.jsonl"
    fields: {space: "{{item.key}}", spaceName: "{{item.name}}"}

records:
  # A space's pages and blog posts, listed without their bodies and paged
  # to the end; a body is fetched only when its version changed, and kept.
  - each: [page, blogpost]
    request:
      # The query, escaped by hand around what varies: type = <kind> and
      # space = "<key>".
      url: "https://{{settings.domain}}/wiki/rest/api/content/search?limit=100&expand=version,history&cql=type%20%3D%20{{each}}%20and%20space%20%3D%20%22{{container.space | query-escape}}%22"
      auth: site
    parse: {json: {items: results}}
    paging: {link: {field: _links.next, base: _links.base}}
    detail:
      request:
        url: "https://{{settings.domain}}/wiki/api/v2/{{each}}s/{{item.id}}?body-format=storage"
        auth: site
      parse: json
      text: "{{detail.body.storage.value | html-text}}"
    record:
      id: "confluence:{{each}}:{{item.id}}"
      kind: "{{each}}"
      title: "{{item.title}}"
      url: "https://{{settings.domain}}/wiki{{item._links.webui}}"
      at: "{{item.history.createdDate}}"
      modifiedAt: "{{item.version.when}}"
      author: "{{item.version.by.displayName | or item.history.createdBy.displayName}}"
      channel: "{{container.spaceName}}"
      version: "{{item.version.number}}"
      private: true
      text: "{{item.title}}\n\n{{detail.text}}"

  # The comments, the same way.
  - each: [comment]
    request:
      # The query, escaped by hand around what varies: type = <kind> and
      # space = "<key>".
      url: "https://{{settings.domain}}/wiki/rest/api/content/search?limit=100&expand=version,history,extensions&cql=type%20%3D%20{{each}}%20and%20space%20%3D%20%22{{container.space | query-escape}}%22"
      auth: site
    parse: {json: {items: results}}
    paging: {link: {field: _links.next, base: _links.base}}
    # A comment's body is at one address where it stands under the content
    # and at another where it stands inside the text, and not found at the
    # wrong one. A comment on a file says neither, and is at the first.
    detail:
      request:
        url: "https://{{settings.domain}}/wiki/api/v2/{{item.extensions.location | or 'footer'}}-comments/{{item.id}}?body-format=storage"
        auth: site
      parse: json
      text: "{{detail.body.storage.value | html-text}}"
    record:
      id: "confluence:{{each}}:{{item.id}}"
      kind: "{{each}}"
      title: "{{item.title}}"
      url: "https://{{settings.domain}}/wiki{{item._links.webui}}"
      at: "{{item.history.createdDate}}"
      modifiedAt: "{{item.version.when}}"
      author: "{{item.version.by.displayName | or item.history.createdBy.displayName}}"
      channel: "{{container.spaceName}}"
      version: "{{item.version.number}}"
      private: true
      text: "{{item.title}}\n\n{{detail.text}}"

---

# Confluence, through its web API

Reads a Confluence Cloud site with its REST API, as the person, with an API token they make in their Atlassian account and fill in on the source; the token is kept sealed on the server and sent only with the reading. Each space is a container: its pages, blog posts and comments are listed to the end of the API's paging, so a site of any size is read whole, and a body is fetched only when its version changed. The first pass fetches every body and takes a while; a pass that runs out of time goes on from where it stopped.

## Document identifiers

A space is the file `<space key>.jsonl`; a page is `confluence:page:<id>`, a blog post `confluence:blogpost:<id>` and a comment `confluence:comment:<id>`.

## Checked against the service

`/wiki/api/v2/spaces`, `/wiki/rest/api/content/search` with `cql`, `limit` and `expand`, each paged by the `_links.next` it answers with, and `/wiki/api/v2/pages/<id>`, `/wiki/api/v2/blogposts/<id>`, `/wiki/api/v2/footer-comments/<id>` and `/wiki/api/v2/inline-comments/<id>` with `body-format=storage`, on a Confluence Cloud site.

The listing stays with `content/search`, which Atlassian still documents, though the spaces and the bodies have moved to the second version of the API: it names a space's comments, which the second version lists only for one page or for the whole site, and the author by name.
