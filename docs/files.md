# Files

DAVid serves a tree of ordinary files under `/files/`, for a WebDAV client such as rclone. The tree is the `files` directory of the data directory, which DAVid makes when the first request for it arrives.

- It answers OPTIONS, PROPFIND, GET, HEAD, PUT, DELETE, MKCOL, COPY, and MOVE for the tree, and answers any other method with 405. A PROPFIND takes `Depth: 0` or `Depth: 1`, and a request without one of them gets 403 with the `propfind-finite-depth` error.
- A file or directory has the properties `resourcetype`, `displayname`, and `getlastmodified`, and a file also has `getcontentlength`, `getetag`, and `getcontenttype`. The entity tag joins the file's modification time and size.
- GET and HEAD serve a file through Go's `http.ServeContent`, which answers `Range`, `If-Modified-Since`, and `If-None-Match`. PUT, DELETE, COPY, and MOVE of a file check `If-Match` and `If-None-Match` against its entity tag.
- PUT writes a temporary file in the target's directory, syncs it, and renames it over the target, so a reader sees the old file or the new one. The temporary file's name starts with `.david-upload-`, which requests answer with 404 and listings omit.
- A request names a path inside the tree alone. DAVid opens the tree with `os.Root`, which refuses a path that leaves it, a symbolic link's target included, and a request that follows such a link answers 500 and logs the error.
- COPY and MOVE take a `Destination` path in the tree and delete an existing destination first, unless the request's `Overwrite` is `F`, which gets 412. A COPY of a directory copies its regular files and directories, and a MOVE renames it. A MOVE or COPY of a directory into itself answers 403.
- DAVid stores a file with the modification time of its upload and ignores the `X-OC-Mtime` header, so rclone's WebDAV remote takes `vendor = other`, which compares sizes alone.
- The tree's requests run outside the server's requestMutex, so a large transfer leaves the calendar requests free, and they take a file of any size that the disk holds. A write that fills the disk answers 507.

An rclone remote for the tree takes the URL `http://127.0.0.1:5232/files`, the user's name and password, and `vendor = other`. [Tests](tests.md) describes the `rclone` client test, which syncs through such a remote.
