package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Serve is `rolly mcp`: it reads requests from in and writes replies to out, one JSON object per
// line, until in ends or ctx is cancelled. It returns nil when the client closes the input, which is
// how an MCP client asks a server to stop.
//
// Nothing but MCP messages is ever written to out: "The server MUST NOT write anything to its stdout
// that is not a valid MCP message" (stdio transport). Logs go to Server.Log.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer, who Who) error {
	type inLine struct {
		data    []byte
		tooLong bool
		err     error
	}
	lines := make(chan inLine)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		r := bufio.NewReaderSize(in, 64<<10)
		for {
			data, tooLong, err := readLine(r, MaxMessageBytes)
			select {
			case lines <- inLine{data, tooLong, err}:
			case <-stop:
				return
			}
			if err != nil {
				return
			}
		}
	}()

	st := &state{}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false) // one compact line per message; Encode adds the newline
	for {
		var l inLine
		select {
		case <-ctx.Done():
			return nil
		case l = <-lines:
		}
		if l.err != nil {
			if errors.Is(l.err, io.EOF) {
				return nil
			}
			return fmt.Errorf("reading from the MCP client: %w", l.err)
		}
		var resp *response
		if l.tooLong {
			s.logf("refused a message longer than %d bytes", MaxMessageBytes)
			resp = failure(nil, codeInvalidRequest, fmt.Sprintf("Message too large: the limit is %d bytes", MaxMessageBytes), nil)
		} else {
			resp, _ = s.handle(ctx, st, who, l.data, nil)
		}
		if resp == nil {
			continue
		}
		if err := enc.Encode(resp); err != nil {
			return fmt.Errorf("writing to the MCP client: %w", err)
		}
	}
}

// readLine reads one line of at most limit bytes. A longer line is read to its end and reported as
// too long, so the next line starts clean.
func readLine(r *bufio.Reader, limit int) (line []byte, tooLong bool, err error) {
	for {
		chunk, more, err := r.ReadLine()
		if err != nil {
			return nil, false, err
		}
		if !tooLong {
			line = append(line, chunk...)
			if len(line) > limit {
				line, tooLong = nil, true
			}
		}
		if !more {
			return line, tooLong, nil
		}
	}
}
