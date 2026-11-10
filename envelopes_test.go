package cloudrunfunction

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func loadEnvelopes(t *testing.T) *openapi3.T {
	t.Helper()

	document, err := openapi3.NewLoader().LoadFromData(EnvelopesOpenAPI)
	if err != nil {
		t.Fatal(err)
	}

	if err := document.Validate(context.Background()); err != nil {
		t.Fatal(err)
	}

	return document
}

func assertMatchesSchema(t *testing.T, document *openapi3.T, schemaName string, body []byte) {
	t.Helper()

	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}

	if err := document.Components.Schemas[schemaName].Value.VisitJSON(decoded); err != nil {
		t.Fatalf("%s does not match %s: %v", body, schemaName, err)
	}
}

func TestSuccessMatchesTheEnvelopeSchema(t *testing.T) {
	document := loadEnvelopes(t)

	for _, data := range []any{nil, []int{1}, map[string]string{"a": "b"}} {
		recorder := httptest.NewRecorder()
		newTestResponder().Success(recorder, &FunctionConfig{KRevision: "rev"}, data, "")
		assertMatchesSchema(t, document, "SuccessEnvelope", recorder.Body.Bytes())
	}
}

func TestErrorMatchesTheEnvelopeSchema(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestResponder().Error(recorder, &FunctionConfig{KRevision: "rev"}, ErrorUnhandled, http.StatusInternalServerError, "")

	assertMatchesSchema(t, loadEnvelopes(t), "ErrorEnvelope", recorder.Body.Bytes())
}
