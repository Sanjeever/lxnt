package dockerapi

import "encoding/json"

// Docker CLI 使用布尔映射，Python SDK 使用字符串数组。一次请求须采用同一种格式。
func decodeFilters(raw string) (map[string]map[string]bool, bool) {
	data := []byte(raw)
	var filters map[string]map[string]bool
	if json.Unmarshal(data, &filters) == nil {
		for _, flags := range filters {
			if flags == nil {
				return nil, false
			}
			for _, set := range flags {
				if !set {
					return nil, false
				}
			}
		}
		return filters, filters != nil
	}
	var lists map[string][]*string
	if json.Unmarshal(data, &lists) != nil {
		return nil, false
	}
	filters = make(map[string]map[string]bool, len(lists))
	for name, values := range lists {
		if values == nil {
			return nil, false
		}
		flags := make(map[string]bool, len(values))
		for _, value := range values {
			if value == nil {
				return nil, false
			}
			flags[*value] = true
		}
		filters[name] = flags
	}
	return filters, true
}
