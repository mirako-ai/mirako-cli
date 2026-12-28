package avatar

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mirako-ai/mirako-cli/internal/client"
	"github.com/mirako-ai/mirako-cli/internal/errors"
	"github.com/mirako-ai/mirako-cli/pkg/cmd/util"
	"github.com/mirako-ai/mirako-cli/pkg/ui"
	promptui "github.com/mirako-ai/mirako-cli/pkg/ui/prompt"
	"github.com/mirako-ai/mirako-go/api"
	"github.com/spf13/cobra"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func NewAvatarCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "avatar",
		Short: "Manage avatars",
		Long:  `Create, list, and manage AI avatars`,
	}

	cmd.AddCommand(newListCmd())
	cmd.AddCommand(newViewCmd())
	cmd.AddCommand(newGenerateCmd())
	cmd.AddCommand(newBuildCmd())
	cmd.AddCommand(newStatusCmd())
	cmd.AddCommand(deleteCmd)

	return cmd
}

func newListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List all avatars",
		Long:  `List all avatars for the current user`,
		RunE:  runList,
	}

	cmd.Flags().BoolP("json", "j", false, "Output in JSON format")

	return cmd
}

func runList(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	cfg, err := util.GetConfig(cmd)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	client, err := client.New(cfg)
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}

	resp, err := client.ListAvatars(ctx)
	if err != nil {
		if apiErr, ok := errors.IsAPIError(err); ok {
			return fmt.Errorf("%s", apiErr.GetUserFriendlyMessage())
		}
		return fmt.Errorf("failed to list avatars: %w", err)
	}

	useJSON, _ := cmd.Flags().GetBool("json")
	if useJSON {
		data, _ := json.MarshalIndent(resp, "", "  ")
		fmt.Println(string(data))
		return nil
	}

	if resp.Data == nil || len(*resp.Data) == 0 {
		fmt.Println("No avatars found")
		return nil
	}

	t := ui.NewAvatarTable(os.Stdout)
	for _, avatar := range *resp.Data {
		t.AddRow([]interface{}{
			avatar.Name,
			avatar.Id,
			avatar.Status,
			formatSupportedInteractiveModels(avatar.SupportedInteractiveModels),
			ui.FormatTimestamp(avatar.CreatedAt),
		})
	}
	t.Flush()
	return nil
}

func newViewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "view [avatar-id]",
		Short: "View avatar details",
		Long:  `View detailed information about a specific avatar`,
		Args:  cobra.ExactArgs(1),
		RunE:  runView,
	}
}

func runView(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	cfg, err := util.GetConfig(cmd)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	client, err := client.New(cfg)
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}

	avatarID := args[0]
	resp, err := client.GetAvatar(ctx, avatarID)
	if err != nil {
		if apiErr, ok := errors.IsAPIError(err); ok {
			return fmt.Errorf("%s", apiErr.GetUserFriendlyMessage())
		}
		return fmt.Errorf("failed to get avatar: %w", err)
	}

	printAvatarDetails(resp.Data)
	return nil
}

func printAvatarDetails(avatar api.AvatarResponse) {
	printViewField("ID", avatar.Id)
	printViewField("Name", avatar.Name)
	printViewField("Status", string(avatar.Status))
	printViewField("Created", avatar.CreatedAt.Local().Format("2006-01-02 15:04"))
	printViewField("User ID", avatar.UserId)
	printViewField("Supported Models", formatSupportedInteractiveModels(avatar.SupportedInteractiveModels))

	if avatar.Themes != nil && len(*avatar.Themes) > 0 {
		fmt.Println("Themes")
		fmt.Println()
		for _, theme := range *avatar.Themes {
			printViewField("Theme", theme.Name)
			if theme.KeyImage != nil {
				printViewField("Key Image", *theme.KeyImage)
			}
			if theme.LiveVideo != nil {
				printViewField("Live Video", *theme.LiveVideo)
			}
		}
	}
}

func printViewField(label, value string) {
	theme := promptui.DefaultTheme()
	fmt.Printf("%s %s\n", theme.Accent(theme.Symbols.ActiveStep), theme.Bold(label))
	fmt.Printf("  %s\n\n", formatViewValue(value))
}

func formatViewValue(value string) string {
	if value == "" {
		return ""
	}
	return strings.ReplaceAll(value, "\n", "\n  ")
}

func formatSupportedInteractiveModels(models *[]string) string {
	if models == nil || len(*models) == 0 {
		return "-"
	}

	return strings.Join(*models, ", ")
}

const maxAvatarInputImageBytes = 8 * 1024 * 1024

func newGenerateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Generate a new avatar",
		Long:  `Generate a new avatar using AI (from a text prompt and/or subject and reference images) and save it to disk`,
		RunE:  runGenerate,
	}

	cmd.Flags().StringP("prompt", "p", "", "Prompt for avatar generation or optional styling guidance (max 1000 characters; required unless --subject-image is provided)")
	cmd.Flags().String("subject-image", "", "Path to a subject photo (JPEG, PNG, or static WebP) whose facial identity the avatar should preserve")
	cmd.Flags().String("background-image", "", "Path to a background reference image (JPEG, PNG, or static WebP)")
	cmd.Flags().String("outfit-image", "", "Path to an outfit reference image (JPEG, PNG, or static WebP)")
	cmd.Flags().String("style-image", "", "Path to a visual style reference image (JPEG, PNG, or static WebP)")
	cmd.Flags().Int64P("seed", "s", 0, "Deprecated: Nano Banana 3 does not support seeds (omit or use 0)")
	cmd.Flags().StringP("output", "o", "", "Output file path for the generated avatar (e.g., ./output/avatar.jpg)")
	cmd.Flags().BoolP("no-save", "n", false, "Skip saving the image to disk")
	cmd.Flags().IntP("poll-interval", "i", 2, "Polling interval in seconds for checking status")

	return cmd
}

func detectAvatarImageMIME(data []byte) (string, error) {
	switch {
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "image/jpeg", nil
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}):
		return "image/png", nil
	case len(data) >= 16 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		if string(data[12:16]) == "VP8X" && len(data) > 20 && data[20]&0x02 != 0 {
			return "", fmt.Errorf("animated WebP images are not supported")
		}
		return "image/webp", nil
	default:
		return "", fmt.Errorf("only JPEG, PNG, and static WebP images are supported")
	}
}

func encodeAvatarImageToDataURL(imagePath string) (string, error) {
	imageData, err := os.ReadFile(imagePath)
	if err != nil {
		return "", fmt.Errorf("failed to read image file %s: %w", imagePath, err)
	}
	if len(imageData) == 0 {
		return "", fmt.Errorf("image file %s is empty", imagePath)
	}
	if len(imageData) > maxAvatarInputImageBytes {
		return "", fmt.Errorf("image file %s exceeds maximum size of %d MiB", imagePath, maxAvatarInputImageBytes/(1024*1024))
	}

	contentType, err := detectAvatarImageMIME(imageData)
	if err != nil {
		return "", fmt.Errorf("invalid image file %s: %w", imagePath, err)
	}

	return fmt.Sprintf("data:%s;base64,%s", contentType, base64.StdEncoding.EncodeToString(imageData)), nil
}

func buildGenerateAvatarRequest(
	prompt string,
	subjectImagePath string,
	backgroundImagePath string,
	outfitImagePath string,
	styleImagePath string,
	seed int64,
) (api.GenerateAvatarAsyncJSONRequestBody, error) {
	trimmedPrompt := strings.TrimSpace(prompt)
	trimmedSubject := strings.TrimSpace(subjectImagePath)
	if trimmedPrompt == "" && trimmedSubject == "" {
		return api.GenerateAvatarAsyncJSONRequestBody{}, fmt.Errorf("either --prompt or --subject-image is required")
	}
	if len(prompt) > 1000 {
		return api.GenerateAvatarAsyncJSONRequestBody{}, fmt.Errorf("prompt is too long (max 1000 characters, got %d)", len(prompt))
	}

	body := api.GenerateAvatarAsyncJSONRequestBody{}
	if trimmedPrompt != "" {
		p := prompt
		body.Prompt = &p
	}
	if seed != 0 {
		s := seed
		body.Seed = &s
	}

	if trimmedSubject != "" {
		encoded, err := encodeAvatarImageToDataURL(trimmedSubject)
		if err != nil {
			return api.GenerateAvatarAsyncJSONRequestBody{}, fmt.Errorf("subject image: %w", err)
		}
		body.SubjectImage = &encoded
	}

	refInputs := []struct {
		role api.ReferenceImageRole
		flag string
		path string
	}{
		{role: api.Background, flag: "background-image", path: strings.TrimSpace(backgroundImagePath)},
		{role: api.Outfit, flag: "outfit-image", path: strings.TrimSpace(outfitImagePath)},
		{role: api.Style, flag: "style-image", path: strings.TrimSpace(styleImagePath)},
	}

	var refs []api.ReferenceImage
	for _, ref := range refInputs {
		if ref.path == "" {
			continue
		}
		encoded, err := encodeAvatarImageToDataURL(ref.path)
		if err != nil {
			return api.GenerateAvatarAsyncJSONRequestBody{}, fmt.Errorf("%s: %w", ref.flag, err)
		}
		refs = append(refs, api.ReferenceImage{
			Role: ref.role,
			Data: encoded,
		})
	}
	if len(refs) > 0 {
		body.ReferenceImages = &refs
	}

	return body, nil
}

func runGenerate(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	cfg, err := util.GetConfig(cmd)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	prompt, _ := cmd.Flags().GetString("prompt")
	subjectImagePath, _ := cmd.Flags().GetString("subject-image")
	backgroundImagePath, _ := cmd.Flags().GetString("background-image")
	outfitImagePath, _ := cmd.Flags().GetString("outfit-image")
	styleImagePath, _ := cmd.Flags().GetString("style-image")
	outputPath, _ := cmd.Flags().GetString("output")
	noSave, _ := cmd.Flags().GetBool("no-save")
	pollInterval, _ := cmd.Flags().GetInt("poll-interval")
	seed, _ := cmd.Flags().GetInt64("seed")

	reqBody, err := buildGenerateAvatarRequest(
		prompt,
		subjectImagePath,
		backgroundImagePath,
		outfitImagePath,
		styleImagePath,
		seed,
	)
	if err != nil {
		return err
	}

	client, err := client.New(cfg)
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}

	// Start generation
	fmt.Printf("🚀 Starting avatar generation...\n")
	resp, err := client.GenerateAvatar(ctx, reqBody)
	if err != nil {
		if apiErr, ok := errors.IsAPIError(err); ok {
			return fmt.Errorf("%s", apiErr.GetUserFriendlyMessage())
		}
		return fmt.Errorf("failed to generate avatar: %w", err)
	}

	if resp.Data == nil {
		return fmt.Errorf("unexpected response from server")
	}

	taskID := resp.Data.TaskId
	fmt.Printf("✅ Avatar generation started!\n")
	fmt.Printf("   Task ID: %s\n", taskID)

	// Poll for status until complete
	fmt.Printf("⏳ Waiting for generation to complete...\n")

	// Use separate tickers for polling and spinner animation
	pollTicker := time.NewTicker(time.Duration(pollInterval) * time.Second)
	spinnerTicker := time.NewTicker(100 * time.Millisecond) // Smooth spinner animation
	defer pollTicker.Stop()
	defer spinnerTicker.Stop()

	spinnerIndex := 0
	currentStatus := "PROCESSING" // Initial status
	clearLine := "\r\033[K"       // ANSI escape codes to clear the line

	for {
		select {
		case <-ctx.Done():
			fmt.Print(clearLine) // Clear the spinner line
			return fmt.Errorf("operation cancelled: %w", ctx.Err())
		case <-pollTicker.C:
			statusResp, err := client.GetAvatarStatus(ctx, taskID)
			if err != nil {
				fmt.Print(clearLine) // Clear the spinner line
				if apiErr, ok := errors.IsAPIError(err); ok {
					return fmt.Errorf("%s", apiErr.GetUserFriendlyMessage())
				}
				return fmt.Errorf("failed to check status: %w", err)
			}

			if statusResp.Data == nil {
				fmt.Print(clearLine) // Clear the spinner line
				return fmt.Errorf("unexpected response from server")
			}

			currentStatus = string(statusResp.Data.Status)

			if statusResp.Data.Status == api.GenerateAvatarTaskOutputStatusCOMPLETED {
				fmt.Print(clearLine) // Clear the spinner line
				fmt.Printf("✅ Generation completed!\n")

				if statusResp.Data.Image != nil {
					if noSave {
						fmt.Printf("📸 Image generated (%d bytes) - skipping save due to --no-save flag\n", len(*statusResp.Data.Image))
						return nil
					}

					// Save the image
					imageData := *statusResp.Data.Image

					// Determine output path
					if outputPath == "" {
						now := time.Now()
						timestamp := fmt.Sprintf("%s_%03d", now.Format("20060102_150405"), now.Nanosecond()/1000000)
						defaultFilename := fmt.Sprintf("avatar_%s.jpg", timestamp)
						outputPath = filepath.Join(cfg.DefaultSavePath, defaultFilename)
					}

					// Ensure .jpg extension
					if !strings.HasSuffix(strings.ToLower(outputPath), ".jpg") && !strings.HasSuffix(strings.ToLower(outputPath), ".jpeg") {
						outputPath += ".jpg"
					}

					// Decode base64 image
					// Remove data URL prefix if present
					if strings.HasPrefix(imageData, "data:image") {
						commaIndex := strings.Index(imageData, ",")
						if commaIndex != -1 {
							imageData = imageData[commaIndex+1:]
						}
					}

					decodedImage, err := base64.StdEncoding.DecodeString(imageData)
					if err != nil {
						return fmt.Errorf("failed to decode image data: %w", err)
					}

					// Create directory if it doesn't exist
					dir := filepath.Dir(outputPath)
					if err := os.MkdirAll(dir, 0755); err != nil {
						return fmt.Errorf("failed to create directory: %w", err)
					}

					// Save the file
					if err := os.WriteFile(outputPath, decodedImage, 0644); err != nil {
						return fmt.Errorf("failed to save image: %w", err)
					}

					fmt.Printf("💾 Image saved to: %s\n", outputPath)
				}

				return nil
			} else if statusResp.Data.Status == api.GenerateAvatarTaskOutputStatusFAILED || statusResp.Data.Status == api.GenerateAvatarTaskOutputStatusCANCELED || statusResp.Data.Status == api.GenerateAvatarTaskOutputStatusTIMEDOUT {
				fmt.Print(clearLine) // Clear the spinner line
				return fmt.Errorf("avatar generation failed with status: %s", statusResp.Data.Status)
			}
			// Update status but don't draw here - spinner ticker handles animation
		case <-spinnerTicker.C:
			// Update spinner animation smoothly
			frame := spinnerFrames[spinnerIndex%len(spinnerFrames)]
			fmt.Printf("\r\033[K%s Status: %s", frame, currentStatus)
			spinnerIndex++
		}
	}
}

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status [task-id]",
		Short: "Check avatar generation status",
		Long:  `Check the status of an avatar generation task`,
		Args:  cobra.ExactArgs(1),
		RunE:  runStatus,
	}
}

func runStatus(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	cfg, err := util.GetConfig(cmd)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	taskID := args[0]

	client, err := client.New(cfg)
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}

	resp, err := client.GetAvatarStatus(ctx, taskID)
	if err != nil {
		if apiErr, ok := errors.IsAPIError(err); ok {
			return fmt.Errorf("%s", apiErr.GetUserFriendlyMessage())
		}
		return fmt.Errorf("failed to get status: %w", err)
	}

	if resp.Data == nil {
		return fmt.Errorf("unexpected response from server")
	}

	fmt.Printf("Task ID: %s\n", resp.Data.TaskId)

	if resp.Data.Image != nil {
		fmt.Printf("✅ Avatar generated successfully!\n")
		fmt.Printf("   Image: %d bytes\n", len(*resp.Data.Image))

		// Ask user if they want to save the image
		reader := bufio.NewReader(os.Stdin)
		fmt.Print("\nWould you like to save the generated image? (Y/n): ")
		response, _ := reader.ReadString('\n')
		response = strings.TrimSpace(strings.ToLower(response))

		if response == "" || response == "y" || response == "yes" {
			// Generate default filename
			defaultFilename := fmt.Sprintf("avatar_%s.jpg", taskID)
			defaultPath := filepath.Join(cfg.DefaultSavePath, defaultFilename)

			// Ask for save location
			fmt.Printf("Enter save path [%s]: ", defaultPath)
			savePath, _ := reader.ReadString('\n')
			savePath = strings.TrimSpace(savePath)

			if savePath == "" {
				savePath = defaultPath
			}

			// Ensure the path ends with .jpg
			if !strings.HasSuffix(strings.ToLower(savePath), ".jpg") && !strings.HasSuffix(strings.ToLower(savePath), ".jpeg") {
				savePath += ".jpg"
			}

			// Decode base64 image
			imageData := *resp.Data.Image
			// Remove data URL prefix if present
			if strings.HasPrefix(imageData, "data:image") {
				commaIndex := strings.Index(imageData, ",")
				if commaIndex != -1 {
					imageData = imageData[commaIndex+1:]
				}
			}

			decodedImage, err := base64.StdEncoding.DecodeString(imageData)
			if err != nil {
				return fmt.Errorf("failed to decode image data: %w", err)
			}

			// Create directory if it doesn't exist
			dir := filepath.Dir(savePath)
			if err := os.MkdirAll(dir, 0755); err != nil {
				return fmt.Errorf("failed to create directory: %w", err)
			}

			// Save the file
			if err := os.WriteFile(savePath, decodedImage, 0644); err != nil {
				return fmt.Errorf("failed to save image: %w", err)
			}

			fmt.Printf("✅ Image saved to: %s\n", savePath)
		} else {
			fmt.Println("Image not saved.")
		}
	}

	return nil
}

func newBuildCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Build a new avatar from image",
		Long:  `Build a new avatar from a base image, which then you can generate images and create interactive with it.`,
		RunE:  runBuild,
	}

	cmd.Flags().StringP("name", "n", "", "Name for the new avatar")
	cmd.Flags().StringP("image", "i", "", "Path to the base image file")
	cmd.Flags().IntP("poll-interval", "p", 10, "Polling interval in seconds for checking status")

	return cmd
}

func runBuild(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	cfg, err := util.GetConfig(cmd)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	name, _ := cmd.Flags().GetString("name")
	if name == "" {
		return fmt.Errorf("name is required. Use --name flag")
	}

	imagePath, _ := cmd.Flags().GetString("image")
	if imagePath == "" {
		return fmt.Errorf("image path is required. Use --image flag")
	}

	pollInterval, _ := cmd.Flags().GetInt("poll-interval")

	// Read and encode the image file
	imageData, err := os.ReadFile(imagePath)
	if err != nil {
		return fmt.Errorf("failed to read image file: %w", err)
	}

	// Encode as base64
	encodedImage := base64.StdEncoding.EncodeToString(imageData)

	client, err := client.New(cfg)
	if err != nil {
		return fmt.Errorf("failed to create client: %w", err)
	}

	// Start build
	fmt.Printf("🚀 Starting avatar build...\n")
	resp, err := client.BuildAvatar(ctx, name, encodedImage)
	if err != nil {
		if apiErr, ok := errors.IsAPIError(err); ok {
			return fmt.Errorf("%s", apiErr.GetUserFriendlyMessage())
		}
		return fmt.Errorf("failed to build avatar: %w", err)
	}

	if resp.Data == nil {
		return fmt.Errorf("unexpected response from server")
	}

	avatarID := resp.Data.AvatarId
	fmt.Printf("✅ Avatar build started!\n")
	fmt.Printf("   Avatar ID: %s\n", avatarID)

	// Provide helpful guidance instead of prompting
	fmt.Printf("\n⏳ Avatar build in progress...\n")
	fmt.Printf("\n💡 Check the avatar build status anytime with:\n")
	fmt.Printf("   mirako avatar list\n")
	fmt.Printf("\n  Or view details for this avatar with:\n")
	fmt.Printf("   mirako avatar view %s\n", avatarID)
	fmt.Printf("\n✅ You can safely quit this program now (Ctrl+C).\n")

	// Use separate tickers for polling and spinner animation
	pollTicker := time.NewTicker(time.Duration(pollInterval) * time.Second)
	spinnerTicker := time.NewTicker(100 * time.Millisecond) // Smooth spinner animation
	defer pollTicker.Stop()
	defer spinnerTicker.Stop()

	spinnerIndex := 0
	currentStatus := "PENDING" // Initial status for avatar build
	clearLine := "\r\033[K"    // ANSI escape codes to clear the line

	for {
		select {
		case <-ctx.Done():
			fmt.Print(clearLine) // Clear the spinner line
			return fmt.Errorf("operation cancelled: %w", ctx.Err())
		case <-pollTicker.C:
			avatarResp, err := client.GetAvatar(ctx, avatarID)
			if err != nil {
				fmt.Print(clearLine) // Clear the spinner line
				if apiErr, ok := errors.IsAPIError(err); ok {
					return fmt.Errorf("%s", apiErr.GetUserFriendlyMessage())
				}
				return fmt.Errorf("failed to check avatar status: %w", err)
			}

			if avatarResp == nil {
				fmt.Print(clearLine) // Clear the spinner line
				return fmt.Errorf("unexpected response from server")
			}

			currentStatus = string(avatarResp.Data.Status)

			if avatarResp.Data.Status == api.READY {
				fmt.Print(clearLine) // Clear the spinner line
				fmt.Printf("✅ Avatar build completed!\n")
				fmt.Printf("   Avatar ID: %s\n", avatarID)
				fmt.Printf("\n💡 Tip: You can view all your avatars with:\n")
				fmt.Printf("   mirako avatar list\n")
				return nil
			} else if avatarResp.Data.Status == api.ERROR {
				fmt.Print(clearLine) // Clear the spinner line
				return fmt.Errorf("avatar build failed with status: %s", avatarResp.Data.Status)
			}
			// Continue polling for other statuses (PENDING, BUILDING)
		case <-spinnerTicker.C:
			// Update spinner animation smoothly
			frame := spinnerFrames[spinnerIndex%len(spinnerFrames)]
			fmt.Printf("\r\033[K%s Status: %s", frame, currentStatus)
			spinnerIndex++
		}
	}
}
