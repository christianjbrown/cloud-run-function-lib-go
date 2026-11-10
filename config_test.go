package cloudrunfunction

import (
	"reflect"
	"testing"
)

func intPointer(value int) *int {
	return &value
}

func TestNewEnvSplitsOnTheFirstEquals(t *testing.T) {
	env := NewEnv([]string{"A=1", "B=x=y", "C", "D="})

	want := Env{"A": "1", "B": "x=y", "C": "", "D": ""}
	if !reflect.DeepEqual(env, want) {
		t.Fatalf("got %v, want %v", env, want)
	}
}

func TestTransformRequiresKRevision(t *testing.T) {
	_, err := NewDefaultConfigTransformer().Transform(Env{})
	if err == nil || err.Error() != "K_REVISION not set or not a string" {
		t.Fatalf("got %v", err)
	}
}

func TestTransformWithOnlyKRevision(t *testing.T) {
	config, err := NewDefaultConfigTransformer().Transform(Env{EnvKRevision: "rev-1"})
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(config, FunctionConfig{KRevision: "rev-1"}) {
		t.Fatalf("got %+v", config)
	}
}

func TestTransformReadsEverything(t *testing.T) {
	config, err := NewDefaultConfigTransformer().Transform(Env{
		EnvKRevision:             "rev-2",
		EnvAllowLocalOrigins:     "true",
		EnvAllowUnauthenticated:  "true",
		EnvDebug:                 "true",
		EnvRequiredHeaderKey:     "X-Key",
		EnvRequiredHeaderValue:   "secret",
		EnvRequiredOrigin:        "https://example.com",
		EnvSurrogateKey:          "surrogate",
		EnvUseBrowserCacheTTL:    "0",
		EnvUseCacheTTL:           "3600",
		EnvUseCacheButRequestTTL: "60.9",
		EnvUseCacheIfErrorTTL:    "1e2",
	})
	if err != nil {
		t.Fatal(err)
	}

	want := FunctionConfig{
		KRevision:             "rev-2",
		AllowLocalOrigins:     true,
		AllowUnauthenticated:  true,
		Debug:                 true,
		RequiredHeaderKey:     "X-Key",
		RequiredHeaderValue:   "secret",
		RequiredOrigin:        "https://example.com",
		SurrogateKey:          "surrogate",
		UseBrowserCacheTTL:    intPointer(0),
		UseCacheButRequestTTL: intPointer(60),
		UseCacheIfErrorTTL:    intPointer(100),
		UseCacheTTL:           intPointer(3600),
	}
	if !reflect.DeepEqual(config, want) {
		t.Fatalf("got %+v, want %+v", config, want)
	}
}

func TestFlagApplierNeedsExactlyTrue(t *testing.T) {
	applier := NewFlagApplier(EnvDebug, func(config *FunctionConfig) { config.Debug = true })

	for _, value := range []string{"", "1", "TRUE", "yes"} {
		if applier.Apply(FunctionConfig{}, Env{EnvDebug: value}).Debug {
			t.Errorf("%q switched the flag on", value)
		}
	}
}

func TestStringApplierSkipsEmpty(t *testing.T) {
	applier := NewStringApplier(EnvRequiredOrigin, func(config *FunctionConfig, value string) { config.RequiredOrigin = value })

	if got := applier.Apply(FunctionConfig{RequiredOrigin: "kept"}, Env{EnvRequiredOrigin: ""}); got.RequiredOrigin != "kept" {
		t.Fatalf("got %q", got.RequiredOrigin)
	}
}

func TestTTLApplierSkipsWhatPHPSkipped(t *testing.T) {
	ignoresZero := NewTTLApplier(EnvUseCacheTTL, false, func(config *FunctionConfig, ttl int) { config.UseCacheTTL = &ttl })
	allowsZero := NewTTLApplier(EnvUseBrowserCacheTTL, true, func(config *FunctionConfig, ttl int) { config.UseBrowserCacheTTL = &ttl })

	for _, value := range []string{"", "0", "abc", "NaN", "Inf", "-Inf"} {
		if got := ignoresZero.Apply(FunctionConfig{}, Env{EnvUseCacheTTL: value}); got.UseCacheTTL != nil {
			t.Errorf("%q set the TTL to %d", value, *got.UseCacheTTL)
		}
	}

	if got := ignoresZero.Apply(FunctionConfig{}, Env{}); got.UseCacheTTL != nil {
		t.Error("an absent variable set the TTL")
	}

	for _, value := range []string{"", "abc"} {
		if got := allowsZero.Apply(FunctionConfig{}, Env{EnvUseBrowserCacheTTL: value}); got.UseBrowserCacheTTL != nil {
			t.Errorf("%q set the browser TTL", value)
		}
	}

	if got := allowsZero.Apply(FunctionConfig{}, Env{EnvUseBrowserCacheTTL: "0"}); got.UseBrowserCacheTTL == nil || *got.UseBrowserCacheTTL != 0 {
		t.Error("zero did not set the browser TTL")
	}
}
