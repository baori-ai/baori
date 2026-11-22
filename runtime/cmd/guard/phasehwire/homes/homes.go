// Package homes puts each knowledge set whose .baori/usage.json home names a connection in its home on that
// connection (TD-01M70H53JG3PHFSRKF1N0XNM0T): the guard's knowledge driver is wrapped so a document of such a set is
// stored and updated as one document in the set's folder through the connector package's documentHome tools, and a
// search of the set reads the home with knowledge/home's Searcher. Every other set stays in the run database. The
// wrapper sits under the hooks layer, so the versions, the waiting state and undo hold on a home as on the run
// database. A home has no vectors, so a meaning search of a homed set is answered by its words. Every call goes
// through the guard's live connector by the compiled tool's grant name, so the grants, hosts and fakes apply.
package homes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/hooks"
	"github.com/baori-ai/baori/runtime/internal/knowledge/home"
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
)

// File is the usage file baori build writes beside connections.json.
const File = "usage.json"

// RunDatabase is the home of a set that lives in the run database.
const RunDatabase = "run-database"

// Usage is .baori/usage.json: where each knowledge set lives.
type Usage struct {
	Format    int            `json:"format"`
	Knowledge map[string]Set `json:"knowledge"`
}

// Set is one knowledge set's home: the run database, or a connection by name and the folder on it.
type Set struct {
	Home   string `json:"home"`
	Folder string `json:"folder,omitempty"`
}

// Read reads the usage file from the folder of the compiled files. A missing file homes every set in the run
// database; a file that does not read stops the guard with its sentence.
func Read(dir string) (Usage, error) {
	usage := Usage{Format: 1, Knowledge: map[string]Set{}}
	path := filepath.Join(dir, File)
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return usage, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &usage)
	}
	if err != nil {
		return Usage{Format: 1, Knowledge: map[string]Set{}}, fmt.Errorf(
			"guard serve: %s does not read (%w); run baori build", path, err)
	}
	return usage, nil
}

// Caller is the guard's live connector.
type Caller interface {
	Call(ctx context.Context, tool connections.Tool, input any) (any, error)
}

// Deps is what the homes reach: the usage, the driver of each connection, the compiled tools, the live connector and
// a clock.
type Deps struct {
	Usage  Usage
	Driver func(connection string) string
	Tools  *connections.Tools
	Live   Caller
	Now    func() time.Time
}

// ErrNoHome refuses a set homed on a connection whose driver keeps no documents.
var ErrNoHome = errors.New("the connection's connector declares no documentHome the guard can write")

// errNoTool refuses a home call of a tool the compiled tools table does not hold.
var errNoTool = errors.New("the tool is not in the compiled tools table; run baori build")

// errNoConnector refuses a home call on a guard with no live connector, as on fakes.
var errNoConnector = errors.New("this guard runs no live connector, so a home on a connection cannot be reached")

// toolsOf gives the tools of a driver's documentHome and its read tool, as each package declares them.
func toolsOf(driver string) home.Tools {
	switch driver {
	case "s3":
		return home.Tools{Store: "put-object", List: "list-objects", Update: "put-object", Read: "get-object"}
	default:
		return home.Tools{Store: "create-file", List: "list-files", Update: "update-file", Read: "download-file"}
	}
}

// Wrap gives the knowledge driver with each set homed on a connection routed to its home, and the driver as it is
// when no set is.
func Wrap(inner kwire.Driver, d Deps) (kwire.Driver, error) {
	homes, err := homesOf(d)
	if err != nil || len(homes) == 0 || inner == nil {
		return inner, err
	}
	routed := driver{inner: inner, homes: homes}
	if keeper, keeps := inner.(hooks.ReReads); keeps {
		return reReading{driver: routed, ReReads: keeper}, nil
	}
	return routed, nil
}

func homesOf(d Deps) (map[string]home.Searcher, error) {
	byConnection := map[string]home.Config{}
	sets := map[string]string{}
	for set, one := range d.Usage.Knowledge {
		if one.Home == RunDatabase || one.Home == "" {
			continue
		}
		config, seen := byConnection[one.Home]
		if !seen {
			driverName := ""
			if d.Driver != nil {
				driverName = d.Driver(one.Home)
			}
			shape, shaped := home.ShapeFor(driverName)
			if !shaped {
				return nil, fmt.Errorf("guard serve: knowledge set %s lives on %s (%q): %w", set, one.Home, driverName,
					ErrNoHome)
			}
			config = home.Config{
				Connection: one.Home, Tools: toolsOf(driverName), Shape: shape, Folders: map[string]string{},
				Caller: caller{tools: d.Tools, live: d.Live},
			}
		}
		config.Folders[set] = folderOf(set, one)
		byConnection[one.Home], sets[set] = config, one.Home
	}
	built := map[string]*home.Home{}
	homes := map[string]home.Searcher{}
	for set, connection := range sets {
		if built[connection] == nil {
			built[connection] = home.New(byConnection[connection])
		}
		homes[set] = home.Searcher{Home: built[connection], Connection: connection, Now: d.Now}
	}
	return homes, nil
}

// folderOf is the folder a set names, and the set's own name when it names none.
func folderOf(set string, one Set) string {
	if one.Folder == "" {
		return set
	}
	return one.Folder
}

// caller calls a home's tool through the live connector by its compiled grant name.
type caller struct {
	tools *connections.Tools
	live  Caller
}

func (c caller) Call(ctx context.Context, grant string, input map[string]any) (any, error) {
	if c.live == nil {
		return nil, errNoConnector
	}
	if c.tools == nil {
		return nil, fmt.Errorf("%s: %w", grant, errNoTool)
	}
	tool, found := c.tools.Find(grant)
	if !found {
		return nil, fmt.Errorf("%s: %w", grant, errNoTool)
	}
	return c.live.Call(ctx, tool, input)
}

// DriversOf names each connection's driver from the compiled connections, none when there are none.
func DriversOf(table *connections.Table) func(connection string) string {
	return func(connection string) string {
		if table == nil {
			return ""
		}
		return table.Driver(connection)
	}
}
