package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/net/html"
	"google.golang.org/genai"
)

// ─── Message types ────────────────────────────────────────────────────────────

// ScrapingCompleteMsg carries scraped text plus any per-URL warnings.
type ScrapingCompleteMsg struct {
	Text     string
	Warnings []string
}

// ProgressMsg reports incremental scraping progress to the TUI.
type ProgressMsg struct {
	Fetched int
	Total   int
	URL     string
	Failed  bool
}

// progressDoneMsg signals the progress channel has been closed (all done).
type progressDoneMsg struct{}

// StreamChunkMsg carries one streaming chunk from the Gemini API.
type StreamChunkMsg struct {
	Chunk string
	Done  bool
	Err   error
}

// SummaryStreamingMsg signals the streaming goroutine has started.
type SummaryStreamingMsg struct{}

// SummaryReadyMsg is kept for compatibility but replaced by streaming.
type SummaryReadyMsg struct {
	Markdown string
}

// ErrMsg wraps a fatal error returned to the TUI.
type ErrMsg struct{ Err error }

func (e ErrMsg) Error() string { return e.Err.Error() }

// ─── Progress channel helpers ─────────────────────────────────────────────────

// WaitForProgress blocks on the progress channel and returns the next message.
// When the channel is closed it returns progressDoneMsg.
func WaitForProgress(ch <-chan ProgressMsg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return progressDoneMsg{}
		}
		return msg
	}
}

// ─── Streaming helper ─────────────────────────────────────────────────────────

// WaitForChunk blocks on the stream channel and returns the next chunk.
func WaitForChunk(ch <-chan StreamChunkMsg) tea.Cmd {
	return func() tea.Msg {
		return <-ch
	}
}

// ─── HTTP scraping ────────────────────────────────────────────────────────────

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

// ScrapeUrlsCmd concurrently fetches and strips HTML from all URLs.
// It writes ProgressMsg updates to progressCh and closes it when all goroutines
// are done, then returns ScrapingCompleteMsg (or ErrMsg if nothing succeeded).
func ScrapeUrlsCmd(urls []string, maxBodyBytes int64, progressCh chan<- ProgressMsg) tea.Cmd {
	return func() tea.Msg {
		if len(urls) == 0 {
			close(progressCh)
			return ErrMsg{Err: fmt.Errorf("no URLs selected")}
		}

		// Allow 30 s base + 10 s per URL so larger lists have enough time.
		timeout := 30*time.Second + time.Duration(len(urls))*10*time.Second
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		client := &http.Client{Timeout: 15 * time.Second}

		var mu sync.Mutex
		var wg sync.WaitGroup
		var builder strings.Builder
		var warnings []string
		var fetched atomic.Int32
		total := len(urls)

		for _, u := range urls {
			wg.Add(1)
			go func(url string) {
				defer wg.Done()

				text, err := fetchWithRetry(ctx, client, url, maxBodyBytes)
				count := int(fetched.Add(1))

				mu.Lock()
				if err != nil {
					warnings = append(warnings, fmt.Sprintf("⚠ %s: %v", url, err))
				} else {
					builder.WriteString(fmt.Sprintf("=== %s ===\n\n%s\n\n", url, text))
				}
				mu.Unlock()

				// Channel is buffered (capacity = total), so this never blocks.
				progressCh <- ProgressMsg{
					Fetched: count,
					Total:   total,
					URL:     url,
					Failed:  err != nil,
				}
			}(u)
		}

		wg.Wait()
		close(progressCh)

		content := builder.String()
		if strings.TrimSpace(content) == "" {
			return ErrMsg{Err: fmt.Errorf(
				"all endpoints failed:\n%s", strings.Join(warnings, "\n"),
			)}
		}
		return ScrapingCompleteMsg{Text: content, Warnings: warnings}
	}
}

// fetchWithRetry attempts to fetch a URL up to 3 times with exponential backoff
// (1 s then 2 s between attempts).
func fetchWithRetry(ctx context.Context, client *http.Client, u string, maxBodyBytes int64) (string, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			wait := time.Duration(1<<uint(attempt-1)) * time.Second // 1s, 2s
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(wait):
			}
		}

		text, err := doFetch(ctx, client, u, maxBodyBytes)
		if err == nil {
			return text, nil
		}
		lastErr = err

		if ctx.Err() != nil {
			return "", ctx.Err()
		}
	}
	return "", lastErr
}

// doFetch performs a single HTTP GET with a User-Agent header, validates the
// status code, caps the body to maxBodyBytes, and returns extracted plain text.
func doFetch(ctx context.Context, client *http.Client, u string, maxBodyBytes int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch: %w", err)
	}
	defer resp.Body.Close()

	// Treat 4xx/5xx as errors so we don't feed error pages to Gemini.
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %s", resp.Status)
	}

	// Cap body size to prevent OOM from unexpectedly large responses.
	limited := io.LimitReader(resp.Body, maxBodyBytes)
	body, err := io.ReadAll(limited)
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}

	return extractText(string(body)), nil
}

// extractText uses the golang.org/x/net/html tokenizer to extract clean plain
// text, skipping <script>, <style>, <head>, <noscript>, <iframe>, and <svg>
// subtrees.  Falls back to the legacy stripper on parse failure.
func extractText(htmlContent string) string {
	doc, err := html.Parse(strings.NewReader(htmlContent))
	if err != nil {
		return stripHTMLTagsLegacy(htmlContent)
	}

	var buf strings.Builder
	var traverse func(*html.Node)
	traverse = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "script", "style", "head", "noscript", "iframe", "svg":
				return // skip entire subtree
			}
		}
		if n.Type == html.TextNode {
			if text := strings.TrimSpace(n.Data); text != "" {
				buf.WriteString(text)
				buf.WriteByte('\n')
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			traverse(c)
		}
	}
	traverse(doc)

	return strings.TrimSpace(buf.String())
}

// stripHTMLTagsLegacy is the original naive stripper, kept as a fallback.
func stripHTMLTagsLegacy(input string) string {
	var result strings.Builder
	inTag := false
	inScript := false
	inStyle := false

	runes := []rune(input)
	i := 0
	for i < len(runes) {
		if !inTag {
			if runes[i] == '<' {
				lookahead := len(runes) - i
				if lookahead > 30 {
					lookahead = 30
				}
				rest := strings.ToLower(string(runes[i : i+lookahead]))

				if strings.HasPrefix(rest, "<script") {
					inScript = true
					inTag = true
				} else if strings.HasPrefix(rest, "<style") {
					inStyle = true
					inTag = true
				} else if strings.HasPrefix(rest, "</script") {
					inScript = false
					inTag = true
				} else if strings.HasPrefix(rest, "</style") {
					inStyle = false
					inTag = true
				} else {
					inTag = true
				}
				i++
				continue
			}
			if !inScript && !inStyle {
				result.WriteRune(runes[i])
			}
		} else {
			if runes[i] == '>' {
				inTag = false
			}
		}
		i++
	}
	return strings.TrimSpace(result.String())
}

// ─── Gemini summarisation ─────────────────────────────────────────────────────

const systemPrompt = `Anda adalah asisten eksekutif. Saya memberikan Anda teks hasil scraping dari berbagai situs web. Ekstrak hanya berita, pembaruan, atau artikel yang sebenarnya — abaikan menu navigasi, iklan, dan boilerplate HTML. Keluarkan ringkasan terstruktur dalam Markdown menggunakan Bahasa Indonesia. Gunakan ## untuk nama situs web, teks tebal untuk entitas kunci, dan poin-poin. Buat ringkas dan padat.`

// SummarizeStreamCmd starts a streaming Gemini request in a background goroutine.
// Chunks are sent to ch; the caller reads them one by one via WaitForChunk.
// It immediately returns SummaryStreamingMsg{} so the TUI knows streaming began.
func SummarizeStreamCmd(rawText, apiKey, modelName string, ch chan<- StreamChunkMsg) tea.Cmd {
	return func() tea.Msg {
		go func() {
			// Use an independent context so client creation time does not eat
			// into the content-generation budget.
			ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
			defer cancel()

			client, err := genai.NewClient(ctx, &genai.ClientConfig{
				APIKey:  apiKey,
				Backend: genai.BackendGeminiAPI,
			})
			if err != nil {
				ch <- StreamChunkMsg{Err: fmt.Errorf("genai client: %w", err), Done: true}
				return
			}

			cfg := &genai.GenerateContentConfig{
				SystemInstruction: genai.NewContentFromText(systemPrompt, "user"),
			}
			contents := genai.Text(rawText)

			for result, err := range client.Models.GenerateContentStream(ctx, modelName, contents, cfg) {
				if err != nil {
					ch <- StreamChunkMsg{Err: fmt.Errorf("gemini stream: %w", err), Done: true}
					return
				}
				if text := result.Text(); text != "" {
					ch <- StreamChunkMsg{Chunk: text}
				}
			}
			ch <- StreamChunkMsg{Done: true}
		}()

		return SummaryStreamingMsg{}
	}
}
