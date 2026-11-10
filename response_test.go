package cloudrunfunction

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time {
	return c.now
}

var testNow = time.Date(2026, time.July, 20, 18, 19, 48, 0, time.UTC)

func newTestResponder() *JSONResponder {
	return NewJSONResponder(EnvelopeBodyBuilder{}, NewOriginCORSHeaderBuilder(LocalAllowOriginResolver{}), TTLCacheHeaderBuilder{}, fixedClock{now: testNow})
}

func TestBuildLeavesOutEmptyData(t *testing.T) {
	for _, data := range []any{nil, []string{}, map[string]int{}, [0]int{}} {
		if body := (EnvelopeBodyBuilder{}).Build(data, nil, true, nil, testNow); body.Data != nil {
			t.Errorf("%#v was kept", data)
		}
	}
}

func TestBuildKeepsData(t *testing.T) {
	for _, data := range []any{[]int{1}, map[string]int{"a": 1}, "text", 0} {
		if body := (EnvelopeBodyBuilder{}).Build(data, nil, true, nil, testNow); body.Data == nil {
			t.Errorf("%#v was dropped", data)
		}
	}
}

func TestBuildFormatsTimestampsAndVersion(t *testing.T) {
	inParis := testNow.In(time.FixedZone("CEST", 2*60*60))
	body := (EnvelopeBodyBuilder{}).Build(nil, &FunctionConfig{KRevision: "rev-3"}, true, nil, inParis)

	if body.TimestampISO8601 != "2026-07-20T18:19:48+00:00" || body.TimestampUnix != testNow.Unix() || *body.Version != "rev-3" {
		t.Fatalf("got %+v", body)
	}
}

func TestEncodeFallsBackWhenDataCannotBeEncoded(t *testing.T) {
	body := (EnvelopeBodyBuilder{}).Build([]float64{math.NaN()}, nil, true, nil, testNow)
	encoded, success, status := (EnvelopeBodyBuilder{}).Encode(body, http.StatusOK)

	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}

	if success || status != http.StatusInternalServerError || decoded[ResponseKeyError] != ErrorJSONEncoding || decoded[ResponseKeyData] != nil {
		t.Fatalf("got %v %d %s", success, status, encoded)
	}
}

func TestSuccessWritesTheEnvelope(t *testing.T) {
	recorder := httptest.NewRecorder()
	config := &FunctionConfig{KRevision: "rev-4", RequiredOrigin: "https://example.com", UseCacheTTL: intPointer(60), SurrogateKey: "key"}
	newTestResponder().Success(recorder, config, map[string]string{"url": "https://example.com/a&b"}, "")

	want := `{
    "data": {
        "url": "https://example.com/a&b"
    },
    "success": true,
    "timestamp_iso8601": "2026-07-20T18:19:48+00:00",
    "timestamp_unix": 1784571588,
    "version": "rev-4"
}
`
	if recorder.Body.String() != want {
		t.Fatalf("got %s", recorder.Body.String())
	}

	header := recorder.Header()
	if recorder.Code != http.StatusOK ||
		header.Get(HeaderContentType) != ContentTypeJSON ||
		header.Get(HeaderAllowMethods) != AllowMethodsValue ||
		header.Get(HeaderAllowOrigin) != "https://example.com" ||
		header.Get(HeaderCacheControl) != "s-maxage=60, max-age=60" ||
		header.Get(HeaderSurrogateKey) != "key" {
		t.Fatalf("got %d %v", recorder.Code, header)
	}
}

func TestErrorWritesTheEnvelopeWithoutCaching(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestResponder().Error(recorder, &FunctionConfig{KRevision: "rev-5", UseCacheTTL: intPointer(60)}, "broken", http.StatusBadRequest, "")

	if recorder.Code != http.StatusBadRequest || recorder.Header().Get(HeaderCacheControl) != "" || !strings.Contains(recorder.Body.String(), `"error": "broken"`) {
		t.Fatalf("got %d %v %s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}

func TestSystemClockIsUTC(t *testing.T) {
	if location := (SystemClock{}).Now().Location(); location != time.UTC {
		t.Fatalf("got %v", location)
	}
}
