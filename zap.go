// Package lgzap provides an Uber zap backend for gkit/log. It implements
// log.Driver and is selected via Config.Driver:
//
//	log.New(log.Config{Service: "order-service", Driver: lgzap.Driver})
//
// It lives in its own module so zap's dependency tree never touches consumers of
// the core log package. Output is identical to the built-in logrus driver: a
// single line of JSON using the same contract keys, UPPERCASE levels and
// RFC3339 (UTC) timestamps.
package lgzap

import (
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/gogo-kit/log"
)

// Driver is a log.DriverFactory backed by zap. Pass it to log.Config.Driver.
func Driver(opts log.DriverOptions) log.Driver {
	encCfg := zapcore.EncoderConfig{
		TimeKey:        opts.Key(log.KeyTimestamp),
		LevelKey:       opts.Key(log.KeyLevel),
		MessageKey:     opts.Key(log.KeyMessage),
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeLevel:    zapcore.CapitalLevelEncoder, // INFO / WARN / ERROR / DEBUG
		EncodeTime:     utcRFC3339,                  // matches the logrus driver
		EncodeDuration: zapcore.MillisDurationEncoder,
	}

	core := zapcore.NewCore(
		zapcore.NewJSONEncoder(encCfg),
		zapcore.AddSync(opts.Output),
		zapLevel(opts.Level),
	)

	// service and environment are stamped on every event, just like the
	// logrus driver, using their resolved (possibly renamed) keys.
	logger := zap.New(core).With(
		zap.String(opts.Key(log.KeyService), opts.Service),
		zap.String(opts.Key(log.KeyEnvironment), opts.Environment),
	)

	return &driver{logger: logger, opts: opts}
}

type driver struct {
	logger *zap.Logger
	opts   log.DriverOptions
}

// Write renames the canonical data keys per the configured options and emits one
// event. Stack frames and other structured values pass through zap.Any, which
// JSON-encodes them identically to the logrus driver.
func (d *driver) Write(level log.Level, msg string, fields map[string]any) {
	ce := d.logger.Check(zapLevel(level), msg)
	if ce == nil {
		return
	}
	zfields := make([]zap.Field, 0, len(fields))
	for k, v := range fields {
		zfields = append(zfields, zap.Any(d.opts.Key(k), v))
	}
	ce.Write(zfields...)
}

func (d *driver) Enabled(level log.Level) bool {
	return d.logger.Core().Enabled(zapLevel(level))
}

func (d *driver) Sync() error { return d.logger.Sync() }

func zapLevel(l log.Level) zapcore.Level {
	switch l {
	case log.DebugLevel:
		return zapcore.DebugLevel
	case log.WarnLevel:
		return zapcore.WarnLevel
	case log.ErrorLevel:
		return zapcore.ErrorLevel
	default:
		return zapcore.InfoLevel
	}
}

func utcRFC3339(t time.Time, enc zapcore.PrimitiveArrayEncoder) {
	enc.AppendString(t.UTC().Format(time.RFC3339))
}
