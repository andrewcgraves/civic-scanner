package transcribe

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/config"
	"github.com/andrewcgraves/civic-scanner/api/internal/httpclient"
)

const (
	maxResponseBytes = 32 << 20
	gatewayPath      = "/v4/ai/transcription-model"
	gatewayMediaType = "audio/mpeg"
	gatewayBodyHead  = `{"audio":"`
	maxReplyTime     = time.Duration(math.MaxInt64 / 4)
)

var ErrInvalidProviderOptions = errors.New("transcribe: provider options must be a JSON object")

type gateway struct {
	cfg  config.Transcription
	http *http.Client
}

func newGateway(cfg config.Transcription) *gateway {
	return &gateway{cfg: cfg, http: httpclient.New(cfg.Timeout)}
}

func (g *gateway) acceptsDirect(path string) bool {
	return strings.EqualFold(filepath.Ext(path), chunkExtension)
}

type gatewayReply struct {
	Text              string  `json:"text"`
	DurationInSeconds float64 `json:"durationInSeconds"`
	Segments          []struct {
		Text        string  `json:"text"`
		StartSecond float64 `json:"startSecond"`
		EndSecond   float64 `json:"endSecond"`
	} `json:"segments"`
	ProviderMetadata struct {
		ElevenLabs struct {
			Words []elevenLabsWord `json:"words"`
		} `json:"elevenlabs"`
		Azure struct {
			Phrases []azurePhrase `json:"phrases"`
		} `json:"azure"`
	} `json:"providerMetadata"`
}

func (g *gateway) transcribeFile(ctx context.Context, path string) (Transcript, error) {
	suffix, err := g.requestSuffix()
	if err != nil {
		return Transcript{}, err
	}
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return Transcript{}, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return Transcript{}, err
	}

	body := newBase64Body(file, gatewayBodyHead, suffix)
	defer func() { _ = body.Close() }()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(g.cfg.BaseURL, "/")+gatewayPath, body)
	if err != nil {
		return Transcript{}, err
	}
	req.ContentLength = int64(len(gatewayBodyHead)) + int64(base64.StdEncoding.EncodedLen(int(info.Size()))) + int64(len(suffix))
	req.Header.Set("Authorization", "Bearer "+g.cfg.APIKey.Reveal())
	req.Header.Set("ai-gateway-protocol-version", "0.0.1")
	req.Header.Set("ai-transcription-model-specification-version", "4")
	req.Header.Set("ai-model-id", g.cfg.Model)
	req.Header.Set("Content-Type", "application/json")

	raw, err := send(g.http, req, "gateway", gatewayRetryableStatus)
	if err != nil {
		return Transcript{}, err
	}
	var parsed gatewayReply
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Transcript{}, &Error{Retryable: true, Err: fmt.Errorf("decode response: %w", err)}
	}
	if err := checkReplyTimes(parsed); err != nil {
		return Transcript{}, err
	}
	parsed.ProviderMetadata.ElevenLabs.Words = wordsInTimeOrder(parsed.ProviderMetadata.ElevenLabs.Words)
	segments := gatewaySegments(parsed)
	return Transcript{
		Text:     joinText(segments, parsed.Text),
		Segments: segments,
		Words:    gatewayWords(parsed.ProviderMetadata.ElevenLabs.Words),
		Duration: seconds(parsed.DurationInSeconds),
	}, nil
}

func checkReplyTimes(r gatewayReply) error {
	for i, seg := range r.Segments {
		if !readableSeconds(seg.StartSecond) || !readableSeconds(seg.EndSecond) {
			return fmt.Errorf("%w: segment %d runs from %v to %v seconds", ErrInvalidReply, i, seg.StartSecond, seg.EndSecond)
		}
	}
	for i, p := range r.ProviderMetadata.Azure.Phrases {
		if p.OffsetMilliseconds != nil && !readableSeconds(*p.OffsetMilliseconds/1000) ||
			p.DurationMilliseconds != nil && !readableSeconds(*p.DurationMilliseconds/1000) {
			return fmt.Errorf("%w: phrase %d has an offset or duration that is not a time", ErrInvalidReply, i)
		}
	}
	for i, w := range r.ProviderMetadata.ElevenLabs.Words {
		if w.Type != "spacing" && (!readableSeconds(w.Start) || !readableSeconds(w.End)) {
			return fmt.Errorf("%w: word %d runs from %v to %v seconds", ErrInvalidReply, i, w.Start, w.End)
		}
	}
	return nil
}

func readableSeconds(v float64) bool {
	return v >= 0 && v <= maxReplyTime.Seconds()
}

func (g *gateway) requestSuffix() (string, error) {
	suffix := `","mediaType":"` + gatewayMediaType + `"`
	if g.cfg.ProviderOptions != "" {
		var object map[string]json.RawMessage
		if err := json.Unmarshal([]byte(g.cfg.ProviderOptions), &object); err != nil {
			return "", fmt.Errorf("%w: %w", ErrInvalidProviderOptions, err)
		}
		suffix += `,"providerOptions":` + g.cfg.ProviderOptions
	}
	return suffix + "}", nil
}

func gatewayRetryableStatus(code int) bool {
	return code == http.StatusPaymentRequired || retryableStatus(code)
}

func retryableStatus(code int) bool {
	return code == http.StatusRequestTimeout || code == http.StatusTooManyRequests || code >= http.StatusInternalServerError
}

func seconds(v float64) time.Duration {
	return time.Duration(math.Round(v * float64(time.Second)))
}

func gatewaySegments(r gatewayReply) []Segment {
	segments := replySegments(r)
	slices.SortStableFunc(segments, func(a, b Segment) int { return cmp.Compare(a.Start, b.Start) })
	return segments
}

func replySegments(r gatewayReply) []Segment {
	if segments := azureSegments(r.ProviderMetadata.Azure.Phrases); len(segments) > 0 {
		return segments
	}
	if words := r.ProviderMetadata.ElevenLabs.Words; len(words) > 0 {
		return segmentsFromWords(words)
	}
	segments := make([]Segment, 0, len(r.Segments))
	for _, s := range r.Segments {
		segments = append(segments, Segment{Start: seconds(s.StartSecond), End: seconds(s.EndSecond), Text: strings.TrimSpace(s.Text)})
	}
	return segments
}

type base64Body struct {
	io.Reader
	closer io.Closer
	done   <-chan struct{}
}

func newBase64Body(src io.Reader, prefix, suffix string) *base64Body {
	pr, pw := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		enc := base64.NewEncoder(base64.StdEncoding, pw)
		_, err := io.Copy(enc, src)
		if err == nil {
			err = enc.Close()
		}
		_ = pw.CloseWithError(err)
	}()
	return &base64Body{
		Reader: io.MultiReader(strings.NewReader(prefix), pr, strings.NewReader(suffix)),
		closer: pr,
		done:   done,
	}
}

func (b *base64Body) Close() error {
	err := b.closer.Close()
	<-b.done
	return err
}
