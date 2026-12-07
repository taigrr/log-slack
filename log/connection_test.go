package log

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWebhookReusesConnectionAfterSuccessfulResponse(t *testing.T) {
	const deliveries = 3
	type delivery struct {
		remoteAddress string
		text          string
	}
	received := make(chan delivery, deliveries)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Errorf("decode webhook payload: %v", err)
			response.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- delivery{remoteAddress: request.RemoteAddr, text: payload.Text}
		// Exceed the error-body limit and the transport's small-body buffering.
		// Reuse therefore requires draining the successful response to EOF.
		if _, err := io.WriteString(response, strings.Repeat("ok", 32*1024)); err != nil {
			t.Errorf("write webhook response: %v", err)
		}
	}))
	defer server.Close()
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	logger := New(server.URL)
	writer := logger.Writer
	writer.Client = &http.Client{Transport: transport, Timeout: 5 * time.Second}
	logger.WithWriter(writer)

	var firstAddress string
	for index := range deliveries {
		message := fmt.Sprintf("delivery %d", index)
		logger.Info(message)
		if err := logger.Err(); err != nil {
			t.Fatalf("delivery %d: %v", index, err)
		}
		select {
		case got := <-received:
			if got.text != "INFO: "+message {
				t.Errorf("payload = %q, want %q", got.text, "INFO: "+message)
			}
			if index == 0 {
				firstAddress = got.remoteAddress
			} else if got.remoteAddress != firstAddress {
				t.Errorf("delivery %d opened connection %q instead of reusing %q", index, got.remoteAddress, firstAddress)
			}
		default:
			t.Fatalf("delivery %d did not reach webhook", index)
		}
	}
}
