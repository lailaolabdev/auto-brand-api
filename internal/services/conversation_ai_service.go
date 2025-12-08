package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/digital-artisan/auto-brand-api/internal/models"
	"github.com/google/generative-ai-go/genai"
	"github.com/google/uuid"
)

// ConversationAIService handles AI-powered conversation processing
type ConversationAIService struct {
	geminiClient *genai.Client
}

// NewConversationAIService creates a new ConversationAIService
func NewConversationAIService(geminiClient *genai.Client) *ConversationAIService {
	return &ConversationAIService{
		geminiClient: geminiClient,
	}
}

// AnalyzeMessage analyzes a customer message and returns intent + entities
func (s *ConversationAIService) AnalyzeMessage(ctx context.Context, req *MessageAnalysisRequest) (*MessageAnalysisResult, error) {
	startTime := time.Now()
	log.Printf("🔵 [CONV_AI] Analyzing message: %s", truncateString(req.Message, 50))

	model := s.geminiClient.GenerativeModel("gemini-2.5-flash")
	model.SetTemperature(0.3) // Lower temperature for more consistent analysis
	model.ResponseMIMEType = "application/json"

	prompt := s.buildAnalysisPrompt(req)

	resp, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		log.Printf("🔴 [CONV_AI] Analysis failed: %v", err)
		return nil, fmt.Errorf("AI analysis failed: %w", err)
	}

	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("no response from AI")
	}

	// Extract text from the response part correctly
	var responseText string
	if textPart, ok := resp.Candidates[0].Content.Parts[0].(genai.Text); ok {
		responseText = string(textPart)
	} else {
		// Fallback to string conversion
		responseText = fmt.Sprintf("%v", resp.Candidates[0].Content.Parts[0])
	}

	// Clean up any markdown code blocks that AI might have added
	responseText = cleanJSONResponse(responseText)

	var result MessageAnalysisResult
	if err := json.Unmarshal([]byte(responseText), &result); err != nil {
		log.Printf("⚠️ [CONV_AI] Failed to parse AI response: %s (error: %v)", truncateString(responseText, 200), err)
		// Return default result on parse failure
		result = MessageAnalysisResult{
			Intent:           models.IntentUnknown,
			IntentConfidence: 0.5,
			Language:         "unknown",
		}
	}

	result.ProcessingTimeMs = int(time.Since(startTime).Milliseconds())
	log.Printf("✅ [CONV_AI] Analysis complete - Intent: %s (%.2f), Language: %s, Time: %dms",
		result.Intent, result.IntentConfidence, result.Language, result.ProcessingTimeMs)

	return &result, nil
}

// GenerateResponse generates an AI response based on context
func (s *ConversationAIService) GenerateResponse(ctx context.Context, req *ResponseGenerationRequest) (*GeneratedResponse, error) {
	startTime := time.Now()
	log.Printf("🔵 [CONV_AI] Generating response for conversation %s", req.ConversationID)

	model := s.geminiClient.GenerativeModel("gemini-2.5-flash")
	model.SetTemperature(0.7) // Slightly creative for natural responses
	model.ResponseMIMEType = "application/json"

	prompt := s.buildResponsePrompt(req)

	resp, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		log.Printf("🔴 [CONV_AI] Response generation failed: %v", err)
		return nil, fmt.Errorf("AI response generation failed: %w", err)
	}

	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("no response from AI")
	}

	// Extract text from the response part correctly
	var responseText string
	if textPart, ok := resp.Candidates[0].Content.Parts[0].(genai.Text); ok {
		responseText = string(textPart)
	} else {
		// Fallback to string conversion
		responseText = fmt.Sprintf("%v", resp.Candidates[0].Content.Parts[0])
	}

	// Clean up any markdown code blocks that AI might have added
	responseText = cleanJSONResponse(responseText)

	var result GeneratedResponse
	if err := json.Unmarshal([]byte(responseText), &result); err != nil {
		log.Printf("⚠️ [CONV_AI] Failed to parse AI response, using raw text (error: %v)", err)
		result = GeneratedResponse{
			Message:  cleanAIResponse(responseText),
			Language: req.PreferredLanguage,
		}
	}

	result.ProcessingTimeMs = int(time.Since(startTime).Milliseconds())
	log.Printf("✅ [CONV_AI] Response generated in %dms", result.ProcessingTimeMs)

	return &result, nil
}

// buildAnalysisPrompt creates the prompt for message analysis
func (s *ConversationAIService) buildAnalysisPrompt(req *MessageAnalysisRequest) string {
	// Build product context if available
	productContext := ""
	if len(req.Products) > 0 {
		productList := []string{}
		for _, p := range req.Products {
			name := "Unnamed Product"
			if p.Name != nil {
				name = *p.Name
			}
			price := ""
			if p.Price != nil {
				price = fmt.Sprintf(" - %.2f", *p.Price)
			}
			productList = append(productList, fmt.Sprintf("- %s (ID: %s)%s", name, p.ID, price))
		}
		productContext = fmt.Sprintf("\nBrand Products:\n%s\n", strings.Join(productList, "\n"))
	}

	// Build conversation history if available
	historyContext := ""
	if len(req.RecentMessages) > 0 {
		historyContext = fmt.Sprintf("\nRecent Conversation:\n%s\n", strings.Join(req.RecentMessages, "\n"))
	}

	return fmt.Sprintf(`You are an AI assistant analyzing customer messages for an e-commerce chatbot in Laos/Thailand.

BRAND CONTEXT:
- Brand Name: %s
- Industry: %s
- Tone: %s
%s%s
CUSTOMER MESSAGE TO ANALYZE:
"%s"

TASK: Analyze the customer message and return JSON with:
1. intent - The customer's primary intent (one of: greeting, price_inquiry, product_inquiry, variant_inquiry, stock_inquiry, delivery_inquiry, location_inquiry, order_intent, address_provide, payment_confirm, tracking_inquiry, complaint, thanks, cancel, unknown)
2. intent_confidence - Confidence score 0.0 to 1.0
3. language - Detected language code: "lo" (Lao), "th" (Thai), "en" (English)
4. sentiment - Sentiment score -1.0 (negative) to 1.0 (positive)
5. extracted_products - Array of product IDs mentioned or likely being asked about
6. extracted_quantity - If customer mentioned a quantity (number or null)
7. extracted_phone - If customer provided phone number (string or null)
8. extracted_address - If customer provided address (string or null)
9. extracted_size - If customer mentioned size preference (string or null)
10. extracted_color - If customer mentioned color preference (string or null)

INTENT EXAMPLES:
- "ລາຄາເທົ່າໃດ" / "ราคาเท่าไหร่" → price_inquiry
- "ສົນໃຈ" / "สนใจ" / "interested" → product_inquiry
- "ສັ່ງເລີຍ" / "สั่งเลย" / "order" → order_intent
- "ມີສີອື່ນບໍ" / "มีสีอื่นไหม" → variant_inquiry
- "ສົ່ງໄດ້ມື້ນີ້ບໍ" / "ส่งวันนี้ได้ไหม" → delivery_inquiry
- "ຈ່າຍແລ້ວ" / "จ่ายแล้ว" → payment_confirm
- "ຂອບໃຈ" / "ขอบคุณ" → thanks

Return ONLY valid JSON, no additional text.`,
		req.BrandName,
		req.BrandIndustry,
		req.BrandTone,
		productContext,
		historyContext,
		req.Message,
	)
}

// buildResponsePrompt creates the prompt for response generation
func (s *ConversationAIService) buildResponsePrompt(req *ResponseGenerationRequest) string {
	// Build product context
	productContext := ""
	if req.CurrentProduct != nil {
		name := "Product"
		if req.CurrentProduct.Name != nil {
			name = *req.CurrentProduct.Name
		}
		price := "Contact for price"
		if req.CurrentProduct.Price != nil {
			price = fmt.Sprintf("%.2f", *req.CurrentProduct.Price)
		}
		desc := ""
		if req.CurrentProduct.Description != nil {
			desc = *req.CurrentProduct.Description
		}
		productContext = fmt.Sprintf("\nCurrent Product:\n- Name: %s\n- Price: %s\n- Description: %s\n",
			name, price, desc)
	}

	// Build all products context
	allProductsContext := ""
	if len(req.Products) > 0 {
		productList := []string{}
		for _, p := range req.Products {
			name := "Unnamed"
			if p.Name != nil {
				name = *p.Name
			}
			price := ""
			if p.Price != nil {
				price = fmt.Sprintf(" (%.2f)", *p.Price)
			}
			productList = append(productList, fmt.Sprintf("- %s%s", name, price))
		}
		allProductsContext = fmt.Sprintf("\nAvailable Products:\n%s\n", strings.Join(productList, "\n"))
	}

	// Build conversation history
	historyContext := ""
	if len(req.ConversationHistory) > 0 {
		historyContext = fmt.Sprintf("\nConversation History:\n%s\n", strings.Join(req.ConversationHistory, "\n"))
	}

	// Determine language instruction
	langInstruction := "Respond in the same language as the customer."
	if req.PreferredLanguage != "" {
		switch req.PreferredLanguage {
		case "lo":
			langInstruction = "Respond in Lao (ພາສາລາວ). Be warm and polite using Lao customs."
		case "th":
			langInstruction = "Respond in Thai (ภาษาไทย). Be warm and polite using Thai customs."
		case "en":
			langInstruction = "Respond in English. Be friendly and professional."
		}
	}

	// State-specific instructions
	stateInstruction := ""
	switch req.ConversationState {
	case models.StateInquiry, models.StateBrowsing:
		stateInstruction = "Help the customer learn about the product. Highlight key features and benefits."
	case models.StateInterested:
		stateInstruction = "The customer is interested! Gently encourage them to order. Mention any special offers."
	case models.StateCollectingInfo:
		stateInstruction = "Collect delivery information. Ask for: address, phone number, preferred delivery time."
	case models.StateOrderCreated:
		stateInstruction = "Confirm the order details and guide them to make payment."
	case models.StatePaymentSent:
		stateInstruction = "Remind them about the payment link. Be helpful if they have questions about payment."
	case models.StatePaid:
		stateInstruction = "Thank them for payment! Let them know about delivery timeline."
	case models.StateDelivering:
		stateInstruction = "Provide delivery status updates. Share tracking information if available."
	}

	return fmt.Sprintf(`You are an AI sales assistant for a brand in Laos/Thailand. Be friendly, helpful, and guide customers toward making a purchase.

BRAND CONTEXT:
- Brand Name: %s
- Industry: %s
- Tone: %s
%s%s%s
CUSTOMER INTENT: %s
CURRENT STATE: %s
%s
CUSTOMER'S MESSAGE:
"%s"

LANGUAGE: %s

TASK: Generate a helpful response that:
1. Addresses the customer's question/request
2. Moves the conversation toward a sale (but don't be pushy)
3. Includes relevant product information if asking about products
4. Asks for missing information if needed (address, phone for orders)
5. Uses appropriate emojis sparingly (1-3 per message)
6. Keeps response concise (2-4 sentences max)

Return JSON with:
{
  "message": "Your response text here",
  "language": "lo|th|en",
  "suggested_state": "new|browsing|inquiry|interested|collecting_info|order_created|payment_sent|paid|delivering|completed",
  "should_collect": ["phone", "address", "quantity"] // what info to collect next, if any
  "quick_replies": [{"title": "Button text", "payload": "action"}] // optional quick reply buttons (max 3)
}

Return ONLY valid JSON, no additional text.`,
		req.BrandName,
		req.BrandIndustry,
		req.BrandTone,
		productContext,
		allProductsContext,
		historyContext,
		req.Intent,
		req.ConversationState,
		stateInstruction,
		req.CustomerMessage,
		langInstruction,
	)
}

// ====== Request/Response Types ======

// MessageAnalysisRequest is the request for message analysis
type MessageAnalysisRequest struct {
	Message        string
	BrandName      string
	BrandIndustry  string
	BrandTone      string
	Products       []models.Product
	RecentMessages []string // Last few messages for context
}

// MessageAnalysisResult is the result of message analysis
type MessageAnalysisResult struct {
	Intent            models.CustomerIntent `json:"intent"`
	IntentConfidence  float64               `json:"intent_confidence"`
	Language          string                `json:"language"`
	Sentiment         float64               `json:"sentiment"`
	ExtractedProducts []uuid.UUID           `json:"extracted_products,omitempty"`
	ExtractedQuantity *int                  `json:"extracted_quantity,omitempty"`
	ExtractedPhone    *string               `json:"extracted_phone,omitempty"`
	ExtractedAddress  *string               `json:"extracted_address,omitempty"`
	ExtractedSize     *string               `json:"extracted_size,omitempty"`
	ExtractedColor    *string               `json:"extracted_color,omitempty"`
	ProcessingTimeMs  int                   `json:"processing_time_ms"`
}

// ResponseGenerationRequest is the request for response generation
type ResponseGenerationRequest struct {
	ConversationID      uuid.UUID
	CustomerMessage     string
	Intent              models.CustomerIntent
	ConversationState   models.ConversationState
	PreferredLanguage   string // "lo", "th", "en"
	BrandName           string
	BrandIndustry       string
	BrandTone           string
	CurrentProduct      *models.Product
	Products            []models.Product
	ConversationHistory []string // Recent messages for context
}

// GeneratedResponse is the AI-generated response
type GeneratedResponse struct {
	Message          string                   `json:"message"`
	Language         string                   `json:"language"`
	SuggestedState   models.ConversationState `json:"suggested_state,omitempty"`
	ShouldCollect    []string                 `json:"should_collect,omitempty"`
	QuickReplies     []QuickReplyOption       `json:"quick_replies,omitempty"`
	ProcessingTimeMs int                      `json:"processing_time_ms"`
}

// QuickReplyOption is a quick reply button option
type QuickReplyOption struct {
	Title   string `json:"title"`
	Payload string `json:"payload"`
}

// Helper functions

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

func cleanAIResponse(s string) string {
	// Remove any markdown code blocks
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

// cleanJSONResponse cleans AI response text to extract valid JSON
func cleanJSONResponse(s string) string {
	s = strings.TrimSpace(s)

	// Remove markdown code blocks
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```JSON")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)

	// Find JSON object boundaries
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")

	if start != -1 && end != -1 && end > start {
		s = s[start : end+1]
	}

	return s
}
