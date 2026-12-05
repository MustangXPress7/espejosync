package sync

import (
	"strings"
)

const maxDiffLines = 5000

func ComputeLineDiff(old, new string) []map[string]string {
	oldLines := normalizeLines(old)
	newLines := normalizeLines(new)

	if len(oldLines) == 0 && len(newLines) == 0 {
		return nil
	}

	return diffLines(oldLines, newLines)
}

func normalizeLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimRight(s, "\n")

	if s == "" {
		return nil
	}

	return strings.Split(s, "\n")
}

func diffLines(old, new []string) []map[string]string {
	if len(old) == 0 {
		result := make([]map[string]string, len(new))
		for i, line := range new {
			result[i] = map[string]string{"type": "insert", "value": line}
		}
		return result[:min(len(result), maxDiffLines)]
	}

	if len(new) == 0 {
		result := make([]map[string]string, len(old))
		for i, line := range old {
			result[i] = map[string]string{"type": "delete", "value": line}
		}
		return result[:min(len(result), maxDiffLines)]
	}

	result := []map[string]string{}
	i, j := 0, 0

	for i < len(old) && j < len(new) && len(result) < maxDiffLines {
		if old[i] == new[j] {
			result = append(result, map[string]string{"type": "equal", "value": old[i]})
			i++
			j++
		} else if j+1 < len(new) && old[i] == new[j+1] {
			result = append(result, map[string]string{"type": "insert", "value": new[j]})
			j++
		} else if i+1 < len(old) && old[i+1] == new[j] {
			result = append(result, map[string]string{"type": "delete", "value": old[i]})
			i++
		} else {
			result = append(result, map[string]string{"type": "replace", "value": old[i]})
			i++
			j++
		}
	}

	for i < len(old) && len(result) < maxDiffLines {
		result = append(result, map[string]string{"type": "delete", "value": old[i]})
		i++
	}

	for j < len(new) && len(result) < maxDiffLines {
		result = append(result, map[string]string{"type": "insert", "value": new[j]})
		j++
	}

	return result
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}