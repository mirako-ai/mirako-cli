package avatar

import (
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/fatih/color"
	"github.com/mirako-ai/mirako-go/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrintAvatarDetailsRestyled(t *testing.T) {
	forceColor(t)

	models := []string{"metis-2.5", "metis-3.0"}
	keyImage := "https://example.test/key.png"
	liveVideo := "https://example.test/live.mp4"
	themes := []api.PresignedAvatarTheme{
		{
			Name:      "default",
			KeyImage:  &keyImage,
			LiveVideo: &liveVideo,
		},
	}
	avatar := api.AvatarResponse{
		Id:                         "avatar-1",
		Name:                       "Avatar One",
		Status:                     api.AvatarResponseStatus("READY"),
		CreatedAt:                  time.Date(2026, 5, 25, 0, 0, 0, 0, time.UTC),
		UserId:                     "user-1",
		SupportedInteractiveModels: &models,
		Themes:                     &themes,
	}

	output := captureStdout(t, func() {
		printAvatarDetails(avatar)
	})

	assertAvatarFieldOnSeparateLines(t, output, "ID", "avatar-1")
	assertAvatarFieldUsesAccentBulletAndBoldLabel(t, output, "ID")
	assertAvatarFieldOnSeparateLines(t, output, "Name", "Avatar One")
	assertAvatarFieldOnSeparateLines(t, output, "Status", "READY")
	assertAvatarFieldOnSeparateLines(t, output, "User ID", "user-1")
	assertAvatarFieldOnSeparateLines(t, output, "Supported Models", "metis-2.5, metis-3.0")
	assertAvatarFieldOnSeparateLines(t, output, "Theme", "default")
	assertAvatarFieldOnSeparateLines(t, output, "Key Image", keyImage)
	assertAvatarFieldOnSeparateLines(t, output, "Live Video", liveVideo)
	if strings.Contains(output, "│") {
		t.Fatalf("output should not contain a guided vertical line: %q", output)
	}
	if strings.Contains(output, "ID: avatar-1") || strings.Contains(output, "Name: Avatar One") {
		t.Fatalf("expected field names and values on separate lines, got %q", output)
	}
}

func TestFormatSupportedInteractiveModels(t *testing.T) {
	tests := []struct {
		name   string
		models *[]string
		want   string
	}{
		{
			name: "nil models",
			want: "-",
		},
		{
			name:   "empty models",
			models: &[]string{},
			want:   "-",
		},
		{
			name:   "populated models",
			models: &[]string{"metis-2.5", "metis-3.0"},
			want:   "metis-2.5, metis-3.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := formatSupportedInteractiveModels(tt.models); got != tt.want {
				t.Fatalf("formatSupportedInteractiveModels() = %q, want %q", got, tt.want)
			}
		})
	}
}

func forceColor(t *testing.T) {
	t.Helper()

	oldNoColor := color.NoColor
	color.NoColor = false
	t.Setenv("NO_COLOR", "")
	t.Cleanup(func() { color.NoColor = oldNoColor })
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create stdout pipe: %v", err)
	}
	defer r.Close()

	os.Stdout = w
	defer func() { os.Stdout = oldStdout }()

	fn()

	if err := w.Close(); err != nil {
		t.Fatalf("failed to close stdout pipe: %v", err)
	}

	output, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("failed to read stdout pipe: %v", err)
	}
	return string(output)
}

func assertAvatarFieldOnSeparateLines(t *testing.T, output, label, value string) {
	t.Helper()
	normalized := stripANSI(output)
	want := "◆ " + label + "\n  " + value
	if !strings.Contains(normalized, want) {
		t.Fatalf("expected output to contain marker field %q and value %q on separate lines; got %q", label, value, output)
	}
}

func assertAvatarFieldUsesAccentBulletAndBoldLabel(t *testing.T, output, label string) {
	t.Helper()
	want := "\x1b[36m◆\x1b[0m \x1b[1m" + label + "\x1b[22m"
	if !strings.Contains(output, want) {
		t.Fatalf("expected output to contain accent marker and bold label %q; got %q", label, output)
	}
}

func stripANSI(output string) string {
	ansiPattern := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	return ansiPattern.ReplaceAllString(output, "")
}

func TestNewGenerateCmdFlags(t *testing.T) {
	cmd := newGenerateCmd()
	for _, flagName := range []string{
		"prompt",
		"subject-image",
		"background-image",
		"outfit-image",
		"style-image",
		"seed",
		"output",
		"no-save",
		"poll-interval",
	} {
		require.NotNil(t, cmd.Flags().Lookup(flagName), "expected flag --%s", flagName)
	}
}

func TestBuildGenerateAvatarRequest(t *testing.T) {
	tmpDir := t.TempDir()
	jpegBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00}
	webpBytes := []byte("RIFF\x24\x00\x00\x00WEBPVP8 \x18\x00\x00\x00\x00\x00\x00\x00")
	animWebpBytes := []byte("RIFF\x24\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00\x00")

	subjectPath := filepath.Join(tmpDir, "selfie.jpg")
	bgPath := filepath.Join(tmpDir, "office.png")
	outfitPath := filepath.Join(tmpDir, "blazer.webp")
	stylePath := filepath.Join(tmpDir, "style.jpg")
	animPath := filepath.Join(tmpDir, "anim.webp")
	badPath := filepath.Join(tmpDir, "bad.txt")

	require.NoError(t, os.WriteFile(subjectPath, jpegBytes, 0644))
	require.NoError(t, os.WriteFile(bgPath, pngBytes, 0644))
	require.NoError(t, os.WriteFile(outfitPath, webpBytes, 0644))
	require.NoError(t, os.WriteFile(stylePath, jpegBytes, 0644))
	require.NoError(t, os.WriteFile(animPath, animWebpBytes, 0644))
	require.NoError(t, os.WriteFile(badPath, []byte("not an image"), 0644))

	t.Run("zero-shot prompt only", func(t *testing.T) {
		body, err := buildGenerateAvatarRequest("A calm studio portrait", "", "", "", "", 0)
		require.NoError(t, err)
		require.NotNil(t, body.Prompt)
		assert.Equal(t, "A calm studio portrait", *body.Prompt)
		assert.Nil(t, body.SubjectImage)
		assert.Nil(t, body.ReferenceImages)
		assert.Nil(t, body.Seed)
	})

	t.Run("subject photo only without prompt", func(t *testing.T) {
		body, err := buildGenerateAvatarRequest("", subjectPath, "", "", "", 0)
		require.NoError(t, err)
		assert.Nil(t, body.Prompt)
		require.NotNil(t, body.SubjectImage)
		assert.Equal(t, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(jpegBytes), *body.SubjectImage)
		assert.Nil(t, body.ReferenceImages)
	})

	t.Run("subject photo with background, outfit, style refs and prompt", func(t *testing.T) {
		body, err := buildGenerateAvatarRequest("warm lighting", subjectPath, bgPath, outfitPath, stylePath, 0)
		require.NoError(t, err)
		require.NotNil(t, body.Prompt)
		assert.Equal(t, "warm lighting", *body.Prompt)
		require.NotNil(t, body.SubjectImage)
		require.NotNil(t, body.ReferenceImages)
		refs := *body.ReferenceImages
		require.Len(t, refs, 3)
		assert.Equal(t, api.Background, refs[0].Role)
		assert.True(t, strings.HasPrefix(refs[0].Data, "data:image/png;base64,"))
		assert.Equal(t, api.Outfit, refs[1].Role)
		assert.True(t, strings.HasPrefix(refs[1].Data, "data:image/webp;base64,"))
		assert.Equal(t, api.Style, refs[2].Role)
		assert.True(t, strings.HasPrefix(refs[2].Data, "data:image/jpeg;base64,"))
	})

	t.Run("zero-shot prompt with background reference", func(t *testing.T) {
		body, err := buildGenerateAvatarRequest("A software engineer", "", bgPath, "", "", 0)
		require.NoError(t, err)
		require.NotNil(t, body.Prompt)
		assert.Nil(t, body.SubjectImage)
		require.NotNil(t, body.ReferenceImages)
		require.Len(t, *body.ReferenceImages, 1)
		assert.Equal(t, api.Background, (*body.ReferenceImages)[0].Role)
	})

	t.Run("validation errors", func(t *testing.T) {
		cases := []struct {
			name      string
			prompt    string
			subject   string
			bg        string
			outfit    string
			style     string
			wantError string
		}{
			{
				name:      "missing both prompt and subject",
				wantError: "either --prompt or --subject-image is required",
			},
			{
				name:      "prompt too long",
				prompt:    strings.Repeat("a", 1001),
				wantError: "prompt is too long",
			},
			{
				name:      "missing subject file",
				subject:   filepath.Join(tmpDir, "missing.jpg"),
				wantError: "subject image: failed to read image file",
			},
			{
				name:      "unsupported image format",
				subject:   badPath,
				wantError: "only JPEG, PNG, and static WebP",
			},
			{
				name:      "animated webp rejected",
				prompt:    "test",
				outfit:    animPath,
				wantError: "animated WebP images are not supported",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := buildGenerateAvatarRequest(tc.prompt, tc.subject, tc.bg, tc.outfit, tc.style, 0)
				require.ErrorContains(t, err, tc.wantError)
			})
		}
	})
}
