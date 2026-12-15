// go.mod (inline)
// module github.com/lavrox/SDK-IPWho-IP-Geolocation-Go/v2
// go 1.21

// Package ipwho provides a Go client for the IPWho IP Geolocation API.
// API docs: https://api.ipwho.org
package ipwho

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ────────────────────────────────────────────────────────────────────────────
// Version
// ────────────────────────────────────────────────────────────────────────────

const Version = "2.0.0"

// ────────────────────────────────────────────────────────────────────────────
// Domain models — mirrors OpenAPI components/schemas exactly.
// ────────────────────────────────────────────────────────────────────────────

// GeoLocation represents the geoLocation object.
type GeoLocation struct {
	Continent      *string  `json:"continent,omitempty"`
	ContinentCode  *string  `json:"continentCode,omitempty"`
	Country        *string  `json:"country,omitempty"`
	CountryCode    *string  `json:"countryCode,omitempty"`
	Capital        *string  `json:"capital,omitempty"`
	Region         *string  `json:"region,omitempty"`
	RegionCode     *string  `json:"regionCode,omitempty"`
	City           *string  `json:"city,omitempty"`
	PostalCode     *string  `json:"postal_Code,omitempty"`
	DialCode       *string  `json:"dial_code,omitempty"`
	IsInEu         *bool    `json:"is_in_eu,omitempty"`
	Latitude       *float64 `json:"latitude,omitempty"`
	Longitude      *float64 `json:"longitude,omitempty"`
	AccuracyRadius *float64 `json:"accuracy_radius,omitempty"`
}

// Timezone represents the timezone object.
type Timezone struct {
	TimeZone    *string  `json:"time_zone,omitempty"`
	Abbr        *string  `json:"abbr,omitempty"`
	Offset      *float64 `json:"offset,omitempty"`
	IsDst       *bool    `json:"is_dst,omitempty"`
	Utc         *string  `json:"utc,omitempty"`
	CurrentTime *string  `json:"current_time,omitempty"`
}

// Flag represents the flag object.
type Flag struct {
	FlagIcon    *string `json:"flag_Icon,omitempty"`
	FlagUnicode *string `json:"flag_unicode,omitempty"`
}

// Currency represents the currency object.
type Currency struct {
	Code       *string `json:"code,omitempty"`
	Symbol     *string `json:"symbol,omitempty"`
	Name       *string `json:"name,omitempty"`
	NamePlural *string `json:"name_plural,omitempty"`
	HexUnicode *string `json:"hex_unicode,omitempty"`
}

// Connection represents the connection object.
type Connection struct {
	AsnNumber      *float64 `json:"asn_number,omitempty"`
	AsnOrg         *string  `json:"asn_org,omitempty"`
	Isp            *string  `json:"isp,omitempty"`
	Org            *string  `json:"org,omitempty"`
	Domain         *string  `json:"domain,omitempty"`
	ConnectionType *string  `json:"connection_type,omitempty"`
}

// Security represents the security object.
type Security struct {
	IsVpn    *bool   `json:"isVpn,omitempty"`
	IsTor    *bool   `json:"isTor,omitempty"`
	IsThreat *string `json:"isThreat,omitempty"` // "low" | "medium" | "high"
}

// Browser represents the userAgent > browser sub-object.
type Browser struct {
	Name    *string `json:"name,omitempty"`
	Version *string `json:"version,omitempty"`
}

// Engine represents the userAgent > engine sub-object.
type Engine struct {
	Name    *string `json:"name,omitempty"`
	Version *string `json:"version,omitempty"`
}

// OS represents the userAgent > os sub-object.
type OS struct {
	Name    *string `json:"name,omitempty"`
	Version *string `json:"version,omitempty"`
}

// Device represents the userAgent > device sub-object.
type Device struct {
	Type   *string `json:"type,omitempty"`
	Vendor *string `json:"vendor,omitempty"`
	Model  *string `json:"model,omitempty"`
}

// CPU represents the userAgent > cpu sub-object.
type CPU struct {
	Architecture *string `json:"architecture,omitempty"`
}

// UserAgent represents the userAgent object.
type UserAgent struct {
	Browser *Browser `json:"browser,omitempty"`
	Engine  *Engine  `json:"engine,omitempty"`
	OS      *OS      `json:"os,omitempty"`
	Device  *Device  `json:"device,omitempty"`
	CPU     *CPU     `json:"cpu,omitempty"`
}

// GeoData is the “data“ payload inside a successful IpGeoResponse.
type GeoData struct {
	IP          string       `json:"ip"`
	GeoLocation *GeoLocation `json:"geoLocation,omitempty"`
	Timezone    *Timezone    `json:"timezone,omitempty"`
	Flag        *Flag        `json:"flag,omitempty"`
	Currency    *Currency    `json:"currency,omitempty"`
	Connection  *Connection  `json:"connection,omitempty"`
	Security    *Security    `json:"security,omitempty"`
	UserAgent   *UserAgent   `json:"userAgent,omitempty"`
}

// IpGeoResponse is the top-level API response wrapper.
type IpGeoResponse struct {
	Success bool     `json:"success"`
	Data    *GeoData `json:"data,omitempty"`
	Message *string  `json:"message,omitempty"`
}

// BulkResponseData wraps the responseArray for bulk lookups.
type BulkResponseData struct {
	ResponseArray []IpGeoResponse `json:"responseArray,omitempty"`
}

// UnmarshalJSON reads bulk rows. The API sends each row flat:
// {success, ip, geoLocation, ...} or {success: false, ip, message}.
// Rows already nested under "data" are accepted too.
func (d *BulkResponseData) UnmarshalJSON(b []byte) error {
	var raw struct {
		ResponseArray []json.RawMessage `json:"responseArray"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	if raw.ResponseArray == nil {
		d.ResponseArray = nil
		return nil
	}
	rows := make([]IpGeoResponse, len(raw.ResponseArray))
	for i, item := range raw.ResponseArray {
		var row struct {
			IpGeoResponse
			Success *bool `json:"success"`
		}
		if err := json.Unmarshal(item, &row); err != nil {
			return fmt.Errorf("bulk row %d: %w", i, err)
		}
		if row.Success == nil {
			return fmt.Errorf("bulk row %d: missing boolean success", i)
		}
		rows[i] = row.IpGeoResponse
		rows[i].Success = *row.Success
		if rows[i].Data == nil {
			data := &GeoData{}
			if err := json.Unmarshal(item, data); err != nil {
				return fmt.Errorf("bulk row %d: %w", i, err)
			}
			rows[i].Data = data
		}
	}
	d.ResponseArray = rows
	return nil
}

// BulkResponse is the top-level wrapper for /bulk/ endpoint responses.
type BulkResponse struct {
	Success bool              `json:"success"`
	Data    *BulkResponseData `json:"data,omitempty"`
}

// ErrorResponse represents an error payload returned on non-2xx responses.
type ErrorResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// ────────────────────────────────────────────────────────────────────────────
// Errors
// ────────────────────────────────────────────────────────────────────────────

// IpWhoError is the base error type returned by the client.
type IpWhoError struct {
	StatusCode int
	Message    string
}

func (e *IpWhoError) Error() string {
	return fmt.Sprintf("ipwho: HTTP %d: %s", e.StatusCode, e.Message)
}

// NotFoundError is returned when the API returns 404.
type NotFoundError struct{ IpWhoError }

// RateLimitError is returned when the API returns 429.
type RateLimitError struct{ IpWhoError }

// ────────────────────────────────────────────────────────────────────────────
// Client
// ────────────────────────────────────────────────────────────────────────────

const defaultBaseURL = "https://api.ipwho.org"
const defaultTimeout = 30 * time.Second

// ClientOption allows functional configuration of the Client.
type ClientOption func(*Client)

// WithBaseURL overrides the default API base URL.
func WithBaseURL(baseURL string) ClientOption {
	return func(c *Client) {
		c.baseURL = baseURL
	}
}

// WithHTTPClient overrides the default HTTP client.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		c.httpClient = httpClient
	}
}

// LookupOptions holds optional parameters for Lookup and Me calls.
type LookupOptions struct {
	Format string // "json" (default), "xml", "csv"
	Fields string // Comma-separated list of fields to return
}

// Client is the IPWho API client.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

// Format omits the client configuration from fmt diagnostics.
func (c Client) Format(state fmt.State, verb rune) {
	_, _ = io.WriteString(state, "ipwho.Client{[redacted]}")
}

// NewClient creates a new IPWho API client.
// apiKey is required. Additional options can be provided via ClientOption
// functions such as WithBaseURL or WithHTTPClient.
func NewClient(apiKey string, opts ...ClientOption) (*Client, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, errors.New("ipwho: apiKey is required")
	}
	// The key is sent in a header. Reject it here, without repeating it.
	if strings.IndexFunc(apiKey, func(r rune) bool { return r < ' ' || r > '~' }) >= 0 {
		return nil, errors.New("ipwho: apiKey contains characters that are not allowed")
	}
	c := &Client{
		apiKey:     apiKey,
		baseURL:    defaultBaseURL,
		httpClient: &http.Client{Timeout: defaultTimeout},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c, nil
}

// Lookup returns geolocation data for a specific IPv4 or IPv6 address.
func (c *Client) Lookup(ip string, opts *LookupOptions) (*IpGeoResponse, error) {
	return c.doGet("/ip/"+url.PathEscape(ip), opts)
}

// Me returns geolocation data for the caller's own IP address.
func (c *Client) Me(opts *LookupOptions) (*IpGeoResponse, error) {
	return c.doGet("/me", opts)
}

// Bulk performs geolocation lookups for multiple IP addresses in a single request.
// Rows are returned in response order, including duplicates. Check each row's
// Success. Failed rows can include an IP and a Message.
func (c *Client) Bulk(ips []string, opts *LookupOptions) ([]IpGeoResponse, error) {
	if len(ips) == 0 {
		return nil, errors.New("ipwho: ips must not be empty")
	}
	segments := make([]string, len(ips))
	for i, ip := range ips {
		segments[i] = url.PathEscape(ip)
	}
	params := c.buildParams(opts)
	params["format"] = nil // Bulk only returns JSON, even with a base URL format override.

	body, statusCode, err := c.doRequest("/bulk/"+strings.Join(segments, ","), params)
	if err != nil {
		return nil, err
	}

	if statusCode != http.StatusOK {
		return nil, c.mapHTTPError(statusCode, body)
	}

	var bulkResp BulkResponse
	if err := json.Unmarshal(body, &bulkResp); err != nil {
		return nil, &IpWhoError{
			StatusCode: statusCode,
			Message:    c.redact(fmt.Sprintf("failed to parse bulk response: %v", err)),
		}
	}
	if !bulkResp.Success {
		return nil, &IpWhoError{
			StatusCode: statusCode,
			Message:    c.failureMessage(body, "API returned success=false for bulk request"),
		}
	}
	if bulkResp.Data == nil || bulkResp.Data.ResponseArray == nil {
		return nil, &IpWhoError{
			StatusCode: statusCode,
			Message:    "bulk response has no responseArray",
		}
	}
	for i, row := range bulkResp.Data.ResponseArray {
		if row.Message != nil {
			message := c.redact(*row.Message)
			bulkResp.Data.ResponseArray[i].Message = &message
		}
	}
	return bulkResp.Data.ResponseArray, nil
}

// ── internal helpers ────────────────────────────────────────────────────────

// doGet performs a GET request and unmarshals the JSON response into an IpGeoResponse.
func (c *Client) doGet(path string, opts *LookupOptions) (*IpGeoResponse, error) {
	params := c.buildParams(opts)
	body, statusCode, err := c.doRequest(path, params)
	if err != nil {
		return nil, err
	}

	if statusCode != http.StatusOK {
		return nil, c.mapHTTPError(statusCode, body)
	}

	// Preserve raw CSV and XML, but check for a JSON failure first.
	format := strings.ToLower(params.Get("format"))
	if format == "csv" || format == "xml" {
		var envelope struct {
			Success *bool `json:"success"`
		}
		if json.Unmarshal(body, &envelope) == nil && envelope.Success != nil && !*envelope.Success {
			return nil, &IpWhoError{
				StatusCode: statusCode,
				Message:    c.failureMessage(body, "API returned success=false"),
			}
		}
		return &IpGeoResponse{
			Success: true,
			Data:    &GeoData{IP: string(body)},
		}, nil
	}

	var resp IpGeoResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, &IpWhoError{
			StatusCode: statusCode,
			Message:    c.redact(fmt.Sprintf("failed to parse response: %v", err)),
		}
	}
	if !resp.Success {
		return nil, &IpWhoError{
			StatusCode: statusCode,
			Message:    c.failureMessage(body, "API returned success=false"),
		}
	}
	if resp.Data == nil {
		return nil, &IpWhoError{StatusCode: statusCode, Message: "response has no data"}
	}
	if resp.Message != nil {
		message := c.redact(*resp.Message)
		resp.Message = &message
	}
	return &resp, nil
}

// buildParams constructs the query parameters from LookupOptions.
func (c *Client) buildParams(opts *LookupOptions) url.Values {
	// The API key is not a query parameter: doRequest sends it in a header.
	params := url.Values{"format": nil}
	if opts != nil {
		if opts.Format != "" && opts.Format != "json" {
			params.Set("format", opts.Format)
		}
		if opts.Fields != "" {
			params.Set("get", opts.Fields)
		}
	}
	return params
}

// doRequest appends an escaped route to the API base URL and executes a GET.
func (c *Client) doRequest(path string, params url.Values) ([]byte, int, error) {
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, 0, &IpWhoError{Message: c.redact(fmt.Sprintf("invalid API base URL: %v", err))}
	}
	base.RawPath = strings.TrimRight(base.EscapedPath(), "/") + path
	// Both components above are already valid escapes.
	base.Path, _ = url.PathUnescape(base.RawPath)
	base.Fragment, base.RawFragment = "", ""
	query := base.Query()
	for key, values := range params {
		if len(values) == 0 {
			query.Del(key)
		} else {
			query[key] = values
		}
	}
	for key := range query {
		if strings.EqualFold(key, "apiKey") {
			query.Del(key)
		}
	}
	base.RawQuery = query.Encode()
	req, err := http.NewRequest(http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, 0, &IpWhoError{Message: c.redact(fmt.Sprintf("failed to create request: %v", err))}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("User-Agent", fmt.Sprintf("ipwho-go-sdk/%s", Version))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, &IpWhoError{Message: c.redact(fmt.Sprintf("request failed: %v", err))}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, &IpWhoError{
			StatusCode: resp.StatusCode,
			Message:    c.redact(fmt.Sprintf("failed to read response body: %v", err)),
		}
	}
	return body, resp.StatusCode, nil
}

func (c *Client) redact(message string) string {
	if c.apiKey == "" {
		return message
	}
	return strings.NewReplacer(
		c.apiKey, "[redacted]",
		url.QueryEscape(c.apiKey), "[redacted]",
		url.PathEscape(c.apiKey), "[redacted]",
	).Replace(message)
}

func (c *Client) failureMessage(body []byte, fallback string) string {
	var payload struct {
		Message string `json:"message"`
		Code    string `json:"error"`
	}
	// Preserve usable fields even if the other field has an unexpected type.
	_ = json.Unmarshal(body, &payload)
	if payload.Message != "" {
		return c.redact(payload.Message)
	}
	if payload.Code != "" {
		return c.redact(payload.Code)
	}
	return c.redact(fallback)
}

// mapHTTPError converts an HTTP status code to the appropriate error type.
func (c *Client) mapHTTPError(statusCode int, body []byte) error {
	fallback := strings.TrimSpace(string(body))
	if fallback == "" {
		fallback = fmt.Sprintf("HTTP %d", statusCode)
	}
	msg := c.failureMessage(body, fallback)
	switch statusCode {
	case http.StatusNotFound:
		return &NotFoundError{IpWhoError{StatusCode: statusCode, Message: msg}}
	case http.StatusTooManyRequests:
		return &RateLimitError{IpWhoError{StatusCode: statusCode, Message: msg}}
	default:
		return &IpWhoError{StatusCode: statusCode, Message: msg}
	}
}

// Ensure convenience constructors satisfy the error interface.
var _ error = (*IpWhoError)(nil)
var _ error = (*NotFoundError)(nil)
var _ error = (*RateLimitError)(nil)

// ────────────────────────────────────────────────────────────────────────────
// Example usage
// ────────────────────────────────────────────────────────────────────────────

/*
package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/lavrox/SDK-IPWho-IP-Geolocation-Go/v2"
)

func main() {
	apiKey := os.Getenv("IPWHO_API_KEY")
	if apiKey == "" || strings.HasPrefix(apiKey, "sk.xx") {
		log.Fatal("Set IPWHO_API_KEY to run the example.")
	}
	client, err := ipwho.NewClient(apiKey)
	if err != nil {
		log.Fatal(err)
	}

	// Single lookup
	resp, err := client.Lookup("8.8.8.8", nil)
	if err != nil {
		log.Fatal(err)
	}
	if resp != nil && resp.Data != nil && resp.Data.GeoLocation != nil {
		gl := resp.Data.GeoLocation
		fmt.Printf("IP: %s  |  %s, %s (%v, %v)\n",
			resp.Data.IP, strOr(gl.City), strOr(gl.Country),
			floatOr(gl.Latitude), floatOr(gl.Longitude))
	}
	if resp != nil && resp.Data != nil && resp.Data.Currency != nil {
		cu := resp.Data.Currency
		fmt.Printf("Currency: %s (%s)\n", strOr(cu.Code), strOr(cu.Symbol))
	}

	// Self lookup
	me, err := client.Me(nil)
	if err != nil {
		log.Fatal(err)
	}
	if me != nil && me.Data != nil {
		fmt.Printf("\nMy IP: %s\n", me.Data.IP)
	}

	// Bulk lookup
	bulk, err := client.Bulk([]string{"8.8.8.8", "1.1.1.1"}, nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("\nBulk results: %d IPs\n", len(bulk))
	for _, b := range bulk {
		fmt.Printf("  - %s\n", b.Data.IP)
	}
}

func strOr(s *string) string {
	if s == nil { return "" }
	return *s
}
func floatOr(f *float64) float64 {
	if f == nil { return 0 }
	return *f
}
*/
