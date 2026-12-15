// These tests run against a local stand-in server that replays recorded API
// responses. No API key and no network access are needed.
package ipwho

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

const testKey = "sk.test_secret_value"

type stub struct {
	mu       sync.Mutex
	status   int
	body     string
	requests []*http.Request
}

func (s *stub) setBody(body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.body = body
}

func (s *stub) seenRequests() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*http.Request(nil), s.requests...)
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func newStub(t *testing.T, status int, body string) (*stub, *Client) {
	t.Helper()
	s := &stub{status: status, body: body}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.Clone(r.Context()))
		body := s.body
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(s.status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	client, err := NewClient(testKey, WithBaseURL(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	return s, client
}

func TestKeyIsInTheHeaderAndNeverInTheURL(t *testing.T) {
	s, client := newStub(t, 200, fixture(t, "lookup"))
	if _, err := client.Lookup("8.8.8.8", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Me(nil); err != nil {
		t.Fatal(err)
	}
	s.setBody(fixture(t, "bulk"))
	if _, err := client.Bulk([]string{"8.8.8.8", "1.1.1.1"}, nil); err != nil {
		t.Fatal(err)
	}
	requests := s.seenRequests()
	if len(requests) != 3 {
		t.Fatalf("got %d requests", len(requests))
	}
	for _, r := range requests {
		if got := r.Header.Get("Authorization"); got != "Bearer "+testKey {
			t.Errorf("Authorization = %q", got)
		}
		url := r.URL.String()
		if strings.Contains(url, testKey) || strings.Contains(strings.ToLower(url), "apikey") {
			t.Errorf("key in URL: %s", url)
		}
	}
}

func TestLookup(t *testing.T) {
	s, client := newStub(t, 200, fixture(t, "lookup"))
	resp, err := client.Lookup("8.8.8.8", nil)
	if err != nil {
		t.Fatal(err)
	}
	d := resp.Data
	if got := s.seenRequests()[0].URL.RequestURI(); got != "/ip/8.8.8.8" {
		t.Errorf("request URI %s", got)
	}
	if d.IP != "8.8.8.8" || *d.GeoLocation.Country != "United States" || *d.GeoLocation.CountryCode != "US" {
		t.Errorf("unexpected data: %+v", d.GeoLocation)
	}
	if *d.Connection.AsnNumber != 15169 || *d.Timezone.TimeZone != "America/Chicago" || *d.Currency.Code != "USD" {
		t.Error("unexpected nested values")
	}
}

func TestLookupNullCurrency(t *testing.T) {
	_, client := newStub(t, 200, fixture(t, "lookup-null-currency"))
	resp, err := client.Lookup("1.1.1.1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Data.IP != "1.1.1.1" || resp.Data.Currency != nil {
		t.Errorf("unexpected data: %+v", resp.Data)
	}
}

func TestBulkReturnsDataForEveryAddress(t *testing.T) {
	_, client := newStub(t, 200, fixture(t, "bulk"))
	rows, err := client.Bulk([]string{"8.8.8.8", "1.1.1.1", "192.168.0.1", "9.9.9.9"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("got %d rows", len(rows))
	}
	for i, ip := range []string{"8.8.8.8", "1.1.1.1", "192.168.0.1", "9.9.9.9"} {
		if rows[i].Data == nil || rows[i].Data.IP != ip {
			t.Fatalf("row %d: data %+v", i, rows[i].Data)
		}
	}
	if !rows[0].Success || *rows[0].Data.GeoLocation.Country != "United States" || *rows[0].Data.Connection.AsnNumber != 15169 {
		t.Error("row 0 has no data")
	}
	if !rows[1].Success || rows[1].Data.Currency != nil || *rows[1].Data.Connection.AsnNumber != 13335 {
		t.Error("row 1 is wrong")
	}
	if rows[2].Success || rows[2].Data.GeoLocation != nil || *rows[2].Message != "Reserved range/Invalid IP address" {
		t.Error("row 2 should be a failed row")
	}
	if rows[3].Success || !strings.Contains(*rows[3].Message, "quota") {
		t.Error("row 3 should be a rate-limited row")
	}
}

func TestFieldsAndFormat(t *testing.T) {
	s, client := newStub(t, 200, fixture(t, "lookup"))
	if _, err := client.Lookup("8.8.8.8", &LookupOptions{Fields: "geoLocation,timezone"}); err != nil {
		t.Fatal(err)
	}
	if got := s.seenRequests()[0].URL.RequestURI(); got != "/ip/8.8.8.8?get=geoLocation%2Ctimezone" {
		t.Errorf("request URI %s", got)
	}
	s.setBody("ip,8.8.8.8")
	resp, err := client.Lookup("8.8.8.8", &LookupOptions{Format: "csv"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Data.IP != "ip,8.8.8.8" {
		t.Errorf("raw text %q", resp.Data.IP)
	}
}

func TestJSONFormatFallback(t *testing.T) {
	_, client := newStub(t, http.StatusOK, fixture(t, "lookup"))
	for _, format := range []string{"JSON", "unknown"} {
		resp, err := client.Lookup("8.8.8.8", &LookupOptions{Format: format})
		if err != nil || resp.Data == nil || resp.Data.IP != "8.8.8.8" {
			t.Errorf("format %q should decode JSON: %v, %v", format, resp, err)
		}
	}
}

func TestFormattedLookupRejectsJSONFailure(t *testing.T) {
	cases := []struct {
		format string
		body   string
		want   string
	}{
		{"csv", fmt.Sprintf("{\"success\":false,\"message\":\"rejected %s\"}", testKey), "rejected [redacted]"},
		{"XML", " \n{\"success\":false,\"error\":\"rate_limit_exceeded\"}\n", "rate_limit_exceeded"},
	}
	for _, tc := range cases {
		t.Run(tc.format, func(t *testing.T) {
			stub, client := newStub(t, http.StatusOK, tc.body)
			resp, err := client.Lookup("192.0.2.1", &LookupOptions{Format: tc.format})
			var apiError *IpWhoError
			if resp != nil || !errors.As(err, &apiError) || apiError.StatusCode != http.StatusOK || apiError.Message != tc.want {
				t.Errorf("expected typed JSON failure for HTTP 200, got response=%t and error=%v", resp != nil, err)
			}
			if got := stub.seenRequests()[0].URL.Query().Get("format"); got != tc.format {
				t.Errorf("request format = %q, want %q", got, tc.format)
			}
		})
	}

	_, client := newStub(t, http.StatusTooManyRequests, "{\"error\":\"rate_limit_exceeded\"}")
	resp, err := client.Lookup("192.0.2.1", &LookupOptions{Format: "xml"})
	var rateLimit *RateLimitError
	if resp != nil || !errors.As(err, &rateLimit) || rateLimit.Message != "rate_limit_exceeded" {
		t.Errorf("expected typed HTTP 429 error, got response=%t and error=%v", resp != nil, err)
	}
}

func TestXMLLookupKeepsRawSuccess(t *testing.T) {
	body := "<?xml version=\"1.0\"?>\n<response><success>true</success></response>\n"
	_, client := newStub(t, http.StatusOK, body)
	resp, err := client.Lookup("192.0.2.1", &LookupOptions{Format: "xml"})
	if err != nil || resp == nil || !resp.Success || resp.Data == nil || resp.Data.IP != body {
		t.Fatalf("expected unchanged raw XML body, got %v, %v", resp, err)
	}
}

func TestHTTPErrors(t *testing.T) {
	_, client := newStub(t, 404, `{"success":false,"message":"Reserved range/Invalid IP address"}`)
	_, err := client.Lookup("8.8.8.8", nil)
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Errorf("404: %T %v", err, err)
	}

	_, client = newStub(t, 429, `{"error":"rate_limit_exceeded"}`)
	_, err = client.Lookup("8.8.8.8", nil)
	var rateLimit *RateLimitError
	if !errors.As(err, &rateLimit) {
		t.Errorf("429: %T %v", err, err)
	}

	_, client = newStub(t, 401, `{"error":"invalid_api_key"}`)
	_, err = client.Lookup("8.8.8.8", nil)
	var apiError *IpWhoError
	if !errors.As(err, &apiError) || apiError.StatusCode != 401 {
		t.Errorf("401: %T %v", err, err)
	}
}

func TestConnectionFailureDoesNotRevealTheKey(t *testing.T) {
	client, err := NewClient(testKey, WithBaseURL("http://127.0.0.1:1"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Lookup("8.8.8.8", nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), testKey) {
		t.Errorf("key in error: %v", err)
	}
}

func TestKeyWithSurroundingWhitespaceIsTrimmed(t *testing.T) {
	s, client := newStub(t, 200, fixture(t, "lookup"))
	padded, err := NewClient("  "+testKey+"\n", WithBaseURL(client.baseURL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := padded.Lookup("8.8.8.8", nil); err != nil {
		t.Fatal(err)
	}
	if got := s.seenRequests()[0].Header.Get("Authorization"); got != "Bearer "+testKey {
		t.Errorf("Authorization = %q", got)
	}
}

func TestKeyWithInvalidCharactersIsRejectedWithoutRepeatingIt(t *testing.T) {
	_, err := NewClient("sk.secret_part\nmore")
	if err == nil || strings.Contains(err.Error(), "secret_part") {
		t.Errorf("got %v", err)
	}
	if _, err := NewClient("  \n"); err == nil {
		t.Error("a blank key should be rejected")
	}
}

func TestBaseURLPreservesEscapedPrefixAndRoutingQuery(t *testing.T) {
	s, client := newStub(t, http.StatusOK, fixture(t, "lookup"))
	client.baseURL += "/tenant%2Fedge/?route=blue&route=green&get=old&format=xml&apiKey=obsolete#ignored"
	if _, err := client.Lookup("2001:db8::1", &LookupOptions{Fields: "geoLocation"}); err != nil {
		t.Fatal(err)
	}
	s.setBody("{\"success\":true,\"data\":{\"responseArray\":[]}}")
	if _, err := client.Bulk([]string{"2001:db8::1", "8.8.8.8"}, &LookupOptions{Format: "csv"}); err != nil {
		t.Fatal(err)
	}
	requests := s.seenRequests()
	for i, want := range []string{
		"/tenant%2Fedge/ip/2001:db8::1?get=geoLocation&route=blue&route=green",
		"/tenant%2Fedge/bulk/2001:db8::1,8.8.8.8?get=old&route=blue&route=green",
	} {
		if got := requests[i].URL.RequestURI(); got != want {
			t.Errorf("request %d URI = %q, want %q", i, got, want)
		}
	}
}

func TestMalformedSuccessResponses(t *testing.T) {
	cases := []struct {
		name string
		body string
		bulk bool
	}{
		{"bad JSON", "{", false},
		{"null lookup", "null", false},
		{"missing lookup data", "{\"success\":true}", false},
		{"missing responseArray", "{\"success\":true,\"data\":{}}", true},
		{"null responseArray", "{\"success\":true,\"data\":{\"responseArray\":null}}", true},
		{"null row", "{\"success\":true,\"data\":{\"responseArray\":[null]}}", true},
		{"row without success", "{\"success\":true,\"data\":{\"responseArray\":[{\"ip\":\"8.8.8.8\"}]}}", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, client := newStub(t, http.StatusOK, tc.body)
			var err error
			if tc.bulk {
				_, err = client.Bulk([]string{"8.8.8.8"}, nil)
			} else {
				_, err = client.Lookup("8.8.8.8", nil)
			}
			var apiError *IpWhoError
			if !errors.As(err, &apiError) || apiError.StatusCode != http.StatusOK {
				t.Errorf("expected response error, got %v", err)
			}
		})
	}
}

func TestCredentialRedactionInErrorsAndClientFormatting(t *testing.T) {
	s, client := newStub(t, http.StatusOK, fmt.Sprintf(
		"{\"success\":false,\"message\":\"rejected %s\"}", testKey))
	for _, format := range []string{"%v", "%+v", "%#v"} {
		for _, value := range []any{client, *client} {
			if got := fmt.Sprintf(format, value); strings.Contains(got, testKey) {
				t.Errorf("%s exposed the key", format)
			}
		}
	}
	_, err := client.Me(nil)
	var apiError *IpWhoError
	if !errors.As(err, &apiError) || apiError.Message != "rejected [redacted]" {
		t.Errorf("unexpected API failure: %v", err)
	}
	s.setBody(fmt.Sprintf("{\"success\":true,\"data\":{\"responseArray\":[{\"success\":false,\"ip\":\"8.8.8.8\",\"message\":\"rejected %s\"}]}}", testKey))
	rows, err := client.Bulk([]string{"8.8.8.8"}, nil)
	if err != nil || len(rows) != 1 || rows[0].Message == nil || *rows[0].Message != "rejected [redacted]" {
		t.Fatalf("unexpected row failure: %v, %v", rows, err)
	}

	_, client = newStub(t, http.StatusTooManyRequests, fmt.Sprintf(
		"{\"success\":false,\"message\":\"rejected %s\"}", testKey))
	_, err = client.Me(nil)
	var rateLimit *RateLimitError
	if !errors.As(err, &rateLimit) || rateLimit.Message != "rejected [redacted]" {
		t.Errorf("unexpected HTTP failure: %v", err)
	}

	_, client = newStub(t, http.StatusUnauthorized, "{\"error\":\"invalid_api_key\"}")
	_, err = client.Me(nil)
	if !errors.As(err, &apiError) || apiError.Message != "invalid_api_key" {
		t.Errorf("code-only HTTP failure: %v", err)
	}
}
