package middleware

import "testing"

func TestAsyncVideoBillingExemptionOnlyForExistingTasks(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/v1/videos/tasks", true}, {"GET", "/videos/tasks", true},
		{"GET", "/v1/videos/tasks/vidtask_123", true}, {"GET", "/v1/videos/vidtask_123/content", true},
		{"POST", "/videos/tasks/vidtask_123/retry-storage", true},
		{"POST", "/v1/videos/tasks", false}, {"POST", "/videos", false},
		{"GET", "/v1/videos/upstream-123/content", false},
		{"POST", "/v1/videos/tasks/vidtask_123/recreate", false},
		{"GET", "/v1fake/videos/tasks", false}, {"DELETE", "/v1/videos/tasks/vidtask_123", false},
	} {
		if got := isAsyncVideoTaskRead(tc.method, tc.path); got != tc.want {
			t.Errorf("%s %s: %v", tc.method, tc.path, got)
		}
	}
}
