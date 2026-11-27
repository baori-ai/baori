package server_test

import (
	"os"

	"github.com/baori-ai/baori/runtime/internal/worker/wire"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"

	"github.com/baori-ai/baori/runtime/internal/engine/knowledgestep"
	"github.com/baori-ai/baori/runtime/internal/engine/memorystep"
	knowledgefake "github.com/baori-ai/baori/runtime/internal/knowledge/fake"
	memoryfake "github.com/baori-ai/baori/runtime/internal/memory/fake"
)

func shopMemory() *memorystep.Store {
	return &memorystep.Store{Driver: memoryfake.New(), Name: memoryfake.Name, Key: []byte("site key")}
}

func shopKnowledge() *knowledgestep.Store {
	return &knowledgestep.Store{
		Driver: knowledgefake.New(), Name: knowledgefake.Name, Folders: os.DirFS("../../../examples/acme-shop/agents"),
	}
}

func scriptNotes(stub *workertest.Stub) {
	about := func(req wire.MapRequest) (wire.MapResponse, error) {
		if req.Part == wire.PartWith {
			return wire.MapResponse{Input: map[string]any{"lastTopic": agentName}, Reads: []string{"type"}}, nil
		}
		return wire.MapResponse{Input: "c", Reads: []string{"input.customerId"}}, nil
	}
	stub.On("customerNotes", workertest.Script{Map: about})
	stub.On("rememberCustomerNotes", workertest.Script{Map: about})
	stub.On(policiesName, workertest.Script{Map: func(wire.MapRequest) (wire.MapResponse, error) {
		return wire.MapResponse{Input: "b", Reads: []string{"input.body"}}, nil
	}})
}
