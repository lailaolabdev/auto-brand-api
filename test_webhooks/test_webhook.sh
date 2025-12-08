#!/bin/bash

# =============================================================================
# Facebook Webhook Local Testing Tool
# =============================================================================
# This script simulates Facebook webhook events for local development testing.
# Compatible with Facebook Graph API v18.0
# =============================================================================

set -e

# Configuration (can be overridden by environment variables)
WEBHOOK_URL="${WEBHOOK_URL:-http://localhost:8080/api/v1/webhooks/facebook}"
PAGE_ID="${PAGE_ID:-195834383623064}"
PAGE_NAME="${PAGE_NAME:-Test Page}"
POST_ID="${POST_ID:-111222333444}"

# Default user (can be overridden)
USER_ID="${USER_ID:-9876543210}"
USER_PSID="${USER_PSID:-9876543210}"
USER_NAME="${USER_NAME:-Test Customer}"

# =============================================================================
# Test Users (Realistic Lao names for multi-user testing)
# =============================================================================
# User IDs
USER1_ID="1001234567890"
USER2_ID="1002345678901"
USER3_ID="1003456789012"
USER4_ID="1004567890123"
USER5_ID="1005678901234"
USER6_ID="1006789012345"
USER7_ID="1007890123456"
USER8_ID="1008901234567"

# User Names (Lao)
USER1_NAME="ມາວ ນ້ຳວິພາວ"
USER2_NAME="ຍິມຍິມ ມຸກສະຫວັນ"
USER3_NAME="ວັນ ນອຍ ແກ້ວວົງຄຳບັງ"
USER4_NAME="ຊລັ່ວ ຊື່ບພະມື່ງ"
USER5_NAME="ນິງ ສຸກວິມານ ແພງໂສດຕາ"
USER6_NAME="ບັງທອງ ພະສະຫວັນນະວີ"
USER7_NAME="ອາເລັກ ວັນຫະນະວົງ"
USER8_NAME="ທິບພະພອນ ໂພທິລາດ"

# Product codes for realistic testing
PRODUCT_CODES="P100 S67 N44 X10 A001 B002 C003"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# Script directory
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# =============================================================================
# Helper Functions
# =============================================================================

print_header() {
    echo ""
    echo -e "${CYAN}═══════════════════════════════════════════════════════════════${NC}"
    echo -e "${CYAN}  $1${NC}"
    echo -e "${CYAN}═══════════════════════════════════════════════════════════════${NC}"
}

print_success() {
    echo -e "${GREEN}✅ $1${NC}"
}

print_error() {
    echo -e "${RED}❌ $1${NC}"
}

print_info() {
    echo -e "${BLUE}ℹ️  $1${NC}"
}

print_warning() {
    echo -e "${YELLOW}⚠️  $1${NC}"
}

# Generate timestamp
get_timestamp() {
    date +%s
}

get_timestamp_ms() {
    echo $(($(date +%s) * 1000))
}

# Generate random ID
random_id() {
    echo $((RANDOM * RANDOM))
}

# Get random user (1-8)
get_random_user_index() {
    echo $((RANDOM % 8 + 1))
}

# Get user by index
get_user_id() {
    local idx=$1
    case $idx in
        1) echo "$USER1_ID" ;;
        2) echo "$USER2_ID" ;;
        3) echo "$USER3_ID" ;;
        4) echo "$USER4_ID" ;;
        5) echo "$USER5_ID" ;;
        6) echo "$USER6_ID" ;;
        7) echo "$USER7_ID" ;;
        8) echo "$USER8_ID" ;;
        *) echo "$USER1_ID" ;;
    esac
}

get_user_name() {
    local idx=$1
    case $idx in
        1) echo "$USER1_NAME" ;;
        2) echo "$USER2_NAME" ;;
        3) echo "$USER3_NAME" ;;
        4) echo "$USER4_NAME" ;;
        5) echo "$USER5_NAME" ;;
        6) echo "$USER6_NAME" ;;
        7) echo "$USER7_NAME" ;;
        8) echo "$USER8_NAME" ;;
        *) echo "$USER1_NAME" ;;
    esac
}

# Replace template variables in payload
prepare_payload() {
    local payload="$1"
    local timestamp=$(get_timestamp)
    local timestamp_ms=$(get_timestamp_ms)
    local comment_id=$(random_id)
    local message_id=$(random_id)
    
    echo "$payload" | sed \
        -e "s/{{PAGE_ID}}/$PAGE_ID/g" \
        -e "s/{{PAGE_NAME}}/$PAGE_NAME/g" \
        -e "s/{{USER_ID}}/$USER_ID/g" \
        -e "s/{{USER_PSID}}/$USER_PSID/g" \
        -e "s/{{USER_NAME}}/$USER_NAME/g" \
        -e "s/{{POST_ID}}/$POST_ID/g" \
        -e "s/{{TIMESTAMP}}/$timestamp/g" \
        -e "s/{{TIMESTAMP_MS}}/$timestamp_ms/g" \
        -e "s/{{COMMENT_ID}}/$comment_id/g" \
        -e "s/{{MESSAGE_ID}}/$message_id/g" \
        -e "s/{{MESSAGE}}/$2/g"
}

# Send webhook request
send_webhook() {
    local payload="$1"
    local description="$2"
    
    print_info "Sending: $description"
    
    # Note: Not sending X-Hub-Signature-256 header for local testing
    # The webhook handler skips signature validation if header is not present
    response=$(curl -s -w "\n%{http_code}" -X POST "$WEBHOOK_URL" \
        -H "Content-Type: application/json" \
        -d "$payload")
    
    http_code=$(echo "$response" | tail -n1)
    body=$(echo "$response" | sed '$d')
    
    if [ "$http_code" = "200" ]; then
        print_success "Response: $http_code OK"
    else
        print_error "Response: $http_code - $body"
    fi
}

# =============================================================================
# Test Commands
# =============================================================================

# Test: New Post
test_post() {
    print_header "Testing: New Post (status)"
    
    local payload=$(cat <<EOF
{
  "object": "page",
  "entry": [{
    "id": "$PAGE_ID",
    "time": $(get_timestamp),
    "changes": [{
      "field": "feed",
      "value": {
        "from": {"id": "$PAGE_ID", "name": "$PAGE_NAME"},
        "item": "status",
        "post_id": "${PAGE_ID}_${POST_ID}",
        "verb": "add",
        "published": 1,
        "created_time": $(get_timestamp),
        "message": "🎉 New product launch! Check out our latest arrivals!"
      }
    }]
  }]
}
EOF
)
    send_webhook "$payload" "New Post"
}

# Test: New Comment
test_comment() {
    local message="${1:-I want to order this product! How much is it?}"
    print_header "Testing: New Comment"
    
    local payload=$(cat <<EOF
{
  "object": "page",
  "entry": [{
    "id": "$PAGE_ID",
    "time": $(get_timestamp),
    "changes": [{
      "field": "feed",
      "value": {
        "from": {"id": "$USER_ID", "name": "$USER_NAME"},
        "item": "comment",
        "comment_id": "${PAGE_ID}_$(random_id)",
        "post_id": "${PAGE_ID}_${POST_ID}",
        "parent_id": "${PAGE_ID}_${POST_ID}",
        "verb": "add",
        "message": "$message",
        "created_time": $(get_timestamp)
      }
    }]
  }]
}
EOF
)
    send_webhook "$payload" "New Comment: $message"
}

# Test: Comment with Order Intent
test_comment_order() {
    print_header "Testing: Comment with Order Intent"
    test_comment "I want to order 2 pieces of A001 please! 🛒"
}

# Test: Comment Reply
test_comment_reply() {
    print_header "Testing: Comment Reply"
    
    local parent_comment_id=$(random_id)
    local payload=$(cat <<EOF
{
  "object": "page",
  "entry": [{
    "id": "$PAGE_ID",
    "time": $(get_timestamp),
    "changes": [{
      "field": "feed",
      "value": {
        "from": {"id": "$USER_ID", "name": "$USER_NAME"},
        "item": "comment",
        "comment_id": "${PAGE_ID}_$(random_id)",
        "post_id": "${PAGE_ID}_${POST_ID}",
        "parent_id": "${PAGE_ID}_${parent_comment_id}",
        "verb": "add",
        "message": "Yes, I confirm my order. Please process it!",
        "created_time": $(get_timestamp)
      }
    }]
  }]
}
EOF
)
    send_webhook "$payload" "Comment Reply"
}

# Test: Messenger Text Message
test_message() {
    local text="${1:-Hello! I want to ask about your products.}"
    print_header "Testing: Messenger Text Message"
    
    local payload=$(cat <<EOF
{
  "object": "page",
  "entry": [{
    "id": "$PAGE_ID",
    "time": $(get_timestamp),
    "messaging": [{
      "sender": {"id": "$USER_PSID"},
      "recipient": {"id": "$PAGE_ID"},
      "timestamp": $(get_timestamp_ms),
      "message": {
        "mid": "m_$(random_id)",
        "text": "$text"
      }
    }]
  }]
}
EOF
)
    send_webhook "$payload" "Text Message: $text"
}

# Test: Messenger Order Message
test_message_order() {
    print_header "Testing: Messenger Order Message"
    test_message "I want to order 3 pieces of product B002. My phone: 02012345678"
}

# Test: Messenger Image
test_message_image() {
    print_header "Testing: Messenger Image Message"
    
    local payload=$(cat <<EOF
{
  "object": "page",
  "entry": [{
    "id": "$PAGE_ID",
    "time": $(get_timestamp),
    "messaging": [{
      "sender": {"id": "$USER_PSID"},
      "recipient": {"id": "$PAGE_ID"},
      "timestamp": $(get_timestamp_ms),
      "message": {
        "mid": "m_$(random_id)",
        "attachments": [{
          "type": "image",
          "payload": {
            "url": "https://example.com/product_screenshot.jpg"
          }
        }]
      }
    }]
  }]
}
EOF
)
    send_webhook "$payload" "Image Message"
}

# Test: Postback (Button Click)
test_postback() {
    local payload_data="${1:-GET_STARTED}"
    print_header "Testing: Postback (Button Click)"
    
    local payload=$(cat <<EOF
{
  "object": "page",
  "entry": [{
    "id": "$PAGE_ID",
    "time": $(get_timestamp),
    "messaging": [{
      "sender": {"id": "$USER_PSID"},
      "recipient": {"id": "$PAGE_ID"},
      "timestamp": $(get_timestamp_ms),
      "postback": {
        "title": "Get Started",
        "payload": "$payload_data"
      }
    }]
  }]
}
EOF
)
    send_webhook "$payload" "Postback: $payload_data"
}

# Test: Quick Reply
test_quick_reply() {
    print_header "Testing: Quick Reply"
    
    local payload=$(cat <<EOF
{
  "object": "page",
  "entry": [{
    "id": "$PAGE_ID",
    "time": $(get_timestamp),
    "messaging": [{
      "sender": {"id": "$USER_PSID"},
      "recipient": {"id": "$PAGE_ID"},
      "timestamp": $(get_timestamp_ms),
      "message": {
        "mid": "m_$(random_id)",
        "text": "Yes, confirm order",
        "quick_reply": {
          "payload": "CONFIRM_ORDER_YES"
        }
      }
    }]
  }]
}
EOF
)
    send_webhook "$payload" "Quick Reply: CONFIRM_ORDER_YES"
}

# Test: Reaction
test_reaction() {
    print_header "Testing: Post Reaction"
    
    local payload=$(cat <<EOF
{
  "object": "page",
  "entry": [{
    "id": "$PAGE_ID",
    "time": $(get_timestamp),
    "changes": [{
      "field": "feed",
      "value": {
        "from": {"id": "$USER_ID", "name": "$USER_NAME"},
        "item": "reaction",
        "post_id": "${PAGE_ID}_${POST_ID}",
        "verb": "add",
        "reaction_type": "love",
        "created_time": $(get_timestamp)
      }
    }]
  }]
}
EOF
)
    send_webhook "$payload" "Reaction: love"
}

# =============================================================================
# Lao E-commerce Comment Patterns (Realistic)
# =============================================================================

# Send comment from a specific user
send_comment_from_user() {
    local user_idx=$1
    local message=$2
    local user_id=$(get_user_id $user_idx)
    local user_name=$(get_user_name $user_idx)
    
    print_info "Comment from: $user_name"
    
    local payload=$(cat <<EOF
{
  "object": "page",
  "entry": [{
    "id": "$PAGE_ID",
    "time": $(get_timestamp),
    "changes": [{
      "field": "feed",
      "value": {
        "from": {"id": "$user_id", "name": "$user_name"},
        "item": "comment",
        "comment_id": "${PAGE_ID}_$(random_id)",
        "post_id": "${PAGE_ID}_${POST_ID}",
        "parent_id": "${PAGE_ID}_${POST_ID}",
        "verb": "add",
        "message": "$message",
        "created_time": $(get_timestamp)
      }
    }]
  }]
}
EOF
)
    send_webhook "$payload" "Comment: $message"
}

# Test: Lao simple code pattern (P100=2)
test_lao_simple() {
    print_header "Testing: Lao Simple Order Pattern (CODE=QTY)"
    send_comment_from_user 1 "P100=2"
}

# Test: Lao code with color (S67/ດຳ)
test_lao_color() {
    print_header "Testing: Lao Order with Color (CODE/COLOR)"
    send_comment_from_user 2 "S67/ດຳ"
}

# Test: Lao multiple items (S67/ດຳ2 ນ້ຳຕານ1)
test_lao_multi() {
    print_header "Testing: Lao Multiple Items Order"
    send_comment_from_user 3 "S67/ດຳ2 ນ້ຳຕານ1"
}

# Test: Lao just code (N44)
test_lao_code_only() {
    print_header "Testing: Lao Code Only (implies qty=1)"
    send_comment_from_user 4 "N44"
}

# Test: Lao code with quantity and color variations
test_lao_variation() {
    print_header "Testing: Lao Order Variations"
    send_comment_from_user 5 "X10 ຂາວ 3ອັນ"
}

# Test: Thai/Lao mixed pattern
test_thai_lao() {
    print_header "Testing: Thai/Lao Mixed Order"
    send_comment_from_user 6 "สั่ง P100 2 ชิ้น ส่งเวียงจันทน์"
}

# Test: Multiple users commenting (simulates real busy page)
test_multi_users() {
    print_header "Testing: Multiple Users Ordering (Busy Page Simulation)"
    echo ""
    print_info "Simulating 5 different customers ordering..."
    echo ""
    
    send_comment_from_user 1 "P100=2"
    sleep 1
    
    send_comment_from_user 2 "S67/ດຳ"
    sleep 1
    
    send_comment_from_user 3 "P100=5"
    sleep 1
    
    send_comment_from_user 4 "N44/ຂາວ"
    sleep 1
    
    send_comment_from_user 5 "X10=3"
    
    echo ""
    print_success "Multi-user test completed! Check that each user has separate conversation."
}

# Test: All Lao e-commerce patterns
test_lao_all() {
    print_header "Testing: All Lao E-commerce Patterns"
    echo ""
    
    # Pattern 1: CODE=QTY
    send_comment_from_user 1 "P100=2"
    sleep 2
    
    # Pattern 2: CODE/COLOR
    send_comment_from_user 2 "S67/ດຳ"
    sleep 2
    
    # Pattern 3: CODE/COLOR QTY
    send_comment_from_user 3 "S67/ນ້ຳຕານ 2"
    sleep 2
    
    # Pattern 4: CODE only
    send_comment_from_user 4 "N44"
    sleep 2
    
    # Pattern 5: CODE COLOR QTY (spaces)
    send_comment_from_user 5 "X10 ຂາວ 3"
    sleep 2
    
    # Pattern 6: Multiple items
    send_comment_from_user 6 "P100=2 S67=1"
    sleep 2
    
    # Pattern 7: Thai style
    send_comment_from_user 7 "สั่ง P100 จำนวน 3"
    sleep 2
    
    # Pattern 8: With emoji
    send_comment_from_user 8 "🛒 P100=2 ສົ່ງດ່ວນ"
    
    echo ""
    print_success "All Lao patterns tested!"
}

# =============================================================================
# Scenario Tests
# =============================================================================

# Scenario: Complete Order Flow via Comments
scenario_order_comment() {
    print_header "SCENARIO: Order Flow via Comments"
    echo ""
    print_info "Simulating a customer ordering through comments..."
    echo ""
    
    test_comment "Hi! How much is this product?"
    sleep 2
    
    test_comment "OK, I want to order 2 pieces of A001"
    sleep 2
    
    test_comment "My address: 123 Main St, Vientiane. Phone: 02099887766"
    sleep 1
    
    print_success "Order flow scenario completed!"
}

# Scenario: Complete Order Flow via Messenger
scenario_order_messenger() {
    print_header "SCENARIO: Order Flow via Messenger"
    echo ""
    print_info "Simulating a customer ordering through Messenger..."
    echo ""
    
    test_postback "GET_STARTED"
    sleep 2
    
    test_message "Hi! I saw your post. Is this product available?"
    sleep 2
    
    test_message "Great! I want to order 3 pieces please"
    sleep 2
    
    test_message "My phone is 02012345678, deliver to Ban Phontan, Vientiane"
    sleep 1
    
    print_success "Messenger order scenario completed!"
}

# Scenario: Product Inquiry
scenario_inquiry() {
    print_header "SCENARIO: Product Inquiry"
    echo ""
    print_info "Simulating customer product questions..."
    echo ""
    
    test_comment "Is this still available?"
    sleep 2
    
    test_comment "What colors do you have?"
    sleep 2
    
    test_comment "How much is shipping to Luang Prabang?"
    sleep 1
    
    print_success "Inquiry scenario completed!"
}

# Scenario: Lao Real E-commerce (realistic busy page)
scenario_lao_ecommerce() {
    print_header "SCENARIO: Lao E-commerce (Realistic Busy Page)"
    echo ""
    print_info "Simulating real Lao Facebook page with multiple customers..."
    echo ""
    
    send_comment_from_user 1 "P100=2"
    sleep 1
    
    send_comment_from_user 2 "S67/ດຳ"
    sleep 1
    
    send_comment_from_user 3 "ສັ່ງ N44 ສີຂາວ 2 ອັນ"
    sleep 1
    
    send_comment_from_user 4 "P100=5"
    sleep 1
    
    send_comment_from_user 5 "X10/ນ້ຳເງິນ 3"
    sleep 1
    
    send_comment_from_user 6 "S67/ດຳ2 ນ້ຳຕານ1"
    sleep 1
    
    send_comment_from_user 7 "N44"
    sleep 1
    
    send_comment_from_user 8 "🛒 P100 ເອົາ 3 ສົ່ງດ່ວນ"
    
    echo ""
    print_success "Lao e-commerce scenario completed! Check AI Conversations for 8 separate chats."
}

# =============================================================================
# Test All
# =============================================================================

test_all() {
    print_header "RUNNING ALL TESTS"
    
    echo ""
    echo -e "${YELLOW}Feed Events:${NC}"
    test_post
    sleep 1
    test_comment
    sleep 1
    test_comment_order
    sleep 1
    test_comment_reply
    sleep 1
    test_reaction
    
    echo ""
    echo -e "${YELLOW}Messaging Events:${NC}"
    test_message
    sleep 1
    test_message_order
    sleep 1
    test_message_image
    sleep 1
    test_postback
    sleep 1
    test_quick_reply
    
    echo ""
    print_success "All tests completed!"
}

# =============================================================================
# Usage
# =============================================================================

show_help() {
    echo ""
    echo -e "${CYAN}Facebook Webhook Local Testing Tool${NC}"
    echo -e "${CYAN}=====================================${NC}"
    echo ""
    echo "Usage: $0 <command> [options]"
    echo ""
    echo -e "${YELLOW}Feed Events:${NC}"
    echo "  post                    Test new post event"
    echo "  comment [message]       Test new comment event"
    echo "  comment-order           Test comment with order intent"
    echo "  comment-reply           Test reply to comment"
    echo "  reaction                Test post reaction"
    echo ""
    echo -e "${YELLOW}Messaging Events:${NC}"
    echo "  message [text]          Test text message"
    echo "  message-order           Test message with order intent"
    echo "  message-image           Test image attachment"
    echo "  postback [payload]      Test button postback"
    echo "  quick-reply             Test quick reply"
    echo ""
    echo -e "${YELLOW}Lao E-commerce Patterns:${NC}"
    echo "  lao-simple              Test P100=2 pattern"
    echo "  lao-color               Test S67/ດຳ pattern"
    echo "  lao-multi               Test S67/ດຳ2 ນ້ຳຕານ1 pattern"
    echo "  lao-code                Test N44 (code only) pattern"
    echo "  lao-variation           Test X10 ຂາວ 3ອັນ pattern"
    echo "  lao-all                 Test all Lao patterns"
    echo "  multi-users             Test 5 different users ordering"
    echo ""
    echo -e "${YELLOW}Scenarios:${NC}"
    echo "  scenario:order          Full order flow via comments"
    echo "  scenario:messenger      Full order flow via Messenger"
    echo "  scenario:inquiry        Product inquiry flow"
    echo "  scenario:lao            Realistic Lao e-commerce (8 users)"
    echo ""
    echo -e "${YELLOW}Other:${NC}"
    echo "  all                     Run all individual tests"
    echo "  help                    Show this help"
    echo ""
    echo -e "${YELLOW}Environment Variables:${NC}"
    echo "  WEBHOOK_URL             Webhook URL (default: http://localhost:8080/api/v1/webhooks/facebook)"
    echo "  PAGE_ID                 Facebook Page ID (default: 195834383623064)"
    echo "  USER_ID                 Test user ID (default: 9876543210)"
    echo "  POST_ID                 Test post ID (default: 111222333444)"
    echo ""
    echo -e "${YELLOW}Examples:${NC}"
    echo "  $0 comment                           # Test basic comment"
    echo "  $0 comment \"Order 5 pieces please\"   # Test custom comment"
    echo "  $0 message \"Hello!\"                  # Test custom message"
    echo "  $0 scenario:order                    # Run order scenario"
    echo "  $0 all                               # Run all tests"
    echo ""
    echo "  # With custom webhook URL (e.g., ngrok)"
    echo "  WEBHOOK_URL=https://abc123.ngrok-free.app/api/v1/webhooks/facebook $0 comment"
    echo ""
}

# =============================================================================
# Main
# =============================================================================

case "${1:-help}" in
    # Feed events
    post)
        test_post
        ;;
    comment)
        test_comment "${2:-}"
        ;;
    comment-order)
        test_comment_order
        ;;
    comment-reply)
        test_comment_reply
        ;;
    reaction)
        test_reaction
        ;;
    
    # Messaging events
    message)
        test_message "${2:-}"
        ;;
    message-order)
        test_message_order
        ;;
    message-image)
        test_message_image
        ;;
    postback)
        test_postback "${2:-GET_STARTED}"
        ;;
    quick-reply)
        test_quick_reply
        ;;
    
    # Lao E-commerce patterns
    lao-simple)
        test_lao_simple
        ;;
    lao-color)
        test_lao_color
        ;;
    lao-multi)
        test_lao_multi
        ;;
    lao-code)
        test_lao_code_only
        ;;
    lao-variation)
        test_lao_variation
        ;;
    lao-all)
        test_lao_all
        ;;
    multi-users)
        test_multi_users
        ;;
    thai-lao)
        test_thai_lao
        ;;
    
    # Scenarios
    scenario:order)
        scenario_order_comment
        ;;
    scenario:messenger)
        scenario_order_messenger
        ;;
    scenario:inquiry)
        scenario_inquiry
        ;;
    scenario:lao)
        scenario_lao_ecommerce
        ;;
    
    # Other
    all)
        test_all
        ;;
    help|--help|-h)
        show_help
        ;;
    *)
        print_error "Unknown command: $1"
        show_help
        exit 1
        ;;
esac

