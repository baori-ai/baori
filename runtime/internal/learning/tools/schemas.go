package tools

const (
	signalsIn = `{"type":"object","properties":{"agent":{"type":"string"}},"required":["agent"],` +
		`"additionalProperties":false}`
	signalsOut = `{"type":"object","properties":{"week":{"type":"string"},"runs":{"type":"integer"},` +
		`"succeeded":{"type":"integer"},"guardPassed":{"type":"integer"},"costMicros":{"type":"integer"},` +
		`"signals":{"type":"object"},"issues":{"type":"array"},"stable":{"type":"array"},"roles":{"type":"array"},` +
		`"partial":{"type":"boolean"},"pages":{"type":"integer"}}}`
	casesIn = `{"type":"object","properties":{"agent":{"type":"string"},"limit":{"type":"integer"}},` +
		`"required":["agent"],"additionalProperties":false}`
	casesOut = `{"type":"object","properties":{"cases":{"type":"array"}}}`
	mapIn    = `{"type":"object","properties":{},"additionalProperties":false}`
	mapOut   = `{"type":"object","properties":{"agents":{"type":"array"},"matches":{"type":"array"},` +
		`"review":{"type":"array"},"partial":{"type":"boolean"}}}`
	numbersIn = `{"type":"object","properties":{"agent":{"type":"string"},"weeks":{"type":"integer"}},` +
		`"required":["agent"],"additionalProperties":false}`
	numbersOut = `{"type":"object","properties":{"rows":{"type":"array"}}}`
	proposeIn  = `{"type":"object","properties":{"agent":{"type":"string"},"agentVersion":{"type":"string"},` +
		`"kind":{"type":"string"},"path":{"type":"string"},"text":{"type":"string"},"target":{"type":"string"},` +
		`"expects":{"type":"string"},"confidence":{"type":"number"},"evidence":{"type":"object"}},` +
		`"required":["agent","kind","path","text","target","expects","evidence"],"additionalProperties":false}`
	proposeOut = `{"type":"object","properties":{"id":{"type":"string"},"state":{"type":"string"},` +
		`"confidence":{"type":"number"}}}`
)
