package lgzap

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gogo-kit/log"
)

func newLogger(buf *bytes.Buffer, keys log.Keys) log.Logger {
	return log.New(log.Config{
		Service:     "order-service",
		Environment: "test",
		Output:      buf,
		Keys:        keys,
		Driver:      Driver,
	})
}

func decode(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	require.Equal(t, 1, strings.Count(buf.String(), "\n"), "event must be a single line")
	var m map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &m))
	return m
}

func TestZapInfoContract(t *testing.T) {
	var buf bytes.Buffer
	newLogger(&buf, log.Keys{}).Info("order created", log.Event("ORDER_CREATED"), log.String("order_id", "ord-1"))

	m := decode(t, &buf)
	assert.Equal(t, "INFO", m["level"])
	assert.Equal(t, "order-service", m["service"])
	assert.Equal(t, "test", m["environment"])
	assert.Equal(t, "order created", m["message"])
	assert.Equal(t, "ORDER_CREATED", m["event"])
	assert.Equal(t, "ord-1", m["order_id"])
	assert.NotEmpty(t, m["timestamp"])
}

func TestZapLevels(t *testing.T) {
	cases := []struct {
		emit func(l log.Logger)
		want string
	}{
		{func(l log.Logger) { l.Info("m") }, "INFO"},
		{func(l log.Logger) { l.Warn("m") }, "WARN"},
		{func(l log.Logger) { l.Error(errors.New("x"), "m") }, "ERROR"},
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			var buf bytes.Buffer
			c.emit(newLogger(&buf, log.Keys{}))
			assert.Equal(t, c.want, decode(t, &buf)["level"])
		})
	}
}

func TestZapErrorContract(t *testing.T) {
	var buf bytes.Buffer
	err := log.Wrap(errors.New("gateway timeout"))
	newLogger(&buf, log.Keys{}).Error(err, "failed to create order", log.RequestID("req-1"))

	m := decode(t, &buf)
	assert.Equal(t, "ERROR", m["level"])
	assert.Equal(t, "req-1", m["request_id"])
	assert.Equal(t, "errorString", m["error_type"])
	assert.Equal(t, "gateway timeout", m["error_message"])
	assert.NotEmpty(t, m["stack_trace"])

	// stack must be a structured array of {func,file,line}, like the logrus driver.
	stack, ok := m["stack"].([]any)
	require.True(t, ok, "stack should be a JSON array")
	require.NotEmpty(t, stack)
	frame := stack[0].(map[string]any)
	assert.Contains(t, frame, "func")
	assert.Contains(t, frame, "file")
	assert.Contains(t, frame, "line")
}

func TestZapCustomKeys(t *testing.T) {
	var buf bytes.Buffer
	l := newLogger(&buf, log.Keys{ErrorMessage: "error", Message: "msg", RequestID: "trace_id"})
	l.Error(log.Wrap(errors.New("boom")), "failed", log.RequestID("req-9"))

	m := decode(t, &buf)
	assert.Equal(t, "boom", m["error"])
	assert.Equal(t, "failed", m["msg"])
	assert.Equal(t, "req-9", m["trace_id"])
	assert.NotContains(t, m, "error_message")
	assert.NotContains(t, m, "message")
	assert.NotContains(t, m, "request_id")
}

func TestZapDisabledLevelDropped(t *testing.T) {
	var buf bytes.Buffer
	l := log.New(log.Config{Output: &buf, Level: log.InfoLevel, Driver: Driver})
	l.Debug("dropped")
	assert.Empty(t, buf.String())
}
