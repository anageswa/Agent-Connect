package llm

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Config chooses a provider and model for each role. It comes from AI_CONFIG,
// either a path to a JSON file or the JSON itself. Keys never go in it: a
// provider names the environment variable or file that holds its key.
//
//	{
//	  "providers": {
//	    "myvllm": {"type": "openai", "base_url": "http://10.0.0.7:8000/v1"}
//	  },
//	  "classifier": {"provider": "openrouter", "model": "google/gemini-2.5-flash",
//	                 "price": {"in": 0.30, "out": 2.50, "cache_read": 0.075}},
//	  "analysis":   {"provider": "anthropic", "model": "claude-sonnet-5-5"},
//	  "vision":     {"provider": "anthropic", "model": "claude-haiku-5-5"}
//	}
//
// A role that isn't listed keeps its default. Claude models have built-in
// prices; any other model needs a "price" (US$ per million tokens, 0 for a
// self-hosted model) so budgets and cost reports stay true.
type Config struct {
	Providers  map[string]ProviderConfig `json:"providers"`
	Classifier *RoleConfig               `json:"classifier"`
	Analysis   *RoleConfig               `json:"analysis"`
	Vision     *RoleConfig               `json:"vision"`
}

type ProviderConfig struct {
	Type    string            `json:"type"`     // "anthropic" or "openai" (any OpenAI-compatible server)
	BaseURL string            `json:"base_url"` // required for "openai" unless built in
	KeyEnv  string            `json:"key_env"`  // environment variable holding the API key
	KeyFile string            `json:"key_file"` // or a file holding it (mode 600)
	Headers map[string]string `json:"headers"`  // extra request headers, if the server needs them
}

type RoleConfig struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Price    *Price `json:"price"`
}

// Built-in providers: usable by name without declaring them.
var builtinProviders = map[string]ProviderConfig{
	"anthropic":  {Type: "anthropic", KeyEnv: "ANTHROPIC_API_KEY"},
	"openai":     {Type: "openai", BaseURL: "https://api.openai.com/v1", KeyEnv: "OPENAI_API_KEY"},
	"openrouter": {Type: "openai", BaseURL: "https://openrouter.ai/api/v1", KeyEnv: "OPENROUTER_API_KEY"},
	"gemini":     {Type: "openai", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", KeyEnv: "GEMINI_API_KEY"},
	"deepseek":   {Type: "openai", BaseURL: "https://api.deepseek.com/v1", KeyEnv: "DEEPSEEK_API_KEY"},
	"ollama":     {Type: "openai", BaseURL: "http://127.0.0.1:11434/v1"},
}

// Built-in prices, US$ per million tokens. Cache writes (5-minute) are 1.25x
// input on Claude. Haiku 5.5's cache-read price is assumed at 10% of input.
var builtinPrices = map[string]Price{
	"claude-opus-5-5":   {In: 4, Out: 20, CacheRead: 0.20, CacheWrite: 5},
	"claude-sonnet-5-5": {In: 2, Out: 10, CacheRead: 0.10, CacheWrite: 2.5},
	"claude-haiku-5-5":  {In: 0.10, Out: 0.50, CacheRead: 0.01, CacheWrite: 0.125},
	"claude-fable-5-2":  {In: 8, Out: 40, CacheRead: 0.20, CacheWrite: 10},
}

// Defaults are what the app uses with no AI_CONFIG: Claude for every role.
var Defaults = map[Role]RoleConfig{
	Classifier: {Provider: "anthropic", Model: "claude-haiku-5-5"},
	Analysis:   {Provider: "anthropic", Model: "claude-opus-5-5"},
	Vision:     {Provider: "anthropic", Model: "claude-opus-5-5"},
}

// Set is the resolved model for each role.
type Set struct {
	Classifier, Analysis, Vision Model
}

func (s *Set) For(r Role) Model {
	switch r {
	case Analysis:
		return s.Analysis
	case Vision:
		return s.Vision
	}
	return s.Classifier
}

// Describe lists the roles for a startup log line.
func (s *Set) Describe() []any {
	return []any{"classifier", s.Classifier.Label(), "analysis", s.Analysis.Label(), "vision", s.Vision.Label()}
}

// ParseConfig reads AI_CONFIG: a JSON object, or a path to a JSON file.
func ParseConfig(spec string) (Config, error) {
	var c Config
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return c, nil
	}
	data := []byte(spec)
	if !strings.HasPrefix(spec, "{") {
		b, err := os.ReadFile(expandHome(spec))
		if err != nil {
			return c, fmt.Errorf("AI_CONFIG: %w", err)
		}
		data = b
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("AI_CONFIG: %w", err)
	}
	return c, nil
}

// Resolve builds the model for every role. base gives each role's default
// (Defaults, possibly changed by command-line flags); cfg overrides it. It
// returns nil and the reason when a role has no usable provider (most often a
// missing API key), so the app runs in rules-only mode. A config mistake (an
// unknown provider, a model without a price) is an error.
func Resolve(cfg Config, base map[Role]RoleConfig, getenv func(string) string) (*Set, string, error) {
	providers := map[string]ProviderConfig{}
	for k, v := range builtinProviders {
		providers[k] = v
	}
	for k, v := range cfg.Providers {
		if b, ok := builtinProviders[k]; ok { // a partial override keeps the built-in's other fields
			if v.Type == "" {
				v.Type = b.Type
			}
			if v.BaseURL == "" {
				v.BaseURL = b.BaseURL
			}
			if v.KeyEnv == "" && v.KeyFile == "" {
				v.KeyEnv = b.KeyEnv
			}
		}
		providers[k] = v
	}
	roles := map[Role]RoleConfig{}
	for r, v := range base {
		roles[r] = v
	}
	for r, v := range map[Role]*RoleConfig{Classifier: cfg.Classifier, Analysis: cfg.Analysis, Vision: cfg.Vision} {
		if v != nil {
			if v.Provider == "" {
				v.Provider = roles[r].Provider
			}
			roles[r] = *v
		}
	}

	built := map[string]Provider{}
	var missing []string
	out := map[Role]Model{}
	for _, r := range Roles {
		rc := roles[r]
		if rc.Model == "" {
			return nil, "", fmt.Errorf("AI_CONFIG: %s has no model", r)
		}
		pc, ok := providers[rc.Provider]
		if !ok {
			return nil, "", fmt.Errorf("AI_CONFIG: %s uses unknown provider %q (declare it under \"providers\")", r, rc.Provider)
		}
		price, ok := builtinPrices[rc.Model]
		if rc.Price != nil {
			price, ok = *rc.Price, true
		}
		if !ok {
			return nil, "", fmt.Errorf("AI_CONFIG: %s model %q needs a \"price\" (US$ per million tokens; 0 for a self-hosted model)", r, rc.Model)
		}
		if price.CacheWrite == 0 && pc.Type == "openai" {
			price.CacheWrite = price.In // OpenAI-style caches don't charge extra to write
		}
		p, ok := built[rc.Provider]
		if !ok {
			key, need := providerKey(pc, getenv)
			if need && key == "" {
				where := pc.KeyEnv
				if pc.KeyFile != "" {
					where = pc.KeyFile
				}
				missing = append(missing, fmt.Sprintf("%s (%s: no key in %s)", r, rc.Provider, where))
				continue
			}
			switch pc.Type {
			case "anthropic":
				p = NewAnthropic(rc.Provider, key, pc.BaseURL)
			case "openai":
				if _, err := url.ParseRequestURI(pc.BaseURL); err != nil || pc.BaseURL == "" {
					return nil, "", fmt.Errorf("AI_CONFIG: provider %q needs a base_url", rc.Provider)
				}
				p = NewOpenAI(rc.Provider, pc.BaseURL, key, pc.Headers)
			default:
				return nil, "", fmt.Errorf("AI_CONFIG: provider %q has unknown type %q (use \"anthropic\" or \"openai\")", rc.Provider, pc.Type)
			}
			built[rc.Provider] = p
		}
		out[r] = Model{Provider: p, ID: rc.Model, Price: price}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, "AI off: " + strings.Join(missing, "; "), nil
	}
	return &Set{Classifier: out[Classifier], Analysis: out[Analysis], Vision: out[Vision]}, "", nil
}

// providerKey reads a provider's key. need is false for a provider that
// declares no key at all (a self-hosted server).
func providerKey(pc ProviderConfig, getenv func(string) string) (key string, need bool) {
	if pc.KeyFile != "" {
		b, err := os.ReadFile(expandHome(pc.KeyFile))
		if err != nil {
			return "", true
		}
		return strings.TrimSpace(string(b)), true
	}
	if pc.KeyEnv != "" {
		return strings.TrimSpace(getenv(pc.KeyEnv)), true
	}
	return "", false
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}
