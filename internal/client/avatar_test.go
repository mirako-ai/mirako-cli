package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mirako-ai/mirako-cli/internal/config"
	"github.com/mirako-ai/mirako-go/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateAvatarOmitsNullFieldsAndSerializesReferenceImages(t *testing.T) {
	t.Run("zero-shot prompt omits subject_image and reference_images", func(t *testing.T) {
		var gotBody map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodPost, r.Method)
			require.Equal(t, "/v1/avatar/async_generate", r.URL.Path)
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{"task_id":"task-1","status":"IN_PROGRESS"}}`)
		}))
		defer server.Close()

		c, err := New(&config.Config{APIToken: "tok-test", APIURL: server.URL})
		require.NoError(t, err)

		prompt := "A calm studio portrait"
		resp, err := c.GenerateAvatar(context.Background(), api.GenerateAvatarAsyncJSONRequestBody{
			Prompt: &prompt,
		})
		require.NoError(t, err)
		require.NotNil(t, resp.Data)
		assert.Equal(t, "task-1", resp.Data.TaskId)
		assert.Equal(t, "A calm studio portrait", gotBody["prompt"])
		assert.NotContains(t, gotBody, "subject_image")
		assert.NotContains(t, gotBody, "reference_images")
		assert.NotContains(t, gotBody, "seed")
	})

	t.Run("subject photo with reference_images and optional prompt", func(t *testing.T) {
		var gotBody map[string]any
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"data":{"task_id":"task-2","status":"IN_PROGRESS"}}`)
		}))
		defer server.Close()

		c, err := New(&config.Config{APIToken: "tok-test", APIURL: server.URL})
		require.NoError(t, err)

		subject := "data:image/jpeg;base64,AAAA"
		refs := []api.ReferenceImage{
			{Role: api.Background, Data: "data:image/jpeg;base64,BBBB"},
			{Role: api.Outfit, Data: "data:image/png;base64,CCCC"},
			{Role: api.Style, Data: "data:image/webp;base64,DDDD"},
		}
		resp, err := c.GenerateAvatar(context.Background(), api.GenerateAvatarAsyncJSONRequestBody{
			SubjectImage:    &subject,
			ReferenceImages: &refs,
		})
		require.NoError(t, err)
		require.NotNil(t, resp.Data)
		assert.Equal(t, "task-2", resp.Data.TaskId)
		assert.NotContains(t, gotBody, "prompt")
		assert.Equal(t, subject, gotBody["subject_image"])

		gotRefs, ok := gotBody["reference_images"].([]any)
		require.True(t, ok)
		require.Len(t, gotRefs, 3)
		assert.Equal(t, map[string]any{"role": "background", "data": "data:image/jpeg;base64,BBBB"}, gotRefs[0])
		assert.Equal(t, map[string]any{"role": "outfit", "data": "data:image/png;base64,CCCC"}, gotRefs[1])
		assert.Equal(t, map[string]any{"role": "style", "data": "data:image/webp;base64,DDDD"}, gotRefs[2])
	})
}
