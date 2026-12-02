package jobs

import "encoding/json"

// cloneJob returns a deep-enough copy to keep callers from mutating the
// manager's working job or the store's persisted snapshot through nested
// maps/slices/pointers.
func cloneJob(j *Job) *Job {
	if j == nil {
		return nil
	}
	cp := *j
	cp.Request = cloneRequest(j.Request)
	cp.Command = append([]string(nil), j.Command...)
	cp.Artifacts = append([]string(nil), j.Artifacts...)
	cp.Notes = append([]string(nil), j.Notes...)
	if j.ExitCode != nil {
		exitCode := *j.ExitCode
		cp.ExitCode = &exitCode
	}
	return &cp
}

func cloneRequest(req map[string]any) map[string]any {
	if req == nil {
		return nil
	}
	out := make(map[string]any, len(req))
	for key, value := range req {
		out[key] = cloneJSONValue(value)
	}
	return out
}

// cloneJSONValue copies the container types produced by encoding/json
// (map[string]any and []any) plus the common Go container types used in tests
// and direct SDK callers.
func cloneJSONValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneRequest(typed)
	case map[string]string:
		out := make(map[string]string, len(typed))
		for key, item := range typed {
			out[key] = item
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = cloneJSONValue(item)
		}
		return out
	case []string:
		return append([]string(nil), typed...)
	case []int:
		return append([]int(nil), typed...)
	case []float64:
		return append([]float64(nil), typed...)
	case json.Number:
		return typed
	default:
		return value
	}
}
