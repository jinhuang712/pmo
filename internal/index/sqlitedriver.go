package index

// The index uses no SQL. This import registers the SQLite driver only for internal/views, which opens a database
// for its search and imports this package. Delete this file in the change that takes SQLite out of internal/views.
import _ "modernc.org/sqlite"
