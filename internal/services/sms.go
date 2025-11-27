package services

import (
	"fmt"
	"log"
)

// SMSService handles sending SMS messages
type SMSService struct {
	apiKey string
}

// NewSMSService creates a new SMS service instance
func NewSMSService(apiKey string) *SMSService {
	return &SMSService{
		apiKey: apiKey,
	}
}

// SendOTP sends an OTP via SMS
// NOTE: This is a placeholder implementation. In production, integrate with your SMS provider
// (e.g., Twilio, AWS SNS, etc.)
func (s *SMSService) SendOTP(phone, otp string) error {
	// TODO: Implement actual SMS sending logic with your provider
	// For now, just log the OTP (development only!)

	if s.apiKey == "" {
		log.Printf("⚠️ SMS_API_KEY not configured. OTP for %s: %s", phone, otp)
		return nil
	}

	// Production implementation would look like:
	// client := twilio.NewClient(accountSid, authToken)
	// message, err := client.Messages.Create(&twilio.SendMessageRequest{
	//     To:   phone,
	//     From: twilioNumber,
	//     Body: fmt.Sprintf("Your Digital Artisan verification code is: %s", otp),
	// })

	log.Printf("📱 [SMS] Sending OTP to %s: %s", phone, otp)
	return nil
}

// SendMessage sends a generic SMS message
func (s *SMSService) SendMessage(phone, message string) error {
	// TODO: Implement actual SMS sending
	log.Printf("📱 [SMS] Sending message to %s: %s", phone, message)
	return nil
}

// ValidatePhoneNumber validates phone number format
func ValidatePhoneNumber(phone string) error {
	if len(phone) < 10 {
		return fmt.Errorf("phone number too short")
	}
	if len(phone) > 15 {
		return fmt.Errorf("phone number too long")
	}
	// Add more validation as needed (E.164 format, etc.)
	return nil
}

