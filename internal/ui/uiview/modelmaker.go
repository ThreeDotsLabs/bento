package uiview

import (
	"strings"
	"unicode"
)

var modelWords = []struct{ word, maker string }{
	{"nemotron", "nvidia"},
	{"claude", "claude"}, {"opus", "claude"}, {"sonnet", "claude"}, {"haiku", "claude"}, {"fable", "claude"},
	{"gpt", "openai"}, {"chatgpt", "openai"}, {"codex", "openai"}, {"o1", "openai"}, {"o3", "openai"}, {"o4", "openai"},
	{"gemini", "gemini"},
	{"gemma", "gemma"},
	{"mistral", "mistral"}, {"mixtral", "mistral"}, {"codestral", "mistral"}, {"devstral", "mistral"},
	{"magistral", "mistral"}, {"ministral", "mistral"}, {"pixtral", "mistral"}, {"voxtral", "mistral"},
	{"deepseek", "deepseek"},
	{"qwen", "qwen"}, {"qwq", "qwen"},
	{"grok", "grok"},
	{"kimi", "kimi"},
	{"glm", "zai"}, {"chatglm", "zai"},
	{"minimax", "minimax"},
	{"llama", "meta"}, {"codellama", "meta"},
	{"command", "cohere"}, {"aya", "cohere"},
	{"sonar", "perplexity"},
	{"phi", "microsoft"},
	{"nova", "nova"},
	{"hunyuan", "hunyuan"},
	{"granite", "ibm"},
}

var makerProviders = map[string]string{
	"anthropic": "claude", "openai": "openai", "mistral": "mistral", "mistralai": "mistral",
	"deepseek": "deepseek", "xai": "grok", "moonshotai": "kimi", "moonshot": "kimi", "zai": "zai",
	"zhipuai": "zai", "minimax": "minimax", "cohere": "cohere", "perplexity": "perplexity",
}

func ModelMaker(model string) string {
	words := strings.FieldsFunc(strings.ToLower(model), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	has := make(map[string]bool, len(words))
	for _, w := range words {
		has[w], has[strings.TrimRightFunc(w, unicode.IsDigit)] = true, true
	}
	for _, m := range modelWords {
		if has[m.word] {
			return m.maker
		}
	}
	for _, w := range words {
		if maker, ok := makerProviders[w]; ok {
			return maker
		}
	}
	return ""
}

func ModelMakers() []string {
	seen := map[string]bool{}
	var out []string
	add := func(m string) {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	for _, m := range modelWords {
		add(m.maker)
	}
	for _, m := range makerProviders {
		add(m)
	}
	return out
}
