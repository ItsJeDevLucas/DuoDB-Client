<p align="center"><img src="assets/wordmark.png" width="300" alt="DuoDB"></p>
<h1 align="center">DuoDB Client</h1>
<p align="center">Desktop app, command-line client and Go library for the <b>DuoDB</b> server.<br>
Single files, nothing extra to install.</p>

<p align="center">
<a href="#quick-start">Quick start</a> ·
<a href="#desktop-app">Desktop app</a> ·
<a href="#command-line">Command line</a> ·
<a href="https://github.com/ItsJeDevLucas/duodb">DuoDB server</a>
</p>

## Features
- **Desktop app** (`duodb-gui.exe`) to browse, edit, import and back up your data.
- **Command-line client** (`duodb.exe`) with an interactive shell and one-off commands.
- **Go library** for your own programs.

## Quick start
Download `duodb-gui.exe`, `duodb.exe` (Windows) or the binary for your platform from the Releases page. Each is a single file.

Or build it yourself:

```sh
go build -o duodb.exe ./cmd/duodb                               # on Windows
go build -ldflags "-H=windowsgui" -o duodb-gui.exe ./cmd/duodb-gui
GOOS=windows GOARCH=amd64 go build -o duodb.exe ./cmd/duodb     # cross-compile from Linux/macOS
```

## Desktop app
Double-click `duodb-gui.exe`, enter the server address (default `http://127.0.0.1:8090`) and the token if your server has one, then click **Connect**. The app remembers them.

On Windows it opens in its own window, using Microsoft Edge WebView2 (built into Windows 10 and 11). On Linux and macOS it opens in your browser.

| Area | What you can do |
|---|---|
| **SQL** | Run SQL (MySQL syntax) with Ctrl+Enter, see each statement's rows or affected count, reuse recent queries. Needs server v0.3.1 or newer. |
| **Overview** | Live counts of documents, collections and keys, storage size and uptime. One-click backup and restore (merge or replace). |
| **Collections** | Filter (`{"job.grade": {"$gte": 2}}`), sort by column, page through results, table or JSON view, export or delete selected rows, import/export JSON, drop a collection. |
| **Queries** | Recent filters are remembered per collection; save the ones you use often. |
| **Schema** | Every field with its types, how often it is present and an example. Click a field to filter on it. |
| **Indexes** | See the indexes of a collection, including the keys of SQL tables, and add or drop indexes on any field. Needs server v0.4.0 or newer. |
| **Editor** | JSON editor with line numbers, live validation and formatting. Create, edit, duplicate and delete documents. |
| **Key-Value** | Browse buckets and keys, edit values, see and set expiry. |
| **Import** | Copy a MariaDB/MySQL, PostgreSQL or MongoDB database into DuoDB, with progress per table. |
| **Settings** | Theme, density, text sizes, rows per page, default view, number and date formats, JSON options, delete confirmation, start page and refresh speed. |

**Handy extras**
- **Copy as Lua** turns a document into a Lua table for FiveM scripts.
- **Saved connections** keep several servers and their tokens, one click to connect.
- **Large numbers stay exact**: IDs above 2^53, such as Steam IDs, are never rounded.

> The server does the importing, so `127.0.0.1` in an import source means the machine the server runs on.

Settings are saved per Windows user in `%APPDATA%\DuoDB\gui.json`, with export, import and reset.

### Shortcuts
| Keys | Action |
|---|---|
| **Ctrl+K** | Jump to any collection, bucket or action |
| **Ctrl+Enter** | Run a query |
| **Ctrl+S** | Save |
| **Ctrl+R** | Refresh |
| **Esc** | Close |

The same app is built into the server as a web admin panel at `http://<server>/admin/`.

## Command line

```text
> duodb.exe -host http://127.0.0.1:8090 -token YOUR_TOKEN
DuoDB client 0.1.0, connecting to http://127.0.0.1:8090
connected to server 0.1.0
duodb> insert players {"_id": "char1", "name": "Lucas", "job": {"name": "police", "grade": 3}}
inserted char1
duodb> patch players char1 {"job.grade": 4}
ok
duodb> find players {"job.grade": {"$gte": 2}} sort=-job.grade limit=10
duodb> kv set sessions char1 online ttl=3600
duodb> sql SELECT identifier, job FROM users WHERE job_grade > 2
duodb> index add players job.name
duodb> index ls players
duodb> help
```

Run one command without the shell:

```sh
duodb.exe -e "get players char1"
duodb.exe get players char1
```

The host and token can also come from the `DUODB_HOST` and `DUODB_TOKEN` environment variables.

## Go library

```go
c := client.New("http://127.0.0.1:8090", "YOUR_TOKEN")
id, _ := c.Insert("players", client.Document{"name": "Lucas"})
docs, _ := c.Find("players", client.Document{"name": "Lucas"}, client.FindOptions{Limit: 10})
res, _ := c.SQL("SELECT identifier FROM users WHERE job = ?", "police") // server v0.3.1+
c.CreateIndex("players", "", []string{"job.name"}, false)                // server v0.4.0+
```

## Development
The UI files in `cmd/duodb-gui/ui` are shared with the server. After changing them, run `scripts/sync-webui.sh ../duodb-client` in the server repository.

**Releasing:** push a tag such as `v0.1.0`. GitHub Actions builds `duodb.exe`, `duodb-gui.exe` and the Linux and macOS binaries and attaches them to the release.

## License
Apache-2.0. The desktop app embeds the Archivo typeface, licensed under the SIL Open Font License 1.1 (see `third_party/Archivo-OFL.txt`).
