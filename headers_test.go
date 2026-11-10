package cloudrunfunction

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestHeaderLineJoinsValues(t *testing.T) {
	header := http.Header{}
	header.Add("X-A", "one")
	header.Add("X-A", "two")

	if got := HeaderLine(header, "X-A"); got != "one, two" {
		t.Fatalf("got %q", got)
	}
}

func TestHeaderRequestAuthorizer(t *testing.T) {
	cases := []struct {
		name   string
		config FunctionConfig
		sent   string
		want   bool
	}{
		{"nothing configured", FunctionConfig{}, "", false},
		{"nothing configured, unauthenticated allowed", FunctionConfig{AllowUnauthenticated: true}, "", true},
		{"value without key", FunctionConfig{RequiredHeaderValue: "secret", AllowUnauthenticated: true}, "secret", false},
		{"key without value", FunctionConfig{RequiredHeaderKey: "X-Key", AllowUnauthenticated: true}, "", false},
		{"wrong value", FunctionConfig{RequiredHeaderKey: "X-Key", RequiredHeaderValue: "secret"}, "nope", false},
		{"right value", FunctionConfig{RequiredHeaderKey: "X-Key", RequiredHeaderValue: "secret"}, "secret", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.sent != "" {
				request.Header.Set("X-Key", tc.sent)
			}

			if got := (HeaderRequestAuthorizer{}).IsAuthorized(request, tc.config); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLocalAllowOriginResolver(t *testing.T) {
	const required = "https://example.com"

	cases := []struct {
		name       string
		origin     string
		debug      bool
		allowLocal bool
		want       string
	}{
		{"local origin, nothing allowed", "http://localhost:4000", false, false, required},
		{"local origin, local allowed", "http://localhost:4000", false, true, "http://localhost:4000"},
		{"local origin, debug", "http://127.0.0.1", true, false, "http://127.0.0.1"},
		{"ipv6 loopback", "http://[::1]:8080", false, true, "http://[::1]:8080"},
		{"remote origin", "https://evil.example", false, true, required},
		{"empty origin", "", false, true, required},
		{"unparseable origin", "://localhost", false, true, required},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (LocalAllowOriginResolver{}).Resolve(required, tc.origin, tc.debug, tc.allowLocal); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCORSHeaderBuilder(t *testing.T) {
	builder := NewOriginCORSHeaderBuilder(LocalAllowOriginResolver{})

	cases := []struct {
		name   string
		config *FunctionConfig
		want   http.Header
	}{
		{"no config", nil, http.Header{}},
		{"no required origin", &FunctionConfig{}, http.Header{}},
		{"required origin", &FunctionConfig{RequiredOrigin: "https://example.com"}, http.Header{
			HeaderAllowOrigin: {"https://example.com"},
			HeaderVary:        {"Accept-Encoding,Origin"},
		}},
		{"required origin and header", &FunctionConfig{RequiredOrigin: "https://example.com", RequiredHeaderKey: "X-Key"}, http.Header{
			HeaderAllowOrigin: {"https://example.com"},
			HeaderVary:        {"Accept-Encoding,Origin,X-Key"},
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			header := http.Header{}
			builder.Build(header, tc.config, "")
			if !reflect.DeepEqual(header, tc.want) {
				t.Fatalf("got %v, want %v", header, tc.want)
			}
		})
	}
}

func TestCacheHeaderBuilder(t *testing.T) {
	cases := []struct {
		name    string
		config  *FunctionConfig
		success bool
		want    http.Header
	}{
		{"error response", &FunctionConfig{UseCacheTTL: intPointer(60)}, false, http.Header{}},
		{"no config", nil, true, http.Header{}},
		{"nothing configured", &FunctionConfig{}, true, http.Header{}},
		{"zero TTLs", &FunctionConfig{UseCacheTTL: intPointer(0), UseCacheButRequestTTL: intPointer(0), UseCacheIfErrorTTL: intPointer(0)}, true, http.Header{}},
		{"all three TTLs", &FunctionConfig{UseCacheTTL: intPointer(3600), UseCacheButRequestTTL: intPointer(60), UseCacheIfErrorTTL: intPointer(120), SurrogateKey: "key"}, true, http.Header{
			HeaderCacheControl:     {"s-maxage=3600, max-age=3600, stale-while-revalidate=60, stale-if-error=120"},
			HeaderSurrogateControl: {"max-age=3600, stale-while-revalidate=60, stale-if-error=120"},
			HeaderSurrogateKey:     {"key"},
		}},
		{"browser TTL", &FunctionConfig{UseCacheTTL: intPointer(3600), UseBrowserCacheTTL: intPointer(30), UseCacheIfErrorTTL: intPointer(120)}, true, http.Header{
			HeaderCacheControl:     {"s-maxage=3600, max-age=30"},
			HeaderSurrogateControl: {"max-age=3600, stale-if-error=120"},
		}},
		{"browser TTL zero", &FunctionConfig{UseCacheTTL: intPointer(3600), UseBrowserCacheTTL: intPointer(0)}, true, http.Header{
			HeaderCacheControl:     {"s-maxage=3600, max-age=0, must-revalidate"},
			HeaderSurrogateControl: {"max-age=3600"},
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			header := http.Header{}
			TTLCacheHeaderBuilder{}.Build(header, tc.config, tc.success)
			if !reflect.DeepEqual(header, tc.want) {
				t.Fatalf("got %v, want %v", header, tc.want)
			}
		})
	}
}
