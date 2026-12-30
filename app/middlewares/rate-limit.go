package middlewares

import (
	"crypto/sha256"
	"encoding/hex"
	"github.com/maulanashalihin/laju-go/app/session"
	"strconv"
	"sync"
	"time"

	"github.com/gofiber/fiber/v2"
)

// RateLimiterConfig holds the rate limiter configuration
type RateLimiterConfig struct {
	MaxRequests int                     // Maximum number of requests allowed
	Window      time.Duration           // Time window for the rate limit
	Message     string                  // Message to return when rate limit is exceeded
	StatusCode  int                     // HTTP status code to return
	SkipFailed  bool                    // Whether to skip failed requests (non-2xx)
	CustomKeyFn func(*fiber.Ctx) string // Custom key function (optional)
}

// RateLimiter implements a simple in-memory rate limiter
type RateLimiter struct {
	mu      sync.RWMutex
	entries map[string]*rateLimitEntry
	config  RateLimiterConfig
}

type rateLimitEntry struct {
	count     int
	resetTime time.Time
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(config RateLimiterConfig) *RateLimiter {
	if config.Message == "" {
		config.Message = "Too many requests, please try again later"
	}
	if config.StatusCode == 0 {
		config.StatusCode = fiber.StatusTooManyRequests
	}

	limiter := &RateLimiter{
		entries: make(map[string]*rateLimitEntry),
		config:  config,
	}

	// Start cleanup goroutine
	go limiter.cleanup()

	return limiter
}

// Limit returns a middleware function that applies rate limiting
func (rl *RateLimiter) Limit() fiber.Handler {
	return func(c *fiber.Ctx) error {
		// Get client identifier (IP address by default)
		key := rl.getClientKey(c)

		rl.mu.Lock()
		entry, exists := rl.entries[key]
		now := time.Now()

		if !exists || now.After(entry.resetTime) {
			// Create new entry or reset expired one
			rl.entries[key] = &rateLimitEntry{
				count:     1,
				resetTime: now.Add(rl.config.Window),
			}
			rl.mu.Unlock()
			return c.Next()
		}

		if entry.count >= rl.config.MaxRequests {
			// Rate limit exceeded
			rl.mu.Unlock()
			c.Set("Retry-After", strconv.Itoa(int(entry.resetTime.Sub(now).Seconds())))
			return c.Status(rl.config.StatusCode).JSON(fiber.Map{
				"error": rl.config.Message,
			})
		}

		// Increment counter
		entry.count++
		rl.mu.Unlock()

		return c.Next()
	}
}

// getClientKey returns the client identifier
func (rl *RateLimiter) getClientKey(c *fiber.Ctx) string {
	if rl.config.CustomKeyFn != nil {
		return rl.config.CustomKeyFn(c)
	}
	// Default: use IP address
	return c.IP()
}

// cleanup removes expired entries periodically
func (rl *RateLimiter) cleanup() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		rl.mu.Lock()
		now := time.Now()
		for key, entry := range rl.entries {
			if now.After(entry.resetTime) {
				delete(rl.entries, key)
			}
		}
		rl.mu.Unlock()
	}
}

// Reset clears all rate limit entries (useful for testing)
func (rl *RateLimiter) Reset() {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.entries = make(map[string]*rateLimitEntry)
}

// Predefined rate limiters for common use cases
var (
	// AuthRateLimit: 5 requests per 15 minutes (login, register)
	AuthRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 5,
		Window:      15 * time.Minute,
		Message:     "Too many authentication attempts, please try again in 15 minutes",
	})

	// PasswordResetRateLimit: 3 requests per hour
	PasswordResetRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 3,
		Window:      time.Hour,
		Message:     "Too many password reset requests, please try again in an hour",
	})

	// APIRateLimit: 100 requests per 15 minutes
	APIRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 100,
		Window:      15 * time.Minute,
		Message:     "Too many requests, please slow down",
	})

	// UploadRateLimit: 50 requests per hour
	UploadRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 50,
		Window:      time.Hour,
		Message:     "Too many upload requests, please try again later",
	})

	// MCPRateLimit: 120 AI agent requests per minute per token (or per IP
	// when no token is sent). An agent answering one question usually makes
	// a handful of tool calls.
	MCPRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 120,
		Window:      time.Minute,
		Message:     "Terlalu banyak permintaan AI agent, coba lagi sebentar lagi",
		CustomKeyFn: func(c *fiber.Ctx) string {
			if auth := c.Get(fiber.HeaderAuthorization); auth != "" {
				sum := sha256.Sum256([]byte(auth))
				return "mcp:" + hex.EncodeToString(sum[:8])
			}
			return "mcp-ip:" + c.IP()
		},
	})

	// APIV1RateLimit: 120 requests per minute per API key (or per IP without
	// one). The dashboard shares one database connection with the API.
	APIV1RateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 120,
		Window:      time.Minute,
		Message:     "terlalu_banyak_permintaan",
		CustomKeyFn: func(c *fiber.Ctx) string {
			if auth := c.Get(fiber.HeaderAuthorization); auth != "" {
				sum := sha256.Sum256([]byte(auth))
				return "api:" + hex.EncodeToString(sum[:8])
			}
			return "api-ip:" + c.IP()
		},
	})

	// OAuthRegisterRateLimit: AI apps register themselves (OAuth DCR) once per
	// connector setup; 20 per hour per IP is plenty.
	OAuthRegisterRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 20,
		Window:      time.Hour,
		Message:     "Terlalu banyak pendaftaran aplikasi, coba lagi nanti",
	})

	// OAuthTokenRateLimit: token exchange and refresh from Claude/ChatGPT
	// servers, 120 per minute per IP.
	OAuthTokenRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 120,
		Window:      time.Minute,
		Message:     "Terlalu banyak permintaan token, coba lagi sebentar lagi",
	})

	// HadirRateLimit: public attendance link, 30 tries per 10 minutes per IP
	// (enough for a family sharing one connection, too few to guess numbers).
	HadirRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 30,
		Window:      10 * time.Minute,
		Message:     "Terlalu banyak percobaan absensi, coba lagi beberapa menit lagi",
	})

	// IjazahRateLimit: certificate data form submits (private link), 20 per
	// 10 minutes per IP: room for a few corrections, little for guessing.
	IjazahRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 20,
		Window:      10 * time.Minute,
		Message:     "Terlalu banyak percobaan, coba lagi beberapa menit lagi",
	})

	// IjazahUnduhRateLimit: certificate PDF downloads (private link), 60 per
	// 10 minutes per IP. Each one is rendered on request.
	IjazahUnduhRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 60,
		Window:      10 * time.Minute,
		Message:     "Terlalu banyak unduhan, coba lagi beberapa menit lagi",
	})

	// DaftarRateLimit: public registration form submits, 20 per 10 minutes
	// per client IP (behind the proxy). Generous because mobile carriers put
	// many people behind one IP (CGNAT); the per-number limit (3/hour) and
	// the signed form token do the fine-grained work.
	DaftarRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 20,
		Window:      10 * time.Minute,
		CustomKeyFn: func(c *fiber.Ctx) string { return "daftar:" + session.ClientIP(c) },
		Message:     "Terlalu banyak pengiriman form, coba lagi beberapa menit lagi",
	})

	// DaftarUploadRateLimit: public payment proof uploads, 10 per 10 minutes per client IP.
	DaftarUploadRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 10,
		Window:      10 * time.Minute,
		CustomKeyFn: func(c *fiber.Ctx) string { return "daftar-bukti:" + session.ClientIP(c) },
		Message:     "Terlalu banyak unggahan, coba lagi beberapa menit lagi",
	})

	// AffiliateClickRateLimit: affiliate links /r/:kode, 60 per minute per client IP.
	AffiliateClickRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 60,
		Window:      time.Minute,
		CustomKeyFn: func(c *fiber.Ctx) string { return "aff-klik:" + session.ClientIP(c) },
	})

	// CSAIIngestRateLimit: 600 event batches per minute from the CS AI bridge.
	CSAIIngestRateLimit = NewRateLimiter(RateLimiterConfig{
		MaxRequests: 600,
		Window:      time.Minute,
		Message:     "Terlalu banyak event dari bridge",
		CustomKeyFn: func(c *fiber.Ctx) string { return "cs-ai-ingest" },
	})
)
