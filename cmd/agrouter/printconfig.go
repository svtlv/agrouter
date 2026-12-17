package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"

	"github.com/svtlv/agrouter/pkg/args"
	"github.com/svtlv/agrouter/pkg/classifier"
	"github.com/svtlv/agrouter/pkg/config"
)

// printConfigJSON is the --print-config output: the merged config without the classifier url and key.
type printConfigJSON struct {
	ClassifierProvider string                `json:"classifier_provider"`
	Timeout            string                `json:"timeout"`
	RoutingPolicy      string                `json:"routing_policy"`
	ComplexityPolicy   string                `json:"complexity_policy"`
	LogDir             string                `json:"log_dir"`
	Classifier         printClassifierJSON   `json:"classifier"`
	APIKeySet          bool                  `json:"api_key_set"`
	CLIs               []printCLIJSON        `json:"clis"`
	ConfigFiles        []printConfigFileJSON `json:"config_files"`
}

// printClassifierJSON holds the non-secret keys of the selected classifier section. LongContext is
// present only where the provider has the mode.
type printClassifierJSON struct {
	Model         string  `json:"model"`
	RequestTokens int     `json:"request_tokens"`
	BytesPerToken float64 `json:"bytes_per_token"`
	LongContext   *bool   `json:"long_context,omitempty"`
}

// printCLIJSON is one configured CLI; a disabled one has no models.
type printCLIJSON struct {
	Name    string           `json:"name"`
	Enabled bool             `json:"enabled"`
	Models  []printModelJSON `json:"models"`
}

type printModelJSON struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
	Efforts []string `json:"efforts"`
}

// printConfigFileJSON is one config file layer and whether the file exists.
type printConfigFileJSON struct {
	Layer string `json:"layer"`
	Path  string `json:"path"`
	Found bool   `json:"found"`
}

// printConfig prints the merged config as one JSON object and returns the exit code. It is read-only:
// it installs no file, sends no classifier request and runs no probe.
func (a *app) printConfig(req *args.Request) int {
	cfg, global, local, err := a.loadConfig(false)
	if err != nil {
		return a.fail(err)
	}
	key, _ := config.ResolveAPIKey(req.APIKey.Value, req.APIKey.Set, a.getenv(config.EnvAPIKey), cfg.Classifier)
	out := buildPrintConfig(cfg, key != "", []printConfigFileJSON{
		{Layer: config.LayerGlobal, Path: global, Found: fileExists(global)},
		{Layer: config.LayerLocal, Path: local, Found: fileExists(local)},
	})
	enc := json.NewEncoder(a.stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err = enc.Encode(out); err != nil {
		return a.fail(err)
	}
	return exitOK
}

// buildPrintConfig maps the loaded config to the output. It reads neither the classifier url nor the key.
func buildPrintConfig(cfg *config.Config, keySet bool, files []printConfigFileJSON) printConfigJSON {
	c := cfg.Classifier
	cl := printClassifierJSON{Model: c.Model, RequestTokens: c.RequestTokens, BytesPerToken: c.BytesPerToken}
	if classifier.SupportsLongContext(c.Provider) {
		cl.LongContext = &c.LongContext
	}
	clis := make([]printCLIJSON, 0, len(cfg.CLIs)+len(cfg.DisabledCLIs))
	for _, cli := range cfg.CLIs {
		item := printCLIJSON{Name: cli.Name, Enabled: true, Models: []printModelJSON{}}
		for _, m := range cfg.Models {
			if m.CLI == cli.Name {
				item.Models = append(item.Models, printModelJSON{Name: m.Name,
					Aliases: nonNil(m.Aliases), Efforts: nonNil(m.Efforts)})
			}
		}
		clis = append(clis, item)
	}
	for _, name := range cfg.DisabledCLIs {
		clis = append(clis, printCLIJSON{Name: name, Models: []printModelJSON{}})
	}
	return printConfigJSON{
		ClassifierProvider: cfg.Agrouter.ClassifierProvider,
		Timeout:            cfg.Agrouter.Timeout.String(),
		RoutingPolicy:      cfg.Agrouter.RoutingPolicy,
		ComplexityPolicy:   cfg.Agrouter.ComplexityPolicy,
		LogDir:             cfg.Agrouter.LogDir,
		Classifier:         cl,
		APIKeySet:          keySet,
		CLIs:               clis,
		ConfigFiles:        files,
	}
}

// nonNil returns s, or an empty slice for nil, so the JSON shows [] and not null.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// fileExists reports whether path names an existing file. Any stat error other than a missing file
// counts as found, because the file is there but unreadable; Load reports that as a config error first.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}
