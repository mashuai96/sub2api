package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type handlerContentRepo struct {
	service.VideoTaskRepository
	task *service.VideoTask
}

func TestVideoAdminPreviewRequiresAdminAndReturnsPrivateLink(t *testing.T) {
	key := "video/vidtask_adminpreview.mp4"
	task := &service.VideoTask{TaskID: "vidtask_adminpreview", Status: service.VideoTaskSucceeded, StorageKey: &key, ExpiresAt: time.Now().Add(time.Hour)}
	cfg := &config.Config{}
	cfg.JWT.Secret = strings.Repeat("s", 32)
	s := service.NewVideoTaskService(handlerContentRepo{task: task}, nil, nil, nil, service.NewVideoResultUploader(handlerContentStore{}, "video/", 100, nil), nil, cfg)
	h := &VideoTaskHandler{tasks: s}
	for _, role := range []string{"", "user", "observer", "admin"} {
		t.Run(role, func(t *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				if role != "" {
					c.Set(string(middleware.ContextKeyUserRole), role)
				}
			})
			router.GET("/api/v1/admin/video-tasks/:task_id/preview", h.AdminPreview)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/admin/video-tasks/"+task.TaskID+"/preview", nil))
			if role != "admin" {
				require.Equal(t, http.StatusForbidden, w.Code)
				require.NotContains(t, w.Body.String(), "signature")
				return
			}
			require.Equal(t, http.StatusOK, w.Code)
			require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
			require.Contains(t, w.Body.String(), "/api/video-content/"+task.TaskID)
			require.NotContains(t, w.Body.String(), key)
		})
	}
}

func (r handlerContentRepo) GetByTaskID(_ context.Context, id string) (*service.VideoTask, error) {
	if id != r.task.TaskID {
		return nil, service.ErrVideoTaskNotFound
	}
	return r.task, nil
}

type handlerContentStore struct{}

func (handlerContentStore) Save(context.Context, string, string, []byte) (string, error) {
	return "", nil
}
func (handlerContentStore) OpenVideo(_ context.Context, _ string, br string) (*service.VideoContent, error) {
	if br != "" {
		return &service.VideoContent{Body: io.NopCloser(strings.NewReader("data")), ContentType: "video/mp4", Length: 4, ContentRange: "bytes 0-3/9"}, nil
	}
	return &service.VideoContent{Body: io.NopCloser(strings.NewReader("data-full")), ContentType: "video/mp4", Length: 9}, nil
}
func TestVideoContentHTTPDownloadRangeHeadAndInvalidSignature(t *testing.T) {
	key := "video/vidtask_download.mp4"
	task := &service.VideoTask{TaskID: "vidtask_download", Status: service.VideoTaskSucceeded, StorageKey: &key, ExpiresAt: time.Now().Add(time.Hour)}
	cfg := &config.Config{}
	cfg.JWT.Secret = strings.Repeat("s", 32)
	s := service.NewVideoTaskService(handlerContentRepo{task: task}, nil, nil, nil, service.NewVideoResultUploader(handlerContentStore{}, "video/", 100, nil), nil, cfg)
	h := &VideoTaskHandler{tasks: s, openAI: &OpenAIGatewayHandler{}}
	link, err := s.PresignByStorageKey(context.Background(), key)
	require.NoError(t, err)
	router := gin.New()
	router.GET("/api/video-content/:task_id", h.SignedContent)
	router.HEAD("/api/video-content/:task_id", h.SignedContent)
	for _, tc := range []struct {
		method, byteRange, link, body string
		status                        int
	}{
		{"GET", "", link, "data-full", 200}, {"HEAD", "", link, "", 200}, {"GET", "bytes=0-3", link, "data", 206},
		{"GET", "", link + "bad", "", 404}, {"GET", "bytes=0-1,4-5", link, "", 416},
	} {
		req := httptest.NewRequest(tc.method, tc.link, nil)
		req.Header.Set("Range", tc.byteRange)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, tc.status, w.Code)
		if tc.status < 300 {
			require.Equal(t, tc.body, w.Body.String())
			require.Equal(t, "video/mp4", w.Header().Get("Content-Type"))
			require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
		}
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://chatzz.example/v1/videos/task", nil)
	c.Request.Header.Set("X-Forwarded-Proto", "https")
	view := &service.VideoTaskView{Video: &service.VideoResult{URL: link}}
	require.True(t, strings.HasPrefix(videoPublicView(c, view).Video.URL, "https://chatzz.example/api/video-content/"))
}
