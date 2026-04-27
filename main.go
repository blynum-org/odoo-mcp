// odoo-mcp is a read-only MCP server that exposes typed tools over a
// remote Odoo instance via JSON-RPC. It is intentionally narrow:
// no generic execute_kw, no write/create/unlink, no Odoo authentication
// flows beyond a single API key.
//
// Configuration comes from environment variables. To run multiple
// connections (e.g. staging vs prod), register the binary multiple
// times with different env blocks.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/mark3labs/mcp-go/server"
)

const Version = "0.1.0"

type Config struct {
	URL    string
	DB     string
	Login  string
	APIKey string
}

func loadConfigFromEnv() (*Config, error) {
	c := &Config{
		URL:    strings.TrimRight(os.Getenv("ODOO_URL"), "/"),
		DB:     os.Getenv("ODOO_DB"),
		Login:  os.Getenv("ODOO_LOGIN"),
		APIKey: os.Getenv("ODOO_API_KEY"),
	}
	var missing []string
	if c.URL == "" {
		missing = append(missing, "ODOO_URL")
	}
	if c.DB == "" {
		missing = append(missing, "ODOO_DB")
	}
	if c.Login == "" {
		missing = append(missing, "ODOO_LOGIN")
	}
	if c.APIKey == "" {
		missing = append(missing, "ODOO_API_KEY")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing env vars: %s", strings.Join(missing, ", "))
	}
	return c, nil
}

func main() {
	versionFlag := flag.Bool("version", false, "Print version and exit")
	flag.Parse()
	if *versionFlag {
		fmt.Println("odoo-mcp", Version)
		return
	}

	cfg, err := loadConfigFromEnv()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	client := NewClient(cfg.URL, cfg.DB, cfg.Login, cfg.APIKey)

	s := server.NewMCPServer(
		"odoo-mcp",
		Version,
		server.WithToolCapabilities(false),
	)
	RegisterTools(s, client)

	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
