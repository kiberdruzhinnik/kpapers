# Operator guide

## Sign in and create a feed

Open `/manage/` in the web application and sign in with the configured operator username and password. From Overview or Feeds, select **Create feed** to open `/manage/feeds/new`, enter the author's display name and optional description, and create it. Creation opens `/manage/feeds/{feed-id}` so you can configure sources; Cancel returns to `/manage/feeds`. The feed detail view shows the permanent public RSS path `/feeds/{feed-id}`. Editing the name or description keeps this UUID-based URL. Use **Sign out** when finished.

## PDF text extraction

The Go application extracts PDF page text through the `pdfoxide` cgo bindings linked with upstream's prebuilt `pdf_oxide` 0.3.82 static release archive, then applies the publication cleanup and safe HTML processing. Linux links the glibc-targeted archive into a fully static binary; Windows uses the MinGW static archive. The pure-Go binding lacks the text-layout, image, and rendering APIs used here, so CGo remains required. If the native binding returns replacement characters, omits glyph text, or merges a long slash- or quote-bearing word across a source-proven space, Go consults the pinned pure-Go `github.com/giraffesyo/pdf` v0.10.0 decoder. It repairs only high-confidence text while preserving native positions and styles. If both decoders omit characters from a URL, Go can use a same-page `ToMarkdown` destination only when it matches the positioned text fragments; no PDF annotation is required. OCR is disabled. Scanned-only PDFs without extractable text fail rather than publishing empty content. When extraction fails, the last successfully cached content remains available.

## Archive, restore, or permanently delete

Open a feed’s **More actions** menu or a year’s actions menu to archive that scope. Month actions are under **Manage source**. Use **Archive** to temporarily hide a feed, year, or month from active management, scheduled refresh, and RSS publication. Archived content and identifiers are retained. Restore an archived feed from the **Archived** tab’s contextual menu; restore an archived year or month from its feed details. Restoring a child beneath an archived parent does not publish it until the parent is also restored.

Use **Delete permanently** to remove a feed, year, or month and its descendants, including cached PDFs and refresh history. The UI asks for confirmation. Deleting a feed ends its RSS channel, and a new feed created later receives a different ID. Permanent deletion cannot be undone.

## Add years and month folders

Open `/manage/feeds` and select **Open feed** on an author row. The list separates **Active** and **Archived** feeds; source controls live on the dedicated detail screen. In **Source folders**, select **Add year** to open its focused form. Expand the year and select **Connect month** to open the month-linking form. Years start collapsed and remember their individual expanded or collapsed state in this browser for each feed. A year does not create twelve month records automatically. For each month that has a source folder, choose its calendar month and paste the public folder URL, then select **Link month**. Supported links are HTTPS public folders on `disk.yandex.ru` and `cloud.mail.ru`. Months without links stay absent and are not fetched.

## Track forum threads

Open **Searches** at `/manage/searches` to associate one search with one active feed. Enter the term and year to monitor; both are required. The tracker searches public Skladchik results by title, sorted by date, and groups matching thread links into the twelve months of that year. Use **Check now** to run discovery immediately. Otherwise, all saved searches are checked sequentially on the global discovery interval, which defaults to once an hour. Set a custom interval from 60 seconds to 604800 seconds (seven days) in **Discovery schedule**. Each search shows its last check outcome and result links; months without matches are marked empty. Changing a search's term, year, or feed clears that search's previous matches so they are not confused with the new criteria.

Discovered forum links only help track when a monthly thread appears. After purchasing access, add the purchased cloud-folder URL separately under **Source folders** on the feed. Search discovery does not create feed years or months, add cloud-folder links, or fetch PDFs.

## Review discovered PDFs

Open **Manage source**, then select **Fetch and parse** for a linked month to list its root PDFs and extract/cache native text. The app ignores subfolders. Select **Review PDFs** to open `/manage/pdf-review` with the selected feed/year/month in its URL and inspect discovered files. In PDF review, use **Needs review** for a global list across active feeds, years, and months, or **Archived** for documents needing attention in archived scopes. Overview links directly to **Needs review** when active documents require attention. Choose **Browse by source** to return to feed/year/month browsing.

Each file shows its name, automatic promotional decision, and extraction status. Use the choice menu to publish a file, skip it as promotional, or return it to the automatic decision. The override is stored with the source document and can be changed later. The automatic classification stays visible independently of the override. Including a PDF does not bypass successful extraction; failed active PDFs offer **Retry extraction**. Archived queue items still allow publication decisions, but their source PDF cannot be opened and extraction cannot be retried until the archived feed, year, or month is restored.

## Public access

RSS readers do not need an operator session. Share the stable `/feeds/{feed-id}` URL with readers. Feed management routes require the operator session cookie.

Month **Last attempt** and **Next refresh** use your browser’s local timezone, including daylight-saving offsets, in `YYYY-MM-DD HH:mm:ss` format. Missing values appear as **Never** and **Pending**.

All dashboard pages use `/manage/`; previous dashboard bookmarks should be updated. Public RSS URLs at `/feeds/{feed-id}` remain unchanged.

## Configure fetch proxies

Open **Settings** at `/manage/settings` to set, replace, or clear the global fetch proxy. The setting applies to feeds in **Inherit global settings** mode. On an individual feed's detail page, **Fetch proxy** can inherit the global setting, connect directly, or use a custom proxy for that feed. Direct mode bypasses both the global setting and `KPAPERS_PROXY_URL`.

Proxy URLs must use `http://` or `socks5://` and include a hostname and port, for example `http://proxy.example:8080` or `socks5://user:password@proxy.example:1080`. Credentials are optional. The UI accepts credentials when saving but never returns them to the browser; after saving, enter a replacement URL to change credentials. The displayed endpoint masks credentials.

For inherited feeds the precedence is feed custom proxy, global GUI setting, `KPAPERS_PROXY_URL`, then a direct connection. Store proxy URLs containing credentials only in a trusted deployment and restrict access to the application database and its backups: GUI proxy URLs are stored in SQLite. Use environment configuration when credentials should be managed outside the database.
