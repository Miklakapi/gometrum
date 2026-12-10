package logsinks

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

type HttpSink struct {
	name     string
	deviceID string

	url     string
	method  string
	timeout time.Duration
	headers map[string]string
	codec   HttpCodec

	basicAuth          BasicAuth
	insecureSkipVerify bool

	queue *Queue[LogEvent]
	batch HttpBatch
	done  chan struct{}
}

type BasicAuth struct {
	Username string
	Password string
}

type HttpBatch struct {
	MaxItems int
	MaxWait  time.Duration
}

func NewHttpSink(
	name string,
	deviceID string,
	url string,
	method string,
	timeout time.Duration,
	headers map[string]string,
	codec HttpCodec,
	queueSize int,
	batch HttpBatch,
	basicAuth BasicAuth,
	insecureSkipVerify bool,
) *HttpSink {
	if method == "" {
		method = http.MethodPost
	}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	if batch.MaxItems <= 0 {
		batch.MaxItems = 20
	}
	if batch.MaxWait <= 0 {
		batch.MaxWait = 1 * time.Second
	}

	return &HttpSink{
		name:     name,
		deviceID: deviceID,
		url:      url,
		method:   method,
		timeout:  timeout,
		headers:  headers,
		codec:    codec,
		queue:    NewQueue[LogEvent](queueSize),
		batch:    batch,
		done:     make(chan struct{}),

		basicAuth:          basicAuth,
		insecureSkipVerify: insecureSkipVerify,
	}
}

func (s *HttpSink) Push(ev LogEvent) bool {
	return s.queue.Push(ev)
}

func (s *HttpSink) Start() {
	go s.loop()
}

func (s *HttpSink) Close() error {
	s.queue.Close()
	<-s.done
	return nil
}

func (s *HttpSink) loop() {
	defer close(s.done)

	client := &http.Client{Timeout: s.timeout}
	if s.insecureSkipVerify {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
		client.Transport = transport
	}

	batchable := s.codec == CodecNDJSON || s.codec == CodecLoki
	if !batchable {
		for ev := range s.queue.Chan() {
			s.send(client, []LogEvent{ev})
		}
		return
	}

	batch := make([]LogEvent, 0, s.batch.MaxItems)

	timer := time.NewTimer(s.batch.MaxWait)
	defer timer.Stop()

	flush := func() {
		if len(batch) == 0 {
			return
		}
		s.send(client, batch)
		batch = batch[:0]
	}

	for {
		select {
		case ev, ok := <-s.queue.Chan():
			if !ok {
				flush()
				return
			}

			batch = append(batch, ev)

			if len(batch) >= s.batch.MaxItems {
				flush()
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(s.batch.MaxWait)
			}

		case <-timer.C:
			flush()
			timer.Reset(s.batch.MaxWait)
		}
	}
}

// send reports errors on stderr, because logging them with slog would feed them back into this sink.
func (s *HttpSink) send(client *http.Client, batch []LogEvent) {
	if err := s.flush(client, batch); err != nil {
		fmt.Fprintf(os.Stderr, "log sink %q: %v\n", s.name, err)
	}
}

func (s *HttpSink) flush(client *http.Client, batch []LogEvent) error {
	if len(batch) == 0 {
		return nil
	}

	var body []byte
	var err error
	var contentType string

	switch s.codec {
	case CodecText:
		body = []byte(encodeTextLine(batch[0]))
		contentType = "text/plain; charset=utf-8"

	case CodecEventJSON:
		body, err = encodeEventJSON(batch[0])
		if err != nil {
			return err
		}
		contentType = "application/json"

	case CodecNDJSON:
		body, err = encodeNDJSON(batch)
		if err != nil {
			return err
		}
		contentType = "application/x-ndjson"

	case CodecLoki:
		labels := defaultLokiLabels(s.deviceID)
		body, err = encodeLoki(batch, labels)
		if err != nil {
			return err
		}
		contentType = "application/json"

	default:
		body, err = encodeNDJSON(batch)
		if err != nil {
			return err
		}
		contentType = "application/x-ndjson"
	}

	ctx, cancel := context.WithTimeout(context.Background(), s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, s.method, s.url, bytes.NewReader(body))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", contentType)
	for k, v := range s.headers {
		if strings.TrimSpace(k) == "" {
			continue
		}
		req.Header.Set(k, v)
	}
	if s.basicAuth.Username != "" {
		req.SetBasicAuth(s.basicAuth.Username, s.basicAuth.Password)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("unexpected status: %s", resp.Status)
	}

	return nil
}
