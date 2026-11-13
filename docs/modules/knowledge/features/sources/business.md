# Where documents come from

A knowledge set is fed by a folder in the app with no configuration, and by connections the shop already uses: Google Drive, Notion and SharePoint. Each is named on the set, and one sync reads them all in that order.

- **A folder** in the app is always read first. A path that climbs out of it, or a link that points outside the app, is refused and named in the report.
- **Google Drive** reads the files a person picks, signed in with their own Google account and the narrow `drive.file` scope.
- **Notion** reads the pages of one database shared with an internal integration.
- **SharePoint** reads one document library. It is proven on fakes only until a tenant is named.

A source that cannot be reached is named as failed in the report, and the others still sync.
