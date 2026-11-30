package ai

import (
	"context"
	"encoding/json"
	"strings"
)

// keywordPrompt 要求短词而不是句子：各平台搜索按名称匹配，整句几乎必然 0 召回。
const keywordPrompt = `You turn a listener's description of music into search terms for a Chinese music platform.

Rules:
- Answer with 2 to 4 short terms, each 2-10 characters or 1-4 words.
- Cover different angles: genre, era, language, use or mood, and a representative artist.
- Keep names the listener already used, in their own language.
- Never output a track ID, a URL, or a full sentence.

Answer with a JSON array of strings only, for example ["City Pop", "rainy night"].`

// Keywords turns a description such as "适合下雨天听的 City Pop" into the few
// short terms the sources can match. A model failure is returned, not hidden:
// the caller decides whether to fall back to the whole sentence.
func Keywords(ctx context.Context, c *Client, query string) ([]string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	text, err := c.Complete(ctx, []Message{
		{Role: "system", Content: keywordPrompt},
		{Role: "user", Content: query},
	})
	if err != nil {
		return nil, err
	}
	terms := parseKeywords(text)
	if len(terms) == 0 {
		// 模型给了不可解析的内容时退回整句，至少让调用方还能搜一次。
		return []string{query}, nil
	}
	return terms, nil
}

// parseKeywords keeps the usable terms of a model answer: at most four, each
// short and unique. 围栏和解释性文字一并忽略。
func parseKeywords(text string) []string {
	text = strings.TrimSpace(text)
	if i, j := strings.Index(text, "["), strings.LastIndex(text, "]"); i >= 0 && j > i {
		text = text[i : j+1]
	}
	var raw []string
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return nil
	}
	var terms []string
	seen := map[string]bool{}
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" || len([]rune(s)) > 20 || seen[s] {
			continue
		}
		seen[s] = true
		terms = append(terms, s)
		if len(terms) == 4 {
			break
		}
	}
	return terms
}
