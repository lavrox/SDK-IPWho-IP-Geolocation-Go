# IPWho ([ipwho.org](https://www.ipwho.org)) Go SDK

[![Go version](https://img.shields.io/badge/go-1.21+-00ADD8.svg)](https://go.dev/) [![license](https://img.shields.io/badge/license-MIT-green.svg)](https://github.com/lavrox/SDK-IPWho-IP-Geolocation-Go/blob/main/LICENSE)

Official Go client for the [IPWho](https://www.ipwho.org) IP Geolocation API. One call returns the **full** payload: geolocation, timezone, flag, currency, connection (ASN/ISP), security, and user-agent when present.

There is no extra registry: `go get` uses the GitHub module.

- Website: [https://www.ipwho.org](https://www.ipwho.org)
- API docs: [https://www.ipwho.org/docs](https://www.ipwho.org/docs)
- Get an API key: [https://www.ipwho.org/free-plan](https://www.ipwho.org/free-plan) (free [Lavrox](https://lavrox.com) account)
- Live API: [https://api.ipwho.org](https://api.ipwho.org)
- Source: [https://github.com/lavrox/SDK-IPWho-IP-Geolocation-Go](https://github.com/lavrox/SDK-IPWho-IP-Geolocation-Go)

## API key

Open a free [Lavrox](https://lavrox.com) account to get an API key for [IPWho](https://www.ipwho.org). Create your key at [ipwho.org/free-plan](https://www.ipwho.org/free-plan) — no credit card required.

## Installation

```bash
go get github.com/lavrox/SDK-IPWho-IP-Geolocation-Go/v2@v2.0.0
```

Go 1.21+. Stdlib only.

## Migrating from v1

1. Add the v2 dependency with the installation command above and change your imports
   to `github.com/lavrox/SDK-IPWho-IP-Geolocation-Go/v2`. The package name is
   still `ipwho`, and the lookup method signatures are unchanged.
2. Update custom gateways to accept or forward `Authorization: Bearer <key>`
   before upgrading. v1 put the key in the `apiKey` query parameter. v2 sends
   the key in the header.
3. Run `go mod tidy` once your imports are migrated. You can import both majors
   during a staged migration by using aliases such as `ipwhov1` and `ipwhov2`.
   Their named Go types are distinct.

## Quick Start

```go
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/lavrox/SDK-IPWho-IP-Geolocation-Go/v2"
)

func main() {
	client, err := ipwho.NewClient(os.Getenv("IPWHO_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	resp, err := client.Lookup("8.8.8.8", nil)
	if err != nil {
		log.Fatal(err)
	}
	me, err := client.Me(nil)
	if err != nil {
		log.Fatal(err)
	}
	bulk, err := client.Bulk([]string{"8.8.8.8", "1.1.1.1"}, nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(resp.Data.IP, me.Data.IP, len(bulk))
}
```

Successful JSON:

```
IpGeoResponse
├── Success bool
├── Message *string
└── Data *GeoData
    ├── IP
    ├── GeoLocation *GeoLocation
    ├── Timezone *Timezone
    ├── Flag *Flag
    ├── Currency *Currency
    ├── Connection *Connection
    ├── Security *Security
    └── UserAgent *UserAgent
```

The client sends your API key in the `Authorization` header, so it isn't part of the request URL.

Optional JSON fields are **pointers**. Check before dereference.

## Reading the full response (8.8.8.8)

Live [IPWho](https://www.ipwho.org) values: United States, ASN 15169, America/Chicago, dial code +1.

```go
resp, err := client.Lookup("8.8.8.8", nil)
if err != nil {
	log.Fatal(err)
}
data := resp.Data
fmt.Println(data.IP) // 8.8.8.8

if geo := data.GeoLocation; geo != nil && geo.Country != nil {
	fmt.Println(*geo.Country) // United States
}
if tz := data.Timezone; tz != nil && tz.TimeZone != nil {
	fmt.Println(*tz.TimeZone) // America/Chicago
}
if currency := data.Currency; currency != nil && currency.Code != nil {
	fmt.Println(*currency.Code) // USD
}
if conn := data.Connection; conn != nil && conn.AsnNumber != nil {
	fmt.Println(*conn.AsnNumber) // 15169
}

me, err := client.Me(nil)
if err != nil {
	log.Fatal(err)
}
fmt.Println(me.Data.IP)

bulk, err := client.Bulk([]string{"8.8.8.8", "1.1.1.1"}, nil)
if err != nil {
	log.Fatal(err)
}
for _, row := range bulk {
	if !row.Success {
		if row.Message != nil {
			fmt.Println(*row.Message)
		}
		continue
	}
	if row.Data == nil {
		continue
	}
	if geo := row.Data.GeoLocation; geo != nil && geo.Country != nil {
		fmt.Println(row.Data.IP, *geo.Country)
	}
}
```

Pass `nil` for default `LookupOptions`. `Fields` is a comma-separated filter.
For successful single-IP CSV and XML responses, `Data.IP` holds the raw
response text. A JSON failure envelope is returned as an SDK error.
Bulk uses JSON and returns `[]IpGeoResponse` in response order, including any
duplicates. Check `Success` on each row. A failed row can include an IP and a
message. Machine-readable error codes have no dedicated field in this API.

## API Reference

### `NewClient(apiKey string, opts ...ClientOption) (*Client, error)`

`WithBaseURL`, `WithHTTPClient`. Empty key returns an error. The key is sent as `Authorization: Bearer`.

### `Lookup(ip string, opts *LookupOptions) (*IpGeoResponse, error)`

### `Me(opts *LookupOptions) (*IpGeoResponse, error)`

### `Bulk(ips []string, opts *LookupOptions) ([]IpGeoResponse, error)`

### Errors

`*IpWhoError` provides `StatusCode` and `Message`. HTTP 404 and 429 return
`*NotFoundError` and `*RateLimitError`, respectively. To set a client-wide
timeout, pass an `http.Client` configured with `Timeout` to `WithHTTPClient`.

## Type Definitions

```go
type GeoLocation struct {
	Continent, ContinentCode, Country, CountryCode, Capital *string
	Region, RegionCode, City, PostalCode, DialCode          *string
	IsInEu                                                  *bool
	Latitude, Longitude, AccuracyRadius                     *float64
}

type Timezone struct {
	TimeZone, Abbr, Utc, CurrentTime *string
	Offset                           *float64
	IsDst                            *bool
}

type Flag struct{ FlagIcon, FlagUnicode *string }

type Currency struct {
	Code, Symbol, Name, NamePlural, HexUnicode *string
}

type Connection struct {
	AsnNumber                                *float64
	AsnOrg, Isp, Org, Domain, ConnectionType *string
}

type Security struct {
	IsVpn, IsTor *bool
	IsThreat     *string // low | medium | high
}
```

JSON tags match the live wire (`postal_Code`, `flag_Icon`, `isVpn`, `asn_number`, …).

## Troubleshooting

- Empty key: `ipwho: apiKey is required`. Key: [https://www.ipwho.org](https://www.ipwho.org).
- The SDK sends `ipwho-go-sdk/2.0.0` as its HTTP User-Agent.
- Nil pointers: city and user-agent are often unset on anycast IPs.

## Testing

```bash
go test ./...
```

These tests need no API key: they run against a local stand-in server. For a live check, which uses lookups from your quota:

```bash
IPWHO_API_KEY=your_key go run ./cmd/check
```

The live check lives in `cmd/check/test_ipwho.go` (it cannot sit next to `ipwho.go` at the repo root — that would mix `package main` and `package ipwho` in one directory).

## Changelog

### v2.0.0

- Adopt the `github.com/lavrox/SDK-IPWho-IP-Geolocation-Go/v2` module path.
- Decode flat and legacy nested bulk rows, including partial failures and nullable fields.
- Send the API key as `Authorization: Bearer` and redact it from SDK diagnostics.
- Preserve custom base URL path prefixes and routing queries.
- Report malformed response payloads and retain API failure messages or code-only HTTP errors.
- Return a typed error for JSON failure envelopes when CSV or XML was requested.

### v1.0.1

- Moved the module to `github.com/lavrox/SDK-IPWho-IP-Geolocation-Go`.

### v1.0.0

- `Lookup`, `Me`, `Bulk` matching [https://api.ipwho.org](https://api.ipwho.org)

## License

MIT License — see [LICENSE](LICENSE).

## Support

- Documentation: [https://www.ipwho.org/docs](https://www.ipwho.org/docs)
- Contact: [https://www.ipwho.org/contact](https://www.ipwho.org/contact)
- GitHub Issues: [https://github.com/lavrox/SDK-IPWho-IP-Geolocation-Go/issues](https://github.com/lavrox/SDK-IPWho-IP-Geolocation-Go/issues)
- Website: [https://www.ipwho.org](https://www.ipwho.org)

---

[IPWho](https://www.ipwho.org) — a [Lavrox](https://lavrox.com) network API.

[Lavrox](https://lavrox.com) — Independent API infrastructure. Lower latency, lower cost.
