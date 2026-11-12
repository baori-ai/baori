package hidden

import (
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// concealed is what a personal field value of a memory is shown as in an event or a log line.
const concealed = "hidden:personal"

// collectPersonal maps each memory line of the plan whose shape has personal fields to the names of those fields.
func collectPersonal(steps []plan.Step, fields map[string][]string) {
	for i := range steps {
		s := &steps[i]
		if s.Kind == plan.KindMemory && len(s.Shape) > 0 {
			shape, err := memory.ShapeOf(s.Shape)
			for name, personal := range shape.Personal {
				if err == nil && personal {
					fields[s.ID] = append(fields[s.ID], name)
				}
			}
		}
		collectPersonal(s.Steps, fields)
		if s.Plan != nil {
			collectPersonal(s.Plan.Steps, fields)
		}
	}
}

// Kept takes the personal field values a memory line recalled or was given to remember, so no event or log line of
// the run carries them in clear after it: only the run holds them.
func (h *Set) Kept(key string, record any) {
	if h == nil {
		return
	}
	fields, _ := record.(map[string]any)
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, name := range h.personal[key] {
		value, ok := fields[name].(string)
		if ok && value != "" {
			h.ids[value] = concealed
		}
	}
}
