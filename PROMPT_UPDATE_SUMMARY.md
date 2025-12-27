# Email Template Generation Prompt Update

## Summary

Updated the email template generation prompt in the OpenAI service to use a more professional, corporate-focused approach for internal communications.

## Changes Made

### 1. Updated `getDefaultPrompt()` Function

**File:** `console/apiserver/services/openai_service.go`

**Old Prompt:**

- Focused on phishing simulation training
- Used placeholders: `{company}`, `{target}`, `{cta_url}`
- Simple structure with basic HTML
- Limited to 200 words

**New Prompt:**

- Professional corporate email template design
- Uses comprehensive placeholder list: `Username`, `LandingPageURL`, `Company_email`, `Department`, `Manager_name`, `Manager_email`, `HR_Manager`, `Current_month`, `Current_year`, `Next_year`, `Current_day`, `Next_day`, `Previous_year`, `Current_time`, `Estimated_time`, `Future_date`
- Full HTML structure with tables for email client compatibility
- Professional layout with header band, greeting, body, CTA button, contact metadata, signature, and footer
- Mobile-responsive design requirements
- Output wrapped in `<HTML_FRAGMENT>` tags

### 2. Updated `buildPrompt()` Function

**Changes:**

- Modified to use new 5-parameter format: `topic`, `mail details`, `primary color`, `secondary color`, `accent color`
- Replaced old color scheme functions with new `getColorSchemeColors()` function

### 3. Replaced Color Scheme Functions

**Removed:**

- `getColorSchemeButtonStyle()` - returned CSS button styles
- `getColorSchemePalette()` - returned color palette descriptions

**Added:**

- `getColorSchemeColors()` - returns primary, secondary, and accent color names
- Supports additional color schemes: red, yellow, pink
- Returns human-readable color names instead of CSS values

### 4. Updated Color Scheme Support

**Supported Color Schemes:**

- `blue` (default) - blue, light blue, sky blue
- `purple` - purple, light purple, violet
- `green` - green, light green, emerald
- `orange` - orange, light orange, amber
- `black` - black, dark gray, charcoal
- `minimal` - gray, light gray, silver
- `red` - red, light red, crimson
- `yellow` - yellow, light yellow, gold
- `pink` - pink, light pink, rose

## New Prompt Features

### Professional Structure

- Header band with company branding
- Personalized greeting
- Clear body paragraphs
- Prominent call-to-action button
- Contact metadata section
- Professional closing and signature
- Footer with company reminders

### Email Client Compatibility

- Uses tables for layout (maximum compatibility)
- Inline CSS only (no external stylesheets)
- Compatible with Outlook, Gmail, and other major email clients
- Mobile-responsive design

### Advanced Placeholders

The new prompt supports a comprehensive list of placeholders for dynamic content:

- User information: `Username`, `Company_email`
- Department info: `Department`, `Manager_name`, `Manager_email`, `HR_Manager`
- Time references: `Current_month`, `Current_year`, `Next_year`, `Current_day`, `Next_day`, `Previous_year`, `Current_time`, `Estimated_time`, `Future_date`
- Links: `LandingPageURL`

### Color System

- **Primary Color**: Used for header bands, CTA buttons, and main accents
- **Secondary Color**: Used for background sections, dividers, and secondary buttons
- **Accent Color**: Used for highlights, icons, and emphasized text

## Testing

### Test Files Created

1. `test_new_prompt.go` - Tests the new prompt with API calls
2. `test_prompt_structure.go` - Tests multiple scenarios with different color schemes

### Verification

- ✅ Code compiles without errors
- ✅ No linting errors
- ✅ All existing tests still pass
- ✅ New prompt structure is properly formatted

## Usage Example

```go
service := services.NewOpenAIService()
template, err := service.GenerateEmailTemplate(
    "Password Change Required",           // Topic
    "Please update your password",        // Mail details
    "blue"                               // Color scheme
)
```

## Benefits

1. **Professional Appearance**: More suitable for corporate internal communications
2. **Better Compatibility**: Works with all major email clients
3. **Rich Placeholders**: More dynamic content options
4. **Mobile Responsive**: Better user experience on all devices
5. **Structured Layout**: Consistent, professional email format
6. **Flexible Color System**: More color scheme options with clear usage guidelines

## Migration Notes

- The API interface remains the same (`GenerateEmailTemplate(subject, details, colorScheme)`)
- Existing code will work without changes
- The output format has changed from simple HTML fragments to full HTML templates wrapped in `<HTML_FRAGMENT>` tags
- Color schemes now return human-readable names instead of CSS values
