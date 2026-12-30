package cve

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
)

const (
	// failedClassificationProduct is the product marker for entries whose
	// classification could not be validated; it makes the error visible
	// on the page under General.
	failedClassificationProduct = "failed_classification"

	llmRequestTimeout = 120 * time.Second
)

// llmClassification is the strict-JSON answer the model must produce.
type llmClassification struct {
	Vendor  string `json:"vendor"`
	Product string `json:"product"`
	New     bool   `json:"new"`
}

// validationError marks an answer that was received but could not be
// validated (malformed JSON, or a self-reported known classification that
// contradicts the anchor list). It is distinct from a hard LLM failure
// (network error, timeout, HTTP 5xx), where no answer was received at all
// and the entry must stay unrecorded.
type validationError struct {
	msg string
}

func (e *validationError) Error() string { return e.msg }

var htmlTagPattern = regexp.MustCompile(`<[^>]*>`)

// stripHTMLTags reduces advisory HTML to plain text — fewer tokens and
// less noise for the LLM prompt.
func stripHTMLTags(s string) string {
	s = htmlTagPattern.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "\u00a0", " ") // &nbsp;
	return strings.Join(strings.Fields(s), " ")
}

// classifyEntry classifies one new feed entry with one LLM call per
// attempt.
//
// On a hard LLM failure (network error, timeout, HTTP 5xx) it returns an
// error: the caller must leave the entry unrecorded so the next cycle
// retries it. On validation failure — which also covers a malformed JSON
// answer — the entry is retried once with the add_reclassification sentence
// appended. If it fails again, the returned classification is the
// failed_classification marker under General. A new=true answer skips
// validation and goes to the unknown treatment.
//
// Classification is an internal detail of the package; nothing outside
// pkg/cve consumes a classification result.
func (r *Reconciler) classifyEntry(ctx context.Context, entry FeedEntry) (llmClassification, error) {
	res, err := r.askLLM(ctx, r.buildPrompt(entry, ""))
	if err != nil {
		return llmClassification{}, err
	}
	if verr := validateClassification(res, r.feedConfig); verr != nil {
		r.logger.Warnw("LLM classification failed validation, retrying once",
			"id", entry.Id, "error", verr.Error())

		res2, err2 := r.askLLM(ctx, r.buildPrompt(entry, r.feedConfig.Prompts.AddReclassification))
		if err2 != nil {
			// Hard failure on the retry: no answer received, entry stays
			// unrecorded and the next cycle retries it.
			return llmClassification{}, err2
		}
		if verr2 := validateClassification(res2, r.feedConfig); verr2 != nil {
			r.logger.Errorw("LLM classification failed validation twice, marking entry as failed_classification",
				"id", entry.Id, "first", verr.Error(), "second", verr2.Error())
			return llmClassification{Vendor: GeneralVendor, Product: failedClassificationProduct}, nil
		}
		return res2, nil
	}
	return res, nil
}

// validateClassification checks the model's self-reported classification
// against the known vendor list. A new=true answer skips validation: the
// model knowingly introduced a vendor/product outside the anchor list.
// Otherwise the vendor must be a canonical key (including General) and,
// only if the vendor declares a products list, the product must be listed
// in the vendor's products/excludedProducts — unless product equals the
// vendor key, which is the vendor-level answer for advisories with no
// real subcategory. Validation checks canonical keys only; an alias
// returned with new=false fails validation.
func validateClassification(res llmClassification, cfg FeedConfig) error {
	if res.New {
		return nil
	}
	if res.Vendor == GeneralVendor {
		return nil
	}
	v, ok := cfg.Vendor[res.Vendor]
	if !ok {
		return &validationError{msg: fmt.Sprintf("vendor %q is not a canonical vendor key (aliases are not accepted)", res.Vendor)}
	}
	// vendor=product means "no real subcategory — vendor-level advisory";
	// it is accepted even when the vendor declares a products list.
	if res.Product == res.Vendor {
		return nil
	}
	if declaresProductList(v) &&
		!slices.Contains(v.Products, res.Product) &&
		!slices.Contains(v.ExcludedProducts, res.Product) {
		return &validationError{msg: fmt.Sprintf("product %q is not listed under vendor %q", res.Product, res.Vendor)}
	}
	return nil
}

// buildPrompt assembles the classification prompt in code: the
// prompts.classification text from the configuration, plus the vendor
// configuration verbatim (a prompt anchor so classification stays stable
// across calls), plus the entry's title and its summary with HTML tags
// stripped. The retryNote (prompts.add_reclassification) is appended for
// the single retry.
func (r *Reconciler) buildPrompt(entry FeedEntry, retryNote string) string {
	vendorAnchor, err := yaml.Marshal(r.feedConfig.Vendor)
	if err != nil {
		// Marshalling strings/slices/bools cannot fail; fall back anyway.
		vendorAnchor = []byte(fmt.Sprintf("%v", r.feedConfig.Vendor))
	}
	var sb strings.Builder
	sb.WriteString(r.feedConfig.Prompts.Classification)
	sb.WriteString("\n\nKnown vendors (canonical keys with aliases, products, excluded products, and instructions):\n")
	sb.Write(vendorAnchor)
	sb.WriteString("\n\nAdvisory to classify:\nTitle: ")
	sb.WriteString(entry.Title)
	sb.WriteString("\nText: ")
	sb.WriteString(stripHTMLTags(entry.Summary))
	if retryNote != "" {
		sb.WriteString("\n\n")
		sb.WriteString(retryNote)
	}
	return sb.String()
}

// askLLM performs one call against the OpenAI-compatible
// chat-completions API and parses the model's answer. Transport errors,
// timeouts, and non-2xx responses are returned as hard errors; a malformed
// JSON answer is a validation error.
func (r *Reconciler) askLLM(ctx context.Context, prompt string) (llmClassification, error) {
	body, err := json.Marshal(map[string]any{
		"model":       r.llmModel,
		"temperature": 0,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
	})
	if err != nil {
		return llmClassification{}, fmt.Errorf("marshalling llm request: %w", err)
	}

	url := strings.TrimRight(r.llmBaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return llmClassification{}, fmt.Errorf("building llm request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if r.llmApiKey != "" {
		req.Header.Set("Authorization", "Bearer "+r.llmApiKey)
	}

	client := &http.Client{Timeout: llmRequestTimeout}
	res, err := client.Do(req)
	if err != nil {
		return llmClassification{}, fmt.Errorf("calling llm: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return llmClassification{}, fmt.Errorf("llm endpoint returned %s", res.Status)
	}

	data, err := io.ReadAll(res.Body)
	if err != nil {
		return llmClassification{}, fmt.Errorf("reading llm response: %w", err)
	}
	var apiResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &apiResp); err != nil {
		return llmClassification{}, fmt.Errorf("decoding llm response: %w", err)
	}
	if len(apiResp.Choices) == 0 {
		return llmClassification{}, fmt.Errorf("llm response contains no choices")
	}

	content := extractJSONAnswer(apiResp.Choices[0].Message.Content)
	var classification llmClassification
	if err := json.Unmarshal([]byte(content), &classification); err != nil {
		return llmClassification{}, &validationError{msg: fmt.Sprintf("llm answer is not valid JSON: %v", err)}
	}
	return classification, nil
}

// extractJSONAnswer cuts the JSON object out of the model's answer,
// tolerating code fences and surrounding prose.
func extractJSONAnswer(content string) string {
	content = strings.TrimSpace(content)
	content = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(content, "```json"), "```"))
	content = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(content, "```"), "```"))
	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")
	if start >= 0 && end > start {
		return content[start : end+1]
	}
	return content
}
