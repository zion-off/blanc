package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
)

const droppedValueShown = 80

var errAfterResult = errors.New("output continues after the result")

type reportSink interface {
	report(text string)
	drop(value json.RawMessage)
}

type output struct {
	room    int
	cut     bool
	pipe    *io.PipeWriter
	decoded chan decoded
}

type decoded struct {
	result json.RawMessage
	err    error
}

func newOutput(limit int, sink reportSink) *output {
	r, w := io.Pipe()
	o := &output{room: limit, pipe: w, decoded: make(chan decoded, 1)}
	go func() { o.decoded <- split(r, sink) }()
	return o
}

func (o *output) Write(p []byte) (int, error) {
	kept := p[:min(o.room, len(p))]
	o.room -= len(kept)
	o.cut = o.cut || len(kept) < len(p)
	if len(kept) > 0 {
		o.pipe.Write(kept)
	}
	return len(p), nil
}

func (o *output) close() (json.RawMessage, error) {
	o.pipe.Close()
	d := <-o.decoded
	return d.result, d.err
}

func split(in io.Reader, sink reportSink) decoded {
	defer io.Copy(io.Discard, in)
	dec := json.NewDecoder(in)
	var result json.RawMessage
	for {
		var value json.RawMessage
		err := dec.Decode(&value)
		switch {
		case errors.Is(err, io.EOF):
			return decoded{result: result}
		case err != nil:
			return decoded{err: err}
		case result != nil:
			return decoded{err: errAfterResult}
		}
		if progress, ok := progressOf(value); ok {
			deliver(sink, progress)
			continue
		}
		result = value
	}
}

func progressOf(value json.RawMessage) (json.RawMessage, bool) {
	var object map[string]json.RawMessage
	if json.Unmarshal(value, &object) != nil || len(object) != 1 {
		return nil, false
	}
	progress, ok := object["progress"]
	return progress, ok
}

func deliver(sink reportSink, progress json.RawMessage) {
	var text string
	if json.Unmarshal(progress, &text) != nil || !isLine(text) {
		sink.drop(progress)
		return
	}
	sink.report(strings.TrimSpace(text))
}

type loggedReports struct {
	ctx   context.Context
	log   *slog.Logger
	attrs []any
	relay func(text string)
}

func (r loggedReports) report(text string) {
	r.log.DebugContext(r.ctx, "plugin reported progress", append(r.attrs, "progress", text)...)
	if r.relay != nil {
		r.relay(text)
	}
}

func (r loggedReports) drop(value json.RawMessage) {
	r.log.WarnContext(r.ctx, "plugin progress dropped: not one line of text", append(r.attrs, "value", clipped(string(value), droppedValueShown))...)
}

func clipped(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
