---
id: "TD-01M7SPH5Z51RBBJM3D516VZR2N"
title: "SharePoint has no source search yet: its search sits in an OData path"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/connector-sharepoint/package.json"
found_in:
  change: "01M7SDBKYCKCMDCRE2N459BAF0"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "a3408c4e-29f6-489c-a98a-26cbfeb1a09e"
created_at: "2026-11-19T10:44:40.519Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

B12 (section 7) declares a source search on Google Drive and Notion. SharePoint is left out: Microsoft Graph's search is `GET /drives/{drive-id}/root/search(q='{search-text}')` (checked on 19 November 2026 at learn.microsoft.com/en-us/graph/api/driveitem-search; it matches file names, metadata and content), a function call inside the path whose text is quoted the OData way, a single quote doubled. The connector builds a path parameter by percent-encoding it only, and the package's committed API description has no search operation.

## Next

Add the search operation to the SharePoint package's API description, quote a path value the OData way in the connector (or a template rule for it), and declare `search` on its source.
