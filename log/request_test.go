package log

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestWriteWebhookRequest(t *testing.T) {
	for _, test := range []struct {
		name   string
		prefix string
		text   string
	}{
		{name: "empty"},
		{name: "plain", text: "hello"},
		{name: "escaped", prefix: "[\"app\"]\\ ", text: "quote: \"hello\"\nnext\tline\\end\x00"},
		{name: "unicode", prefix: "日志: ", text: "café 世界 🚀"},
		{name: "markup", text: "<https://example.com?a=1&b=2|link>"},
	} {
		t.Run(test.name, func(t *testing.T) {
			const webhookPath = "/services/test/webhook"
			const webhookQuery = "token=test%2Bvalue"
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
				requests.Add(1)
				if request.Method != http.MethodPost {
					t.Errorf("method = %q, want POST", request.Method)
				}
				if request.URL.Path != webhookPath || request.URL.RawQuery != webhookQuery {
					t.Errorf("unexpected request target: %s", request.URL)
				}
				if got := request.Header.Get("Content-Type"); got != "application/json" {
					t.Errorf("Content-Type = %q, want application/json", got)
				}
				body, err := io.ReadAll(request.Body)
				if err != nil {
					t.Errorf("read payload: %v", err)
					return
				}
				var payload map[string]string
				if err := json.Unmarshal(body, &payload); err != nil {
					t.Errorf("decode payload: %v", err)
					return
				}
				want := map[string]string{"text": test.prefix + test.text}
				if !reflect.DeepEqual(payload, want) {
					t.Errorf("payload = %#v, want %#v", payload, want)
				}
				response.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()

			logger := New(server.URL + webhookPath + "?" + webhookQuery)
			logger.SetPrefix(test.prefix)
			input := []byte(test.text)
			original := bytes.Clone(input)
			written, err := logger.Writer.Write(input)
			if err != nil {
				t.Fatalf("Write: %v", err)
			}
			if written != len(input) {
				t.Errorf("written = %d, want %d input bytes", written, len(input))
			}
			if !bytes.Equal(input, original) {
				t.Errorf("Write mutated input: %q, want %q", input, original)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("requests = %d, want 1", got)
			}
		})
	}
}
