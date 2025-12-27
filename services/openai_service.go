package services

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"phishsheriff/common/logging"

	"github.com/sashabaranov/go-openai"
)

// OpenAIService handles OpenAI API interactions for email template generation
type OpenAIService struct {
	client *openai.Client
}

// NewOpenAIService creates a new OpenAI service instance
func NewOpenAIService() *OpenAIService {
	apiKey := os.Getenv("OPENAI_API_KEY")

	client := openai.NewClient(apiKey)
	return &OpenAIService{
		client: client,
	}
}

// GenerateEmailTemplate generates an HTML email template using OpenAI
func (s *OpenAIService) GenerateEmailTemplate(subject, details, colorScheme string) (string, error) {
	// Build the prompt (includes logo instructions)
	prompt, approvedLogos := s.buildPrompt(subject, details, colorScheme)

	// Log which prompt was used (for debugging)
	logging.Debugf("Prompt for email template generation %v", prompt)

	// Create the chat completion request
	resp, err := s.client.CreateChatCompletion(
		context.Background(),
		openai.ChatCompletionRequest{
			Model: "gpt-5", // Using gpt-5-nano as specified in the Python code
			Messages: []openai.ChatCompletionMessage{
				{
					Role:    openai.ChatMessageRoleSystem,
					Content: "You are a master at writing professional corporate HTML emails.",
				},
				{
					Role:    openai.ChatMessageRoleUser,
					Content: prompt,
				},
			},
		},
	)

	if err != nil {
		logging.Debugf("OpenAI error: %v", err)
		return "", fmt.Errorf("failed to generate email template: %w", err)
	}

	if len(resp.Choices) == 0 {
		logging.Debugf("OpenAI no response")
		return "", fmt.Errorf("no response from OpenAI")
	}

	template := resp.Choices[0].Message.Content
	logging.Debugf("OpenAI response: %v", resp.Choices)
	logging.Debugf("OpenAI First response: %v", template)

	sanitized, err := enforceApprovedLogos(template, approvedLogos)
	if err != nil {
		logging.Warnf("OpenAI template sanitization failed: %v", err)
		return "", err
	}

	return sanitized, nil
}

// buildPrompt constructs the prompt based on requirements
func (s *OpenAIService) buildPrompt(subject, details, colorScheme string) (string, []LogoAsset) {
	// Use default prompt for all email template generation
	promptTemplate := s.getDefaultPrompt()

	// Get color scheme information
	primaryColor, secondaryColor, accentColor := s.getColorSchemeColors(colorScheme)

	selectedLogos := selectLogos(subject, details, 3)

	logging.Debugf("OpenAIService: Selected %d logos for subject='%s', details='%s'", len(selectedLogos), subject, details)
	for i, logo := range selectedLogos {
		logging.Debugf("OpenAIService: Logo %d: %s -> %s", i+1, logo.Name, logo.URL)
	}
	logoInstructions := buildLogoInstruction(selectedLogos)
	logging.Debugf("OpenAIService: Logo instructions: %s", logoInstructions)

	// Replace placeholders
	promptTemplate = fmt.Sprintf(promptTemplate, subject, details, primaryColor, secondaryColor, accentColor, logoInstructions)

	return promptTemplate, selectedLogos
}

// getDefaultPrompt returns a default prompt template if category-specific prompt is not found
func (s *OpenAIService) getDefaultPrompt() string {
	return `You are a master of professional, trustworthy HTML email template design for internal corporate communications. Your task is to generate a visually appealing, fully responsive HTML email template based on provided input parameters.

Requirements:
- Use only email-safe HTML with inline CSS compatible with all major email clients (Outlook, Gmail, etc.).
- Apply the primary color for call-to-action buttons and main accents.
- Use the secondary color for background sections, dividers, or secondary buttons.
- Use the accent color for highlights, icons, and emphasized text.
- Layout should use tables for maximum compatibility.
- Header structure (IMPORTANT):
  * If approved logos are provided: Use the logo AS the header (centered, no colored header band). The logo should be the first visual element, replacing any header band.
  * If no approved logos are provided: Use a colored header band with the email subject/title in the primary color.
- Structure the template with: header (logo OR header band), greeting, body paragraphs, a call-to-action button, contact metadata, closing statement, signature, and footer with company reminders.
- Design must be modern, professional, with clean typography, proper spacing, and layout.
- Ensure the email is mobile-responsive.
- Incorporate relevant placeholders as needed. 
- Output only the complete, ready-to-use HTML code wrapped between <HTML_FRAGMENT> and </HTML_FRAGMENT>, with no extra tags, comments, or explanation.
- Logo usage (when provided):
  * Include exactly ONE <img> element as the header that uses one of the approved URLs verbatim. Never invent or modify URLs.
  * Center the logo horizontally with appropriate padding (20-30px top/bottom).
  * Give the image meaningful alt text and constrain width to <=200px with inline CSS (height:auto to maintain aspect ratio).
  * The logo should stand alone as the header - no colored background band behind it.
- Never reference external resources besides the approved logo URL and inline styles.

Write a professional internal corporate email template in HTML format.

Input parameters:
- Topic: %s
- Mail details: %s
- Primary color: %s
- Secondary color: %s
- Accent color: %s

Use the placeholders from the following list as applicable:
Username, LandingPageURL, Company_email, Department, Manager_name, Manager_email, HR_Manager, Current_month, Current_year, Next_year, Current_day, Next_day, Previous_year, Current_time, Estimated_time, Future_date.

Approved logos you may choose from (use at most one):
%s

Generate a well-structured, polished email template that fits the topic and mail details, using the specified colors for styling.`
}

// GenerateFallbackTemplate creates a simple fallback template if OpenAI fails
func (s *OpenAIService) GenerateFallbackTemplate(subject, details, category string) string {
	return fmt.Sprintf(`<h1>%s</h1>
<p>Dear {target},</p>
<p>%s</p>
<p><a href="{cta_url}" style="display:inline-block;padding:12px 18px;border:1px solid #0ea5e9;border-radius:8px;text-decoration:none;background-color:#0ea5e9;color:white;font-weight:bold" aria-label="Click to proceed">Click Here</a></p>
<p>Best regards,<br>{company}</p>`, subject, details)
}

// getColorSchemeColors returns primary, secondary, and accent colors based on color scheme
func (s *OpenAIService) getColorSchemeColors(colorScheme string) (string, string, string) {
	switch colorScheme {
	case "purple":
		return "purple", "light purple", "violet"
	case "green":
		return "green", "light green", "emerald"
	case "orange":
		return "orange", "light orange", "amber"
	case "black":
		return "black", "dark gray", "charcoal"
	case "minimal":
		return "gray", "light gray", "silver"
	case "red":
		return "red", "light red", "crimson"
	case "yellow":
		return "yellow", "light yellow", "gold"
	case "pink":
		return "pink", "light pink", "rose"
	default: // blue
		return "blue", "light blue", "sky blue"
	}
}

// selectLogos chooses the best matching logos from the registry.
func selectLogos(subject, details string, limit int) []LogoAsset {
	registry := GetLogoRegistry()
	if registry == nil {
		return nil
	}
	return registry.Match(subject, details, limit)
}

// buildLogoInstruction formats the approved logos section of the prompt.
func buildLogoInstruction(logos []LogoAsset) string {
	if len(logos) == 0 {
		return "None provided. Do NOT include any logos or images."
	}

	var builder strings.Builder
	for idx, logo := range logos {
		fmt.Fprintf(&builder, "%d. Name: \"%s\" — URL: %s\n", idx+1, logo.Name, logo.URL)
	}
	builder.WriteString("Use the URL exactly as provided. If none of these logos fit naturally, omit images entirely.")
	return builder.String()
}

var (
	imgTagRegex  = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	srcAttrRegex = regexp.MustCompile(`(?is)src\s*=\s*("(.*?)"|'(.*?)')`)
)

// enforceApprovedLogos removes any <img> tags that are not on the approved list
// and limits the template to a single logo image.
func enforceApprovedLogos(htmlFragment string, approved []LogoAsset) (string, error) {
	if htmlFragment == "" {
		return htmlFragment, nil
	}

	allowed := map[string]LogoAsset{}
	for _, logo := range approved {
		allowed[strings.ToLower(strings.TrimSpace(logo.URL))] = logo
	}

	if len(allowed) == 0 {
		// No logos were provided; strip all images to avoid hallucinated assets.
		clean := imgTagRegex.ReplaceAllString(htmlFragment, "")
		return clean, nil
	}

	allowedCount := 0
	result := imgTagRegex.ReplaceAllStringFunc(htmlFragment, func(tag string) string {
		match := srcAttrRegex.FindStringSubmatch(tag)
		if len(match) == 0 {
			return "" // malformed image tag
		}

		src := ""
		if match[2] != "" {
			src = match[2]
		} else if len(match) > 3 {
			src = match[3]
		}

		srcNormalized := strings.ToLower(strings.TrimSpace(src))
		if srcNormalized == "" {
			return ""
		}

		if _, ok := allowed[srcNormalized]; !ok {
			return ""
		}

		if allowedCount >= 1 {
			// Already have one approved logo; drop extras.
			return ""
		}

		allowedCount++
		return tag
	})

	return result, nil
}
