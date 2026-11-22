package phasehwire

import (
	kwire "github.com/baori-ai/baori/runtime/internal/knowledge/wire"
	memwire "github.com/baori-ai/baori/runtime/internal/memory/wire"
)

func (w *Wired) memoryDriver() memwire.Driver {
	if w.in.Memory == nil {
		return nil
	}
	return w.in.Memory.Driver
}

func (w *Wired) knowledgeDriver() kwire.Driver {
	if w.in.Knowledge == nil {
		return nil
	}
	return w.in.Knowledge.Driver
}
