package config

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
)

//go:embed config.json
var embedded []byte

type Profile struct {
	ContextTokens *int `json:"context_tokens"`
	ContextTurns  *int `json:"context_turns"`
	MaxSteps      *int `json:"max_steps"`
	CallsPerStep  *int `json:"calls_per_step"`
}

type Config struct {
	Profiles      map[string]Profile `json:"profiles"`
	Model         string             `json:"model"`
	Workspace     string             `json:"workspace"`
	Stream        bool               `json:"stream"`
	Write         bool               `json:"write"`
	ContextTurns  int                `json:"context_turns"`
	ContextTokens int                `json:"context_tokens"`
	MaxSteps      int                `json:"max_steps"`
	Runner        Runner             `json:"runner"`
	Tools         Tools              `json:"tools"`
	Improve       Improve            `json:"improve"`
	UI            UI                 `json:"ui"`
}

type Runner struct {
	QwenModel             string `json:"qwen_model"`
	Endpoint              string `json:"endpoint"`
	TimeoutSeconds        int    `json:"timeout_seconds"`
	ResponseBytes         int    `json:"response_bytes"`
	QwenContext           int    `json:"qwen_context"`
	FallbackContext       int    `json:"fallback_context"`
	OutputTokens          int    `json:"output_tokens"`
	LargeContextThreshold int    `json:"large_context_threshold"`
	LargeOutputTokens     int    `json:"large_output_tokens"`
	ReserveTokens         int    `json:"reserve_tokens"`
	PromptMargin          int    `json:"prompt_margin"`
}

type Tools struct {
	CallsPerStep     int `json:"calls_per_step"`
	ReadBytes        int `json:"read_bytes"`
	DirectoryEntries int `json:"directory_entries"`
	MaxFileBytes     int `json:"max_file_bytes"`
}

type Improve struct {
	TimeoutSeconds int `json:"timeout_seconds"`
	SandboxSeconds int `json:"sandbox_seconds"`
	TestSeconds    int `json:"test_seconds"`
	LogBytes       int `json:"log_bytes"`
	SearchBytes    int `json:"search_bytes"`
	ErrorChars     int `json:"error_chars"`
	ResultChars    int `json:"result_chars"`
}

type UI struct {
	InputBytes    int `json:"input_bytes"`
	TitleChars    int `json:"title_chars"`
	PreviewRows   int `json:"preview_rows"`
	RefreshMS     int `json:"refresh_ms"`
	MarkdownWidth int `json:"markdown_width"`
}

var defaults Config
var defaultErr = decode(embedded, &defaults)

// Loaded once by the CLI before starting the application.
var current = defaults

func RunnerSettings() Runner   { return current.Runner }
func ToolSettings() Tools      { return current.Tools }
func ImproveSettings() Improve { return current.Improve }
func UISettings() UI           { return current.UI }

func decode(data []byte, c *Config) error {
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return errors.New("serve un oggetto JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(c); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("dati dopo la configurazione JSON")
	}
	return nil
}

func Load(args []string) (Config, error) {
	c, err := parse(args, os.Stderr)
	if err == nil {
		current = c
	}
	return c, err
}

func parse(args []string, out io.Writer) (Config, error) {
	c := defaults
	if defaultErr != nil {
		return c, fmt.Errorf("config.json: %w", defaultErr)
	}
	flags := flag.NewFlagSet("harness", flag.ContinueOnError)
	flags.SetOutput(out)
	path := flags.String("config", "", "File JSON di configurazione")
	flags.StringVar(&c.Model, "model", c.Model, "Modello Docker Model Runner")
	flags.StringVar(&c.Workspace, "workspace", c.Workspace, "Cartella del progetto")
	flags.IntVar(&c.ContextTurns, "context-turns", c.ContextTurns, "Turni precedenti (0 = tutti)")
	flags.BoolVar(&c.Stream, "stream", c.Stream, "Mostra la risposta durante la generazione")
	flags.IntVar(&c.ContextTokens, "context-tokens", c.ContextTokens, "Finestra in token (-1 = automatica, 0 = senza budget)")
	flags.IntVar(&c.MaxSteps, "max-steps", c.MaxSteps, "Iterazioni per chat e /improve (0 = senza limite)")
	flags.BoolVar(&c.Write, "write", c.Write, "Abilita modifiche dirette nel workspace")
	if err := flags.Parse(args); err != nil {
		return c, err
	}
	if flags.NArg() != 0 {
		return c, fmt.Errorf("argomento inatteso: %s", flags.Arg(0))
	}
	overrides := map[string]string{}
	flags.Visit(func(f *flag.Flag) { overrides[f.Name] = f.Value.String() })
	if *path != "" {
		data, err := os.ReadFile(*path)
		if err != nil {
			return c, err
		}
		c = defaults
		if err := decode(data, &c); err != nil {
			return c, fmt.Errorf("%s: %w", *path, err)
		}
	}
	if model, ok := overrides["model"]; ok {
		c.Model = model
	}
	for name, profile := range c.Profiles {
		if strings.TrimSpace(name) == "" {
			return c, errors.New("modello del profilo vuoto")
		}
		check := c
		profile.apply(&check)
		if err := check.Normalize(); err != nil {
			return c, fmt.Errorf("profilo %q: %w", name, err)
		}
	}
	profile, ok := c.Profiles[c.Model]
	if !ok {
		profile = c.Profiles[strings.TrimPrefix(c.Model, "docker.io/")]
	}
	profile.apply(&c)
	for k, v := range overrides {
		if err := flags.Set(k, v); err != nil {
			return c, err
		}
	}
	err := c.Normalize()
	return c, err
}

func (c *Config) Normalize() error {
	if strings.TrimSpace(c.Model) == "" || strings.TrimSpace(c.Workspace) == "" {
		return errors.New("model e workspace sono obbligatori")
	}
	r, t, i, u := c.Runner, c.Tools, c.Improve, c.UI
	endpoint, err := url.Parse(c.Runner.Endpoint)
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || !net.ParseIP(endpoint.Hostname()).IsLoopback() || endpoint.User != nil || endpoint.Fragment != "" {
		return errors.New("runner.endpoint richiede un URL HTTP(S) con IP di loopback")
	}
	if r.QwenModel == "" || r.ReserveTokens > 1<<30 || r.TimeoutSeconds < 1 || r.TimeoutSeconds > 86400 ||
		r.ResponseBytes < 1 ||
		r.ResponseBytes > 1<<30 ||
		r.QwenContext < 1024 || r.FallbackContext < 1024 ||
		r.ReserveTokens < 1 || r.PromptMargin < 0 || r.PromptMargin > 1<<30 ||
		r.OutputTokens < r.ReserveTokens || r.LargeOutputTokens < r.ReserveTokens ||
		r.LargeContextThreshold < 1 {
		return errors.New("parametri runner non validi")
	}
	if t.CallsPerStep < 1 ||
		t.ReadBytes < 4 || t.ReadBytes > 1<<30 ||
		t.MaxFileBytes < 1 || t.MaxFileBytes > 1<<30 ||
		t.DirectoryEntries < 1 || t.DirectoryEntries > 1000000 {
		return errors.New("limiti tools non validi")
	}
	if i.TimeoutSeconds < 1 || i.TimeoutSeconds > 86400 ||
		i.SandboxSeconds < 1 || i.SandboxSeconds > 86400 ||
		i.TestSeconds < 1 || i.TestSeconds > 86400 ||
		i.LogBytes < 1 || i.SearchBytes < 1 || i.ErrorChars < 1 || i.ResultChars < 1 {
		return errors.New("parametri improve non validi")
	}
	if u.InputBytes < 1 || u.InputBytes > 1<<30 ||
		u.TitleChars < 1 || u.PreviewRows < 1 ||
		u.RefreshMS < 1 || u.RefreshMS > 60000 || u.MarkdownWidth < 20 {
		return errors.New("parametri ui non validi")
	}

	if c.MaxSteps < 0 {
		return errors.New("-max-steps deve essere >= 0")
	}
	if c.ContextTokens == -1 {
		c.ContextTokens = c.Runner.FallbackContext
		if strings.TrimPrefix(c.Model, "docker.io/") == r.QwenModel {
			c.ContextTokens = c.Runner.QwenContext
		}
	}
	if c.ContextTokens != 0 && c.ContextTokens < 1024 {
		return errors.New("-context-tokens deve essere -1, 0 o almeno 1024")
	}
	if c.ContextTurns < 0 {
		return errors.New("-context-turns deve essere >= 0")
	}
	return nil
}

func (p Profile) apply(c *Config) {
	if p.ContextTokens != nil {
		c.ContextTokens = *p.ContextTokens
	}
	if p.ContextTurns != nil {
		c.ContextTurns = *p.ContextTurns
	}
	if p.MaxSteps != nil {
		c.MaxSteps = *p.MaxSteps
	}
	if p.CallsPerStep != nil {
		c.Tools.CallsPerStep = *p.CallsPerStep
	}
}
