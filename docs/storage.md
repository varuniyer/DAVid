# Storage

Each event, task, or contact is one file in its collection's directory under the data directory, named by the last segment of the path that the client's PUT names. Each collection also holds `.david.json`, which records its name, description, color, and the change history that `sync-collection` reads. DAVid replaces a file through a rename. The `files` directory holds the tree that `/files/` serves, with one file on disk for each file that a client stored (see [Files](files.md)).
