package log

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// Distinct webhook paths catch cross-level routing mistakes that a shared
// endpoint cannot detect. Exercise every filtering boundary and format variant.
func TestLoggerRoutingAndFiltering(t *testing.T) {
	type delivery struct{ Path, Text string }
	var deliveries []delivery
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var payload struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Errorf("decode payload: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		deliveries = append(deliveries, delivery{request.URL.Path, payload.Text})
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	for _, level := range []LogLevel{LevelError, LevelWarning, LevelInfo, LevelDebug, LevelTrace} {
		t.Run(fmt.Sprintf("level_%d", level), func(t *testing.T) {
			deliveries = nil
			logger := New("").WithWriter(LogWriter{
				Log: server.URL + "/log", Error: server.URL + "/error",
				Warning: server.URL + "/warning", Info: server.URL + "/info",
				Debug: server.URL + "/debug", Trace: server.URL + "/trace", Level: level,
			})
			logger.SetPrefix("[app] ")
			tests := []struct {
				level        LogLevel
				path, prefix string
				calls        []func()
				texts        []string
			}{
				{LevelError, "/error", "ERRO: ", []func(){func() { logger.Error("message") }, func() { logger.Errorf("%s", "message") }, func() { logger.Errorln("message") }}, []string{"message\n", "message", "message\n"}},
				{LevelWarning, "/warning", "WARN: ", []func(){func() { logger.Warning("message") }, func() { logger.Warningf("%s", "message") }, func() { logger.Warningln("message") }}, []string{"message", "message", "message\n"}},
				{LevelInfo, "/info", "INFO: ", []func(){func() { logger.Info("message") }, func() { logger.Infof("%s", "message") }, func() { logger.Infoln("message") }}, []string{"message", "message", "message\n"}},
				{LevelDebug, "/debug", "DEBG: ", []func(){func() { logger.Debug("message") }, func() { logger.Debugf("%s", "message") }, func() { logger.Debugln("message") }}, []string{"message", "message", "message\n"}},
				{LevelTrace, "/trace", "TRCE: ", []func(){func() { logger.Trace("message") }, func() { logger.Tracef("%s", "message") }, func() { logger.Traceln("message") }}, []string{"message", "message", "message\n"}},
				{LevelInfo, "/log", "INFO: ", []func(){func() { logger.Log("message") }, func() { logger.Logf("%s", "message") }, func() { logger.Logln("message") }}, []string{"message", "message", "message\n"}},
			}
			var want []delivery
			for _, test := range tests {
				for index, call := range test.calls {
					call()
					if level >= test.level {
						want = append(want, delivery{test.path, "[app] " + test.prefix + test.texts[index]})
					}
				}
			}
			if err := logger.Err(); err != nil {
				t.Fatalf("logging failed: %v", err)
			}
			if !reflect.DeepEqual(deliveries, want) {
				t.Fatalf("deliveries = %#v; want %#v", deliveries, want)
			}
		})
	}
}
