package llm

import (
	"context"
	"iter"
	"sync"
	"time"
)

// RateLimit configures a shared request-rate limit for a Provider. A window with
// a zero value is unlimited. The limit is enforced across ALL callers that share
// the same Provider instance (one limiter per provider), so any number of
// concurrent agents using one Provider are bounded by a single limit.
//
// Only the logical request is counted: transport retries inside a single Stream
// call do not reserve the prompt again.
type RateLimit struct {
	PerSecond float64 // max requests per second (0 = unlimited)
	PerMinute float64 // max requests per minute (0 = unlimited)
	// TokensPerMinute caps estimated serialized request tokens across all callers
	// sharing this provider. It is an admission-control estimate, not billing
	// usage: output is unknown before the request and provider tokenizers differ.
	TokensPerMinute float64
	// Burst is the per-second bucket capacity (how many may go at once before
	// smoothing). 0 = default to PerSecond.
	Burst float64
	// OnWait, when set, is called once per acquired request with how long the
	// caller blocked on the limiter (0 if it passed immediately). Observability
	// hook; nil disables it.
	OnWait func(blocked time.Duration)
}

// rateLimiter enforces PerSecond AND PerMinute simultaneously. Safe for
// concurrent use by many goroutines. A nil *rateLimiter is a no-op (unlimited).
type rateLimiter struct {
	sec    *bucket
	min    *bucket
	tokens *bucket
	onWait func(time.Duration)
}

func newRateLimiter(rl RateLimit) *rateLimiter {
	if rl.PerSecond <= 0 && rl.PerMinute <= 0 && rl.TokensPerMinute <= 0 {
		return nil // unlimited
	}
	l := &rateLimiter{onWait: rl.OnWait}
	if rl.PerSecond > 0 {
		burst := rl.Burst
		if burst <= 0 {
			burst = rl.PerSecond
		}
		l.sec = newBucket(rl.PerSecond, burst)
	}
	if rl.PerMinute > 0 {
		l.min = newBucket(rl.PerMinute/60.0, rl.PerMinute) // burst = a full minute
	}
	if rl.TokensPerMinute > 0 {
		l.tokens = newBucket(rl.TokensPerMinute/60.0, rl.TokensPerMinute)
	}
	return l
}

// Wait blocks until one request and its estimated input tokens are permitted by
// all configured windows, or ctx is done.
// A nil receiver returns immediately (unlimited).
func (l *rateLimiter) Wait(ctx context.Context, estimatedTokens ...float64) error {
	if l == nil {
		return nil
	}
	var d time.Duration
	tokenCost := 0.0
	if l.sec != nil {
		d = l.sec.reserveN(1)
	}
	if l.min != nil {
		if dm := l.min.reserveN(1); dm > d {
			d = dm
		}
	}
	if l.tokens != nil && len(estimatedTokens) > 0 && estimatedTokens[0] > 0 {
		tokenCost = estimatedTokens[0]
		if dt := l.tokens.reserveN(tokenCost); dt > d {
			d = dt
		}
	}
	if d <= 0 {
		l.report(0)
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		if l.sec != nil {
			l.sec.refundN(1)
		}
		if l.min != nil {
			l.min.refundN(1)
		}
		if l.tokens != nil && tokenCost > 0 {
			l.tokens.refundN(tokenCost)
		}
		return ctx.Err()
	case <-t.C:
		l.report(d)
		return nil
	}
}

func (l *rateLimiter) report(d time.Duration) {
	if l.onWait != nil {
		l.onWait(d)
	}
}

// bucket is a token bucket: tokens refill at rate/sec up to burst; reserveN
// reserves the requested amount (going negative for future capacity) and
// returns how long the caller must wait for it.
type bucket struct {
	mu     sync.Mutex
	rate   float64 // tokens per second
	burst  float64
	tokens float64
	last   time.Time
}

func newBucket(rate, burst float64) *bucket {
	return &bucket{rate: rate, burst: burst, tokens: burst, last: time.Now()}
}

func (b *bucket) reserveN(n float64) time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	b.tokens += now.Sub(b.last).Seconds() * b.rate
	if b.tokens > b.burst {
		b.tokens = b.burst
	}
	b.last = now
	b.tokens -= n
	if b.tokens >= 0 {
		return 0
	}
	return time.Duration(-b.tokens / b.rate * float64(time.Second))
}

func (b *bucket) refundN(n float64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tokens += n
	if b.tokens > b.burst {
		b.tokens = b.burst
	}
}

// RateLimited wraps any Provider so that all of its Stream calls share one rate
// limit. Use it for custom Provider implementations; the built-in providers take
// a RateLimit via Config. Returns p unchanged if rl imposes no limit.
func RateLimited(p Provider, rl RateLimit) Provider {
	l := newRateLimiter(rl)
	if l == nil {
		return p
	}
	return &rateLimitedProvider{p: p, l: l}
}

type rateLimitedProvider struct {
	p Provider
	l *rateLimiter
}

func (rp *rateLimitedProvider) Stream(ctx context.Context, req CompletionRequest) iter.Seq2[StreamEvent, error] {
	return func(yield func(StreamEvent, error) bool) {
		if err := rp.l.Wait(ctx, estimateRequestTokens(req)); err != nil {
			yield(StreamEvent{}, err)
			return
		}
		for ev, e := range rp.p.Stream(ctx, req) {
			if !yield(ev, e) {
				return
			}
		}
	}
}

func (rp *rateLimitedProvider) Complete(ctx context.Context, req CompletionRequest) (Message, string, Usage, error) {
	if err := rp.l.Wait(ctx, estimateRequestTokens(req)); err != nil {
		return Message{}, "", Usage{}, err
	}
	return rp.p.Complete(ctx, req)
}

// estimateRequestTokens is intentionally conservative and tokenizer-neutral.
// JSON/provider framing adds overhead, so use roughly 3.5 UTF-8 bytes per token.
func estimateRequestTokens(req CompletionRequest) float64 {
	n := 0
	for _, s := range req.System {
		n += len(s)
	}
	for _, m := range req.Messages {
		n += contentBlocksLen(m.Content)
	}
	for _, tool := range req.Tools {
		n += len(tool.Name) + len(tool.Description) + len(tool.InputSchema)*120
	}
	return float64(n*2) / 7
}

func contentBlocksLen(blocks []ContentBlock) int {
	n := 0
	for _, block := range blocks {
		n += len(block.Text) + len(block.Thinking) + len(block.Input) + len(block.Name)
		if len(block.Content) > 0 {
			n += contentBlocksLen(block.Content)
		}
	}
	return n
}
