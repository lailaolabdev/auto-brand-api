package utils

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/nyaruka/phonenumbers"
)

// NormalizePhoneNumber normalizes phone numbers to E.164 standard format
// Uses libphonenumber for proper validation and formatting
// Handles international formats from around the world
// Returns: E.164 format (e.g., "+8562058635474")
func NormalizePhoneNumber(phone string) (string, error) {
	if phone == "" {
		return "", fmt.Errorf("phone number cannot be empty")
	}

	phone = strings.TrimSpace(phone)

	// First try: Parse with libphonenumber (strict validation)
	// We use ZZ as region because phone should already have country code
	parsed, err := phonenumbers.Parse(phone, "ZZ")
	if err == nil && phonenumbers.IsValidNumber(parsed) {
		// Format to E.164 standard
		e164 := phonenumbers.Format(parsed, phonenumbers.E164)
		return e164, nil
	}

	// Fallback: Try basic normalization (for lenient parsing)
	normalized := strings.TrimSpace(phone)
	normalized = strings.ReplaceAll(normalized, " ", "")
	normalized = strings.ReplaceAll(normalized, "-", "")
	normalized = strings.ReplaceAll(normalized, "(", "")
	normalized = strings.ReplaceAll(normalized, ")", "")
	normalized = strings.ReplaceAll(normalized, ".", "")

	// Remove any other non-digit characters except '+'
	re := regexp.MustCompile(`[^\d+]`)
	normalized = re.ReplaceAllString(normalized, "")

	// Ensure it starts with '+'
	if !strings.HasPrefix(normalized, "+") {
		// If it starts with 00, replace with +
		if strings.HasPrefix(normalized, "00") {
			normalized = "+" + normalized[2:]
		} else {
			// Add + for international format
			normalized = "+" + normalized
		}
	}

	// Try parsing again with fallback result
	parsed, err = phonenumbers.Parse(normalized, "ZZ")
	if err == nil && phonenumbers.IsValidNumber(parsed) {
		e164 := phonenumbers.Format(parsed, phonenumbers.E164)
		return e164, nil
	}

	// Final validation: Basic length check
	if len(normalized) < 8 {
		return "", fmt.Errorf("phone number too short (minimum 7 digits + country code)")
	}

	if len(normalized) > 16 {
		return "", fmt.Errorf("phone number too long (maximum 15 digits per E.164 standard)")
	}

	// Validate that after '+', we only have digits
	digitPart := normalized[1:]
	if !regexp.MustCompile(`^\d+$`).MatchString(digitPart) {
		return "", fmt.Errorf("invalid phone number format: contains non-digit characters")
	}

	// Return normalized even if libphonenumber couldn't validate
	// This provides backward compatibility while still improving validation
	return normalized, nil
}

// ValidatePhoneNumberStrict validates phone number with strict rules
// Returns country code and national number if valid
func ValidatePhoneNumberStrict(phone string) (countryCode int, nationalNumber uint64, valid bool, err error) {
	normalized, err := NormalizePhoneNumber(phone)
	if err != nil {
		return 0, 0, false, err
	}

	parsed, err := phonenumbers.Parse(normalized, "ZZ")
	if err != nil {
		return 0, 0, false, fmt.Errorf("invalid phone number: %w", err)
	}

	if !phonenumbers.IsValidNumber(parsed) {
		return 0, 0, false, fmt.Errorf("invalid phone number for the specified country")
	}

	return int(parsed.GetCountryCode()), parsed.GetNationalNumber(), true, nil
}

// FormatPhoneForDisplay formats a normalized phone number for display
// Example: +8562058635474 → +856 20 58635474
func FormatPhoneForDisplay(phone string) string {
	normalized, err := NormalizePhoneNumber(phone)
	if err != nil {
		return phone // Return as-is if can't normalize
	}

	// Simple display format: add spaces after country code
	// This is a basic format - could be enhanced based on country
	if len(normalized) > 4 {
		// +XXX XX XXXXXXXX format
		countryCode := normalized[:4] // +XXX
		rest := normalized[4:]

		if len(rest) > 2 {
			return fmt.Sprintf("%s %s %s", countryCode, rest[:2], rest[2:])
		}
		return fmt.Sprintf("%s %s", countryCode, rest)
	}

	return normalized
}

// ValidatePhoneNumber validates phone number format
func ValidatePhoneNumber(phone string) error {
	_, err := NormalizePhoneNumber(phone)
	return err
}

// Examples of phone numbers this will normalize:
// +1 (555) 123-4567       → +15551234567
// +856 20 58635474        → +8562058635474
// 856-20-58635474         → +8562058635474
// +44 20 7946 0958        → +442079460958
// +81 3-1234-5678         → +81312345678
// 001-234-567-8900        → +12345678900
// (555) 123.4567          → +5551234567
