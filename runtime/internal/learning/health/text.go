package health

import (
	"fmt"
	"strings"
)

// Text writes the report for a person: the week, each agent's three numbers and lessons, the fleet review, the
// anomalies and the scans that were partial. It carries what the report carries and so names no person.
func Text(w Weekly) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Momo weekly health report, %s\n", w.Report.Week)
	if len(w.PartialAgents) > 0 {
		fmt.Fprintf(&out, "Partial scans, the week's runs were not all read for: %s\n", strings.Join(w.PartialAgents, ", "))
	}
	for _, line := range w.Report.Agents {
		fmt.Fprintf(&out, "\n%s: works %.2f, costs %.0f per run, safe %.2f\n", line.Agent, line.Works, line.Costs, line.Safe)
		fmt.Fprintf(&out, "  lessons: %d accepted, %d refused, %d not answered, %d applied\n",
			line.Accepted, line.Refused, line.NotAnswered, line.Applied)
		for _, moved := range line.Moved {
			fmt.Fprintf(&out, "  moved %s from %.2f to %.2f\n", moved.Measure, moved.Before, moved.After)
		}
	}
	out.WriteString("\nFleet review\n")
	for i, item := range w.Report.Fleet {
		fmt.Fprintf(&out, "  %d. %s %s, expected gain %.2f\n", i+1, item.Kind, strings.Join(item.Agents, ", "), item.Gain)
	}
	out.WriteString("\nAnomalies\n")
	for _, a := range w.Report.Anomalies {
		fmt.Fprintf(&out, "  %s: %s %.2f against a median of %.2f\n", a.Agent, a.Measure, a.Value, a.Median)
	}
	return out.String()
}
