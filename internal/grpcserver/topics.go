package grpcserver

// 展示名在前端处理，后端处理 ID
var AllowedTopics = []string{"go", "k8s", "ebpf"}

func isAllowedTopic(t string) bool {
	for _, x := range AllowedTopics {
		if x == t {
			return true
		}
	}
	return false
}
