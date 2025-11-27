You are absolutely right. While the previous plan was a solid *technical architecture*, it lacked the specific *product definition* details (colors, exact screens, user flows) that an AI coder needs to actually build the frontend screens and style them correctly. Without those details, the AI will guess, and the result won't match your vision.

This revised plan is a true "Master Plan." It combines the technical backend specs with a detailed frontend design document, including the theme, navigation structure, and a screen-by-screen breakdown.

This is ready to be handed to an AI coding assistant.

---

# DIGITAL ARTISAN (AutoBrand AI) - Implementation Master Plan v2

**Product Vision:** A professional mobile app for small business owners to automate branded social media presence. It must feel trustworthy, modern, and efficient. The AI does the heavy lifting of creating and posting on-brand content.

## PART 1: PRODUCT DESIGN SPECIFICATION (For AI Frontend Coder)

### 1.1 Design System & Theme

* **App Name:** Digital Artisan
* **Design Aesthetic:** Clean, professional, "modern SaaS". Use ample white space, clear typography, and rounded corners for cards and buttons.
* **Typography:** `Poppins` or `Inter` font family.
    * H1 (Headers): FontWeight.w600, size 24.
    * Body Text: FontWeight.w400, size 16.
    * Caption/Label: FontWeight.w500, size 14.

**Color Palette:**

| Role | Color Name | Hex Code | Usage Notes |
| :--- | :--- | :--- | :--- |
| **Primary** | **Artisan Indigo** | `#4F46E5` | Main CTA buttons, active tab icons, headers, links. |
| **Secondary** | **Creative Coral** | `#FF8A65` | Highlights, "New Feature" badges, secondary actions. |
| **Background** | **Clean Canvas** | `#F9FAFB` | Main app background color. |
| **Surface** | **Pure White** | `#FFFFFF` | Cards, dialogs, bottom navigation bar background. |
| **Text Primary**| **Dark Charcoal** | `#1F2937` | High-emphasis text, titles. |
| **Text Secondary**| **Cool Gray** | `#6B7280` | Body text, descriptions, unselected icons. |
| **Success** | **Green** | `#10B981` | "Approved" status, success toasts. |
| **Warning** | **Yellow** | `#F59E0B` | "Draft/Pending" status. |
| **Error** | **Red** | `#EF4444` | Error states, "Failed" status. |

### 1.2 Navigation Structure & Screen List

The app uses a bottom navigation bar for main sections, with full-screen flows for specific tasks.

**Total Estimated Screens:** ~12-15 distinct views.

**A. Authentication Flow (Full Screen Stack)**
1.  **Login Screen:** Phone input field, country code selector, "Send Code" button (Primary Color).
2.  **Verify OTP Screen:** 6-digit input fields, "Verify" button.

**B. Onboarding & Brand Creation (Full Screen Stack)**
3.  **Welcome/Brand Info Screen:** Fields for Brand Name, Industry (dropdown), Tone of Voice (chips selection: "Professional", "Friendly", "Luxury").
4.  **Upload Assets Screen:**
    * "Upload Logo" section (Single image picker, circular preview).
    * "Product Photos" section (Multi-image grid picker, ideally 5+ images).
    * Big "Create Brand" bottom button.

**C. Main App Navigation (Bottom Tab Bar)**
*The tab bar is visible on these screens.*

* **Tab 1: Calendar icon (label: "Calendar") -> Home Screen**
    * **5. Calendar Dashboard:** A monthly or weekly calendar view.
        * *State:* Dates have colored dots representing post status (Gray=Draft, Green=Approved).
        * *List below calendar:* Shows upcoming posts chronologically as cards. Each card shows a small thumbnail, scheduled time, platform icon, and a status badge.
        * *Header:* Shows current Brand Name with a dropdown arrow to switch brands.

* **Tab 2: Image icon (label: "Assets") -> Assets Screen**
    * **6. Brand Assets Library:** A two-tab view ("Logo", "Products"). Shows a grid of uploaded images. Has an "Add +" floating action button.

* **Tab 3: Settings icon (label: "Settings") -> Settings Screen**
    * **7. Settings Menu:** A list of options grouped by category.
        * *Group 1 (Current Brand):* "Brand Profile", "Connect Accounts", "Subscription".
        * *Group 2 (App):* "Switch Brand", "Help & Support", "Log Out".

**D. Detail & Action Views (Modals or Pushed Screens)**

8.  **Post Detail View (Modal):** Tapped from Calendar.
    * Shows large AI-generated image.
    * Caption text area (editable).
    * Scheduled time display.
    * Action Buttons: "Regenerate Image" (Secondary Color, outlined), "Approve for Posting" (Primary Color, filled).
9.  **Connect Accounts Screen (Pushed from Settings):**
    * List items for "Facebook Page" and "TikTok".
    * Each item has a "Connect" button. If connected, shows "Connected as [Page Name]" with a "Disconnect" option.
10. **Subscription Plan Screen (Pushed from Settings):**
    * Pricing card showing plan details (e.g., "$29/month").
    * List of benefits.
    * Large "Upgrade Now" button (triggers Phajay flow).
11. **Payment Webview Screen:** A full-screen WebView to display the Phajay payment URL.

---

## PART 2: TECHNICAL IMPLEMENTATION PLAN (For AI Full-Stack Coder)

### 2.1 Backend Implementation (Golang)

**Stack:** Go, Fiber v2, GORM (Postgres), AWS S3 SDK, Vertex AI SDK.

**B0. Setup & Infrastructure:**
* Init module. Setup Fiber router with logger/recover middleware.
* Load ENV: DB_DSN, S3_KEY/SECRET/BUCKET, JWT_SECRET, VERTEX_PROJECT_ID, PHAJAY_KEY/SECRET, SMS_KEY.
* Init GORM connection to Postgres. Auto-migrate schema.
* Init S3 client. Create helper function `uploadToS3(file, path) -> url`.

**B1. Database Schema (GORM Models):**
* `User`: ID(uuid), PhoneNumber(unique, string), CreatedAt.
* `BrandProfile`: ID(uuid), UserID(fk), Name, Industry, Tone, LogoURL, SubscriptionStatus(default:'trial'), SubscriptionExpiry(time).
* `BrandAsset`: ID(uuid), BrandID(fk), S3Key, URL, Type(string).
* `SocialConnection`: ID(uuid), BrandID(fk), Platform(string), ProviderAccountID(string), EncryptedToken([]byte), TokenExpiry(time). *UniqueIndex(BrandID, Platform, ProviderAccountID)*.
* `Post`: ID(uuid), BrandID(fk), ScheduledTime(time), Status(draft/approved/posted/failed), ImageURL, Caption, PlatformTarget(string), ExternalPostID.
* `PaymentTx`: ID(uuid), BrandID(fk), PhajayInvoiceID, Amount, Status.

**B2. Auth API (Phone OTP):**
* *Helper:* Generate 6-digit OTP, store in Redis (5min TTL), send via SMS API.
* `POST /api/auth/request-otp {phone}` -> Calls helper.
* `POST /api/auth/verify-otp {phone, code}` -> Validate OTP. Find/create User. Generate JWT access/refresh tokens with `user_id`. Return tokens.
* *Middleware:* JWT middleware extracting `user_id` for protected routes.

**B3. Brand API:**
* `GET /api/brands` -> List user's brands.
* `POST /api/brands {name, ...}` -> Create brand.
* `POST /api/brands/:id/assets` -> Multipart upload. Validate brand ownership. Upload to S3. Create BrandAsset record.

**B4. Social Connect API:**
* `GET /api/brands/:id/social/:platform/connect` -> Validate brand. Generate OAuth state. Return provider's redirect URL.
* `POST /api/brands/:id/social/:platform/callback {code}` -> Validate brand. Exchange code for provider token. Encrypt token (AES-GCM). Create/Update SocialConnection linking to `brand_id`.

**B5. Payment API (Phajay):**
* `POST /api/brands/:id/checkout` -> Validate brand. Call Phajay API to create invoice. Create 'pending' PaymentTx. Return payment URL.
* `POST /api/webhooks/phajay` -> Public endpoint. Verify signature. Update PaymentTx status. If 'paid', update BrandProfile subscription status to 'active'.

**B6. AI Generation Job (Cron):**
* Run nightly. Find active brands needing posts.
* *Prompt Service:* Function that takes BrandProfile + assets, constructs multimodal prompt for Gemini Pro Vision requesting JSON output (caption + visual description).
* *Execution:* Call Prompt Service -> Call Gemini API -> Call Imagen API (using description) -> Upload resulting image to S3 -> Create 'draft' Post record.

**B7. Posting Job (Cron):**
* Run every 10 mins. Find 'approved' posts due now.
* Load associated `SocialConnection` for the post's brand and target platform.
* Decrypt token. Call provider API (FB Graph / TikTok API) to publish image+caption. Update Post status.

---

### 2.2 Frontend Implementation (Flutter Mobile)

**Stack:** Flutter, Riverpod (state), GoRouter (nav), Dio (net), flutter_secure_storage, image_picker, webview_flutter.

**F0. Setup & Theme:**
* Init project. Add dependencies.
* Define `ThemeData` using palette from Part 1. Apply fonts and colors.
* Setup Dio with interceptor to handle JWT auth headers and 401 refresh logic.
* Setup GoRouter with auth guard redirecting to /login if no token stored.

**F1. Auth Flow (Screens 1-2):**
* Build Login/Verify UI.
* Submit calls B2 endpoints. On success, store tokens securely and navigate to Home.

**F2. Brand Creation (Screens 3-4):**
* Build multi-step UI for info and image picking.
* Submit calls B3 endpoints to create brand and upload assets.

**F3. Main Navigation (Screens 5-7):**
* Implement BottomNavigationBar with ShellRoute.
* **Calendar (Screen 5):** Fetch posts via API based on currently selected brand ID. Render calendar grid and list view cards with status colors. Header dropdown switches current brand state.
* **Assets (Screen 6):** Fetch and display grid of brand assets.
* **Settings (Screen 7):** Build list view UI leading to sub-screens.

**F4. Post Detail (Screen 8):**
* Modal UI showing image/caption.
* "Approve" button calls `PATCH /api/posts/:id/approve`.

**F5. Social Connect (Screen 9):**
* List providers. "Connect" button calls B4 endpoint to get URL.
* Launch URL in WebView or custom tab for OAuth flow.

**F6. Subscription (Screens 10-11):**
* UI showing plan. "Upgrade" calls B5 checkout endpoint.
* Launch received Phajay URL in full-screen WebView (Screen 11).