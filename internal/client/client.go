package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mirako-ai/mirako-cli/internal/config"
	"github.com/mirako-ai/mirako-cli/internal/errors"
	"github.com/mirako-ai/mirako-go/api"
	sdkclient "github.com/mirako-ai/mirako-go/client"
)

const mediaUploadTimeout = 2 * time.Hour

type Client struct {
	sdkClient       *sdkclient.Client
	uploadSDKClient *sdkclient.Client
}

func New(cfg *config.Config) (*Client, error) {
	if !cfg.IsAuthenticated() {
		return nil, fmt.Errorf("API token is required. Run 'mirako auth login' to authenticate")
	}

	sdkClient, err := sdkclient.NewClient(
		sdkclient.WithAPIKey(cfg.APIToken),
		sdkclient.WithBaseURL(cfg.APIURL),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create API client: %w", err)
	}

	// Large media uploads need substantially longer than the SDK's default
	// 60-second timeout while still retaining a finite upper bound.
	uploadSDKClient, err := sdkclient.NewClient(
		sdkclient.WithAPIKey(cfg.APIToken),
		sdkclient.WithBaseURL(cfg.APIURL),
		sdkclient.WithHTTPClient(&http.Client{Timeout: mediaUploadTimeout}),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create upload API client: %w", err)
	}

	return &Client{
		sdkClient:       sdkClient,
		uploadSDKClient: uploadSDKClient,
	}, nil
}

func handleHTTPResponse(resp *http.Response, context string) error {
	if resp == nil {
		return errors.NewAPIError(0, "no response received", context)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return errors.HandleHTTPError(resp, context)
}

func parseJSONResponse(resp *http.Response, target interface{}) error {
	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}
	if err := json.Unmarshal(bodyBytes, target); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}
	return nil
}

func (c *Client) ListAgents(ctx context.Context) (*api.ListAgentsApiResponseBody, error) {
	resp, err := c.sdkClient.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "list agents"); err != nil {
		return nil, err
	}

	var result api.ListAgentsApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetAgent(ctx context.Context, agentID string) (*api.GetAgentApiResponseBody, error) {
	resp, err := c.sdkClient.GetAgent(ctx, agentID)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "get agent"); err != nil {
		return nil, err
	}

	var result api.GetAgentApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) CreateAgent(ctx context.Context, body api.CreateAgentJSONRequestBody) (*api.CreateAgentApiResponseBody, error) {
	bodyBytes, err := marshalJSONOmitNullFields(body)
	if err != nil {
		return nil, err
	}

	resp, err := c.sdkClient.CreateAgentWithBody(ctx, "application/json", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "create agent"); err != nil {
		return nil, err
	}

	var result api.CreateAgentApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) CreateAgentRoute(ctx context.Context, agentID string, body api.CreateAgentRouteJSONRequestBody) (*api.CreateAgentRouteApiResponseBody, error) {
	resp, err := c.sdkClient.CreateAgentRoute(ctx, agentID, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "create agent route"); err != nil {
		return nil, err
	}

	var result api.CreateAgentRouteApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) ListOwnerAgentRoutes(ctx context.Context) (*api.ListAgentRoutesApiResponseBody, error) {
	resp, err := c.sdkClient.ListOwnerAgentRoutes(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "list agent routes"); err != nil {
		return nil, err
	}

	var result api.ListAgentRoutesApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetAgentRoute(ctx context.Context, routeID string) (*api.GetAgentRouteApiResponseBody, error) {
	resp, err := c.sdkClient.GetAgentRoute(ctx, routeID)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "get agent route"); err != nil {
		return nil, err
	}

	var result api.GetAgentRouteApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) RevokeAgentRoute(ctx context.Context, routeID string) (*api.RevokeAgentRouteApiResponseBody, error) {
	resp, err := c.sdkClient.RevokeAgentRoute(ctx, routeID)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "revoke agent route"); err != nil {
		return nil, err
	}

	var result api.RevokeAgentRouteApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func marshalJSONOmitNullFields(value interface{}) ([]byte, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}

	var payload interface{}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	removeNullJSONFields(payload)
	return json.Marshal(payload)
}

func removeNullJSONFields(value interface{}) {
	switch typed := value.(type) {
	case map[string]interface{}:
		for key, child := range typed {
			if child == nil {
				delete(typed, key)
				continue
			}
			removeNullJSONFields(child)
		}
	case []interface{}:
		for _, child := range typed {
			removeNullJSONFields(child)
		}
	}
}

func (c *Client) DeleteAgent(ctx context.Context, agentID string) error {
	resp, err := c.sdkClient.DeleteAgent(ctx, agentID)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return handleHTTPResponse(resp, "delete agent")
}

func (c *Client) ListAvatars(ctx context.Context) (*api.GetUserAvatarListApiResponseBody, error) {
	resp, err := c.sdkClient.GetUserAvatarList(ctx)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "list avatars"); err != nil {
		return nil, err
	}

	var result api.GetUserAvatarListApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetAvatar(ctx context.Context, id string) (*api.GetAvatarApiResponseBody, error) {
	resp, err := c.sdkClient.GetAvatarById(ctx, id)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "get avatar"); err != nil {
		return nil, err
	}

	var result api.GetAvatarApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GenerateAvatar(ctx context.Context, body api.GenerateAvatarAsyncJSONRequestBody) (*api.AsyncGenerateAvatarApiResponseBody, error) {
	bodyBytes, err := marshalJSONOmitNullFields(body)
	if err != nil {
		return nil, err
	}

	resp, err := c.sdkClient.GenerateAvatarAsyncWithBody(ctx, "application/json", bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "generate avatar"); err != nil {
		return nil, err
	}

	var result api.AsyncGenerateAvatarApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetAvatarStatus(ctx context.Context, taskID string) (*api.GenerateAvatarStatusApiResponseBody, error) {
	resp, err := c.sdkClient.GetAvatarGenerationStatus(ctx, taskID)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "get avatar status"); err != nil {
		return nil, err
	}

	var result api.GenerateAvatarStatusApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DeleteAvatar(ctx context.Context, avatarID string) error {
	resp, err := c.sdkClient.DeleteAvatar(ctx, avatarID)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return handleHTTPResponse(resp, "delete avatar")
}

func (c *Client) BuildAvatar(ctx context.Context, name, image string) (*api.AsyncBuildApiResponseBody, error) {
	body := api.BuildAvatarAsyncJSONRequestBody{
		Name:  name,
		Image: image,
	}
	resp, err := c.sdkClient.BuildAvatarAsync(ctx, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "build avatar"); err != nil {
		return nil, err
	}

	var result api.AsyncBuildApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GenerateImage(ctx context.Context, prompt string, aspectRatio api.AsyncGenerateImageApiRequestBodyAspectRatio, seed *int32, images *[]api.LabeledImage) (*api.AsyncGenerateImageApiResponseBody, error) {
	body := api.GenerateImageAsyncJSONRequestBody{
		Prompt:      prompt,
		AspectRatio: aspectRatio,
		Seed:        seed,
		Images:      images,
	}
	resp, err := c.sdkClient.GenerateImageAsync(ctx, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "generate image"); err != nil {
		return nil, err
	}

	var result api.AsyncGenerateImageApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GenerateImageSync(ctx context.Context, prompt string, aspectRatio api.GenerateImageApiRequestBodyAspectRatio, seed *int32, images *[]api.LabeledImage) (*api.GenerateImageApiResponseBody, error) {
	body := api.GenerateImageJSONRequestBody{
		Prompt:      prompt,
		AspectRatio: aspectRatio,
		Seed:        seed,
		Images:      images,
	}
	resp, err := c.sdkClient.GenerateImage(ctx, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "generate image synchronously"); err != nil {
		return nil, err
	}

	var result api.GenerateImageApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetImageStatus(ctx context.Context, taskID string) (*api.GenerateImageStatusApiResponseBody, error) {
	resp, err := c.sdkClient.GetImageGenerationStatus(ctx, taskID)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "get image status"); err != nil {
		return nil, err
	}

	var result api.GenerateImageStatusApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) SpeechToText(ctx context.Context, audio string) (*api.STTApiResponseBody, error) {
	body := api.ConvertSpeechToTextJSONRequestBody{
		Audio: audio,
	}
	resp, err := c.sdkClient.ConvertSpeechToText(ctx, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "speech to text"); err != nil {
		return nil, err
	}

	var result api.STTApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) TextToSpeech(ctx context.Context, text, voiceProfileID, returnType string, chineseLanguage *api.TTSApiRequestBodyChineseLanguage, opts *api.TTSParams) (*api.TTSApiResponseBody, error) {
	body := api.ConvertTextToSpeechJSONRequestBody{
		Text:            text,
		VoiceProfileId:  voiceProfileID,
		ReturnType:      api.TTSApiRequestBodyReturnType(returnType),
		ChineseLanguage: chineseLanguage,
		Opts:            opts,
	}
	resp, err := c.sdkClient.ConvertTextToSpeech(ctx, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "text to speech"); err != nil {
		return nil, err
	}

	var result api.TTSApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GenerateTalkingAvatar(ctx context.Context, audio, image string) (*api.AsyncGenerateTalkingAvatarApiResponseBody, error) {
	body := api.GenerateTalkingAvatarAsyncJSONRequestBody{
		Audio: audio,
		Image: image,
	}
	resp, err := c.sdkClient.GenerateTalkingAvatarAsync(ctx, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "generate talking avatar video"); err != nil {
		return nil, err
	}

	var result api.AsyncGenerateTalkingAvatarApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GenerateAvatarMotion(ctx context.Context, audio, image, positivePrompt, negativePrompt string) (*api.AsyncGenerateAvatarMotionApiResponseBody, error) {
	body := api.GenerateAvatarMotionAsyncJSONRequestBody{
		Audio:          audio,
		Image:          image,
		PositivePrompt: positivePrompt,
		NegativePrompt: negativePrompt,
	}
	resp, err := c.sdkClient.GenerateAvatarMotionAsync(ctx, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "generate avatar motion video"); err != nil {
		return nil, err
	}

	var result api.AsyncGenerateAvatarMotionApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetAvatarMotionStatus(ctx context.Context, taskID string) (*api.GenerateAvatarMotionStatusApiResponseBody, error) {
	resp, err := c.sdkClient.GetAvatarMotionGenerationStatus(ctx, taskID)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "get avatar motion video status"); err != nil {
		return nil, err
	}

	var result api.GenerateAvatarMotionStatusApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetTalkingAvatarStatus(ctx context.Context, taskID string) (*api.GenerateTalkingAvatarStatusApiResponseBody, error) {
	resp, err := c.sdkClient.GetTalkingAvatarGenerationStatus(ctx, taskID)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "get talking avatar video status"); err != nil {
		return nil, err
	}

	var result api.GenerateTalkingAvatarStatusApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) ListPremadeProfiles(ctx context.Context) (*api.GetPremadeProfilesApiResponseBody, error) {
	resp, err := c.sdkClient.GetPremadeVoiceProfiles(ctx)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "list voice profiles"); err != nil {
		return nil, err
	}

	var result api.GetPremadeProfilesApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) ListVoiceProfiles(ctx context.Context) (*api.GetVoiceProfilesApiResponseBody, error) {
	resp, err := c.sdkClient.GetUserVoiceProfiles(ctx)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "list custom voice profiles"); err != nil {
		return nil, err
	}

	var result api.GetVoiceProfilesApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetVoiceProfile(ctx context.Context, profileID string) (*api.GetVoiceProfileApiResponseBody, error) {
	resp, err := c.sdkClient.GetVoiceProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := handleHTTPResponse(resp, "get voice profile"); err != nil {
		return nil, err
	}

	var result api.GetVoiceProfileApiResponseBody
	if err := parseJSONResponse(resp, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DeleteVoiceProfile(ctx context.Context, profileID string) error {
	resp, err := c.sdkClient.DeleteVoiceProfile(ctx, profileID)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return handleHTTPResponse(resp, "delete voice profile")
}
