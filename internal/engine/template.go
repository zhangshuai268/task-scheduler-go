package engine

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/example/task-scheduler-go/internal/model"
)

var placeholderRegex = regexp.MustCompile(`\{(\w+)\}`)

// RenderTemplate 将 {placeholder} 替换为实际值
func RenderTemplate(template string, vars map[string]string) string {
	if template == "" || len(vars) == 0 {
		return template
	}
	return placeholderRegex.ReplaceAllStringFunc(template, func(match string) string {
		key := strings.Trim(match, "{}")
		if val, ok := vars[key]; ok {
			return val
		}
		return match
	})
}

// buildVars 从任务中构建模板变量
func buildVars(task *model.Task) map[string]string {
	vars := map[string]string{
		"jobIdentity": task.Identity,
	}

	if task.InputDetail != "" {
		var detail map[string]interface{}
		if err := json.Unmarshal([]byte(task.InputDetail), &detail); err == nil {
			for k, v := range detail {
				if v != nil {
					switch val := v.(type) {
					case string:
						vars[k] = val
					default:
						b, _ := json.Marshal(val)
						vars[k] = string(b)
					}
				}
			}
		}
	}
	return vars
}

// extractImageURL 从 imageConfig JSON 中提取镜像地址
func extractImageURL(imageConfig string) string {
	if imageConfig == "" {
		return ""
	}
	var config map[string]interface{}
	if err := json.Unmarshal([]byte(imageConfig), &config); err != nil {
		return ""
	}
	if url, ok := config["ImageUrl"].(string); ok {
		return url
	}
	return ""
}
