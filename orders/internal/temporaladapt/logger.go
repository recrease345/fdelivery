package temporaladapt

import "log/slog"

type SlogAdapter struct{ L *slog.Logger }

func (a SlogAdapter) Debug(msg string, kv ...any) { a.L.Debug(msg, kv...) }
func (a SlogAdapter) Info(msg string, kv ...any)  { a.L.Info(msg, kv...) }
func (a SlogAdapter) Warn(msg string, kv ...any)  { a.L.Warn(msg, kv...) }
func (a SlogAdapter) Error(msg string, kv ...any) { a.L.Error(msg, kv...) }
