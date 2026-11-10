package cloudrunfunction

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type stubProvider struct {
	data  any
	err   error
	panic any
}

func (p stubProvider) GetData(*http.Request) (any, error) {
	if p.panic != nil {
		panic(p.panic)
	}

	return p.data, p.err
}

type allowAll struct{}

func (allowAll) IsAuthorized(*http.Request, FunctionConfig) bool {
	return true
}

func serve(t *testing.T, provider DataProvider, config FunctionConfig, authorizer RequestAuthorizer) (*httptest.ResponseRecorder, map[string]any, string) {
	t.Helper()

	var logged bytes.Buffer
	function := NewCloudRunFunction(provider, config, authorizer, newTestResponder(), NewWriterErrorLogger(&logged))

	recorder := httptest.NewRecorder()
	function.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/route", nil))

	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	return recorder, body, logged.String()
}

func TestServeRefusesAnUnauthorizedRequest(t *testing.T) {
	recorder, body, _ := serve(t, stubProvider{data: []int{1}}, FunctionConfig{KRevision: "rev"}, HeaderRequestAuthorizer{})

	if recorder.Code != http.StatusUnauthorized || body[ResponseKeyError] != ErrorNotAuthorized || body[ResponseKeyVersion] != "rev" {
		t.Fatalf("got %d %v", recorder.Code, body)
	}
}

func TestServeReturnsData(t *testing.T) {
	recorder, body, _ := serve(t, stubProvider{data: []int{1, 2}}, FunctionConfig{}, allowAll{})

	if recorder.Code != http.StatusOK || body[ResponseKeySuccess] != true || fmt.Sprint(body[ResponseKeyData]) != "[1 2]" {
		t.Fatalf("got %d %v", recorder.Code, body)
	}
}

func TestServeAnswersABadRequest(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", NewBadRequestError("Invalid path"))
	recorder, body, logged := serve(t, stubProvider{err: err}, FunctionConfig{}, allowAll{})

	if recorder.Code != http.StatusBadRequest || body[ResponseKeyError] != "Invalid path" || logged != "" {
		t.Fatalf("got %d %v %q", recorder.Code, body, logged)
	}
}

func TestServeShowsAUserFriendlyMessage(t *testing.T) {
	cause := errors.New("connection refused")
	err := NewUserFriendlyError("The database is down", cause)
	recorder, body, _ := serve(t, stubProvider{err: err}, FunctionConfig{}, allowAll{})

	if recorder.Code != http.StatusInternalServerError || body[ResponseKeyError] != "The database is down" || !errors.Is(err, cause) {
		t.Fatalf("got %d %v", recorder.Code, body)
	}
}

func TestServeHidesAnUnhandledError(t *testing.T) {
	recorder, body, logged := serve(t, stubProvider{err: errors.New("secret detail")}, FunctionConfig{}, allowAll{})

	if recorder.Code != http.StatusInternalServerError || body[ResponseKeyError] != ErrorUnhandled || logged != "secret detail\n" {
		t.Fatalf("got %d %v %q", recorder.Code, body, logged)
	}
}

func TestServeShowsAnUnhandledErrorWhenDebugging(t *testing.T) {
	_, body, _ := serve(t, stubProvider{err: errors.New("detail")}, FunctionConfig{Debug: true}, allowAll{})

	if body[ResponseKeyError] != "detail" {
		t.Fatalf("got %v", body)
	}
}

func TestServeRecoversFromAPanic(t *testing.T) {
	recorder, body, logged := serve(t, stubProvider{panic: "boom"}, FunctionConfig{Debug: true}, allowAll{})

	if recorder.Code != http.StatusInternalServerError || body[ResponseKeyError] != ErrorUnhandled || !strings.Contains(logged, "panic: boom") {
		t.Fatalf("got %d %v %q", recorder.Code, body, logged)
	}
}

func TestNewWiresTheDefaults(t *testing.T) {
	var logged bytes.Buffer
	function := New(stubProvider{data: []int{1}}, FunctionConfig{AllowUnauthenticated: true}, &logged)

	recorder := httptest.NewRecorder()
	function.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("got %d", recorder.Code)
	}
}

func TestStartupFailureHandlerAnswersWithTheErrorEnvelope(t *testing.T) {
	for _, config := range []*FunctionConfig{nil, {KRevision: "rev"}} {
		recorder := httptest.NewRecorder()
		NewStartupFailureHandler(newTestResponder(), config).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

		var body map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}

		_, hasVersion := body[ResponseKeyVersion]
		if recorder.Code != http.StatusInternalServerError || body[ResponseKeyError] != ErrorUnhandled || hasVersion != (config != nil) {
			t.Fatalf("got %d %v", recorder.Code, body)
		}
	}
}
