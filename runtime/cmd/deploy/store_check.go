package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/baori-ai/baori/runtime/internal/connections"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/store/dataapi"
)

// CodeNoDurableStore refuses a Lambda image whose project declares no Data API store.
const CodeNoDurableStore = "deploy-no-durable-store"

// StepStore is the check of the project's declared store, before deploy reaches the target.
const StepStore = "check the declared store"

// storeFiles are the compiled store choice and connections of the project deploy runs from, as baori build leaves
// them. A test points them at its own fixtures.
//
//nolint:gochecknoglobals // a test points it at its own fixture project
var storeFiles = struct{ store, connections string }{
	store: filepath.Join(".baori", "store.json"), connections: filepath.Join(".baori", "connections.json"),
}

// noStoreRecover is the next step a refused deploy names.
const noStoreRecover = "Declare the Data API store in config/store.ts, run baori build, then deploy again."

// checkLambdaStore refuses an AWS deploy, before any call reaches the target, when the project declares no Data API
// store: a Lambda image on the memory store keeps nothing between calls and fails every scheduled wake it is billed
// for. An estimate or a removal installs nothing and is not checked.
func checkLambdaStore(f Flags) error {
	if f.Target != awsdriver.Target || f.Estimate || f.Remove {
		return nil
	}
	reason := lambdaStoreGap(storeFiles.store, storeFiles.connections)
	if reason == "" {
		return nil
	}
	return refuse(StepStore, CodeNoDurableStore, noStoreRecover, fmt.Errorf("deploy refused: a Lambda image needs "+
		"a durable store and %s, so declare the Data API store in config/store.ts (the store key, naming a dataapi "+
		"connection in config/connections.ts), run baori build and deploy again", reason))
}

// compiledStore is the part of the compiled config/store.ts deploy reads.
type compiledStore struct {
	Store      int    `json:"store"`
	Connection string `json:"connection"`
}

// lambdaStoreGap says what is missing from the declared store, empty when it is a Data API connection.
func lambdaStoreGap(storePath, connectionsPath string) string {
	data, err := os.ReadFile(filepath.Clean(storePath))
	if errors.Is(err, os.ErrNotExist) {
		return "this project declares no store (" + storePath + " is missing)"
	}
	var declared compiledStore
	if err != nil || json.Unmarshal(data, &declared) != nil || declared.Store != 1 || declared.Connection == "" {
		return storePath + " is not a store choice this deploy reads"
	}
	table, err := connections.Load(connectionsPath)
	if err != nil {
		return "the connections file " + connectionsPath + " cannot be read"
	}
	if driver := table.Driver(declared.Connection); driver != dataapi.Name {
		return fmt.Sprintf("the store connection %s is %q, not dataapi", declared.Connection, driver)
	}
	return ""
}
