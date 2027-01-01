package discreet

import (
	"context"
	"database/sql/driver"
	"fmt"
	"strings"
	"sync"

	"modernc.org/sqlite"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

// Open is nlog.Open with the rows that carry a plugin's values held by k before they are written.
//
// Her core writes most of those rows itself, straight into her log, and her log has no place to stand between: so the
// place is the file's own. Each connection to this file has a trigger of its own (TEMP: nothing of it is in the file)
// that writes the held row in place of the one it was given. The value is never in a page of the file nor of its
// write-ahead log. Whoever follows the log (Subscribe) gets the row as it was given, as before.
func Open(path string, k *Keeper) (*nlog.Log, error) {
	first, err := nlog.Open(path) // makes the table, which the trigger needs
	if err != nil {
		return nil, err
	}
	if err := first.Close(); err != nil {
		return nil, err
	}
	keepers.Lock()
	keepers.of[path] = k
	keepers.Unlock()
	return nlog.Open(path)
}

var keepers = struct {
	sync.Mutex
	of map[string]*Keeper
}{of: map[string]*Keeper{}}

// heldRows: which rows go through Keeper.row: her core's of a package's call, of a question before a deed, of what it
// tells her voice, and her dialogue gate's. The rows of port are held where they are made; every other row is as it was.
const heldRows = `NEW.stream = 'ontology' AND NEW.kind LIKE 'package-%' OR NEW.stream IN ('packages', 'confirm', 'view', 'gate', 'task') OR NEW.stream = 'call' AND NEW.kind = 'escalate'`

func init() {
	sqlite.MustRegisterScalarFunction("nina_held", 4, func(_ *sqlite.FunctionContext, a []driver.Value) (driver.Value, error) {
		text := func(i int) string {
			switch x := a[i].(type) {
			case string:
				return x
			case []byte:
				return string(x)
			}
			return ""
		}
		keepers.Lock()
		k := keepers.of[text(0)]
		keepers.Unlock()
		if k == nil {
			return unread(len(text(3))), nil
		}
		return k.row(text(1), text(2), text(3)), nil
	})
	sqlite.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, dsn string) error {
		path, _, _ := strings.Cut(strings.TrimPrefix(dsn, "file:"), "?")
		keepers.Lock()
		k := keepers.of[path]
		keepers.Unlock()
		if k == nil { // another database
			return nil
		}
		_, err := conn.ExecContext(context.Background(), fmt.Sprintf(`CREATE TEMP TRIGGER nina_held BEFORE INSERT ON main.events WHEN %s BEGIN
			INSERT INTO events (seq, at, stream, kind, key, cause, data, v)
				VALUES (NEW.seq, NEW.at, NEW.stream, NEW.kind, NEW.key, NEW.cause, nina_held('%s', NEW.stream, NEW.kind, NEW.data), NEW.v);
			SELECT RAISE(IGNORE);
		END`, heldRows, strings.ReplaceAll(path, "'", "''")), nil)
		return err
	})
}
