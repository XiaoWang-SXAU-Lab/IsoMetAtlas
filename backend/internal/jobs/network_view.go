package jobs

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

var networkEdgeColumns = []string{
	"from", "to", "kind", "annotation", "status", "core_edge", "component_id",
	"charge", "mz_error_ppm", "rt_diff_seconds", "correlation", "shared_samples",
	"cooccurrence_fraction", "intensity_ratio", "mass_error_da",
}

func truthy(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// RunNetwork returns the stored feature network summary, components and the
// selected component's node/edge graph, plus a filtered/paginated edge table
// over the immutable network CSVs.
func (m *Manager) RunNetwork(runID, polarity, componentID, edgeKind, edgeStatus string, offset, limit int) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := runStepPolarity(run, polarity)
	if err != nil {
		return nil, err
	}
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	baseDir := filepath.Join(run.RunDir, "network", pol)
	out := map[string]any{"run_id": runID, "polarity": pol, "available": false}
	summary, err := readJSONSummary(filepath.Join(baseDir, "network-summary.json"))
	if err != nil {
		return nil, err
	}
	if summary == nil {
		out["reason"] = "feature_network artifacts are not available for this run and polarity yet."
		return out, nil
	}
	out["summary"] = summary

	_, componentRows, err := readCSVMap(filepath.Join(baseDir, "network-components.csv"))
	if err != nil {
		componentRows = []map[string]string{}
	}
	components := make([]map[string]string, 0, len(componentRows))
	for _, row := range componentRows {
		components = append(components, row)
	}
	sort.SliceStable(components, func(i, j int) bool {
		left, _ := strconv.Atoi(strings.TrimSpace(components[i]["member_count"]))
		right, _ := strconv.Atoi(strings.TrimSpace(components[j]["member_count"]))
		if left != right {
			return left > right
		}
		return components[i]["component_id"] < components[j]["component_id"]
	})
	out["components"] = components

	_, nodeRows, _ := readCSVMap(filepath.Join(baseDir, "network-nodes.csv"))
	nodesByIndex := map[string]map[string]string{}
	for _, row := range nodeRows {
		nodesByIndex[strings.TrimSpace(row["feature_index"])] = row
	}
	_, edgeRows, _ := readCSVMap(filepath.Join(baseDir, "network-edges.csv"))

	selectedID := strings.TrimSpace(componentID)
	var selected map[string]string
	if selectedID != "" {
		for _, component := range components {
			if component["component_id"] == selectedID {
				selected = component
				break
			}
		}
		if selected == nil {
			return nil, notFoundf("network component %q not found for run %s polarity %s", selectedID, runID, pol)
		}
	} else if len(components) > 0 {
		selected = components[0]
		selectedID = selected["component_id"]
	}
	out["selected_component_id"] = selectedID

	componentNodes := make([]map[string]string, 0)
	componentEdges := make([]map[string]string, 0)
	if selected != nil {
		members := map[string]bool{}
		for _, part := range strings.Split(selected["member_indices"], ";") {
			member := strings.TrimSpace(part)
			if member != "" {
				members[member] = true
			}
		}
		for member := range members {
			if node, found := nodesByIndex[member]; found {
				componentNodes = append(componentNodes, node)
			}
		}
		sort.SliceStable(componentNodes, func(i, j int) bool {
			left, _ := strconv.Atoi(strings.TrimSpace(componentNodes[i]["feature_index"]))
			right, _ := strconv.Atoi(strings.TrimSpace(componentNodes[j]["feature_index"]))
			return left < right
		})
		for _, edge := range edgeRows {
			if strings.TrimSpace(edge["component_id"]) == selectedID ||
				(members[strings.TrimSpace(edge["from"])] && members[strings.TrimSpace(edge["to"])]) {
				componentEdges = append(componentEdges, edge)
			}
		}
	}
	out["component"] = selected
	out["component_nodes"] = componentNodes
	out["component_edges"] = componentEdges

	kindCounts := map[string]int{}
	statusCounts := map[string]int{}
	for _, edge := range edgeRows {
		kind := strings.TrimSpace(edge["kind"])
		if kind != "" {
			kindCounts[kind]++
		}
		status := strings.TrimSpace(edge["status"])
		if status != "" {
			statusCounts[status]++
		}
	}
	out["edge_kind_counts"] = kindCounts
	out["edge_status_counts"] = statusCounts

	filtered := make([]map[string]string, 0, len(edgeRows))
	kind := strings.ToLower(strings.TrimSpace(edgeKind))
	status := strings.ToLower(strings.TrimSpace(edgeStatus))
	for _, edge := range edgeRows {
		if kind != "" && kind != "all" && strings.ToLower(strings.TrimSpace(edge["kind"])) != kind {
			continue
		}
		if status != "" && status != "all" && strings.ToLower(strings.TrimSpace(edge["status"])) != status {
			continue
		}
		filtered = append(filtered, edge)
	}
	statusRank := func(value string) int {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "strong":
			return 0
		case "candidate":
			return 1
		case "unresolved":
			return 2
		case "recurrent":
			return 3
		default:
			return 4
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		leftCore := truthy(filtered[i]["core_edge"])
		rightCore := truthy(filtered[j]["core_edge"])
		if leftCore != rightCore {
			return leftCore
		}
		return statusRank(filtered[i]["status"]) < statusRank(filtered[j]["status"])
	})
	total := len(filtered)
	pageRows := make([]map[string]string, 0)
	if offset < total {
		end := offset + limit
		if end > total {
			end = total
		}
		pageRows = append(pageRows, filtered[offset:end]...)
	}
	out["edge_table"] = map[string]any{
		"columns":   networkEdgeColumns,
		"total":     total,
		"offset":    offset,
		"limit":     limit,
		"kind":      kind,
		"status":    status,
		"all_total": len(edgeRows),
		"rows":      pageRows,
	}
	out["available"] = true
	return out, nil
}
