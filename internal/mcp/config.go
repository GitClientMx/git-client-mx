package mcp

import (
	"encoding/json"
	"fmt"
)

// Name is de naam van het endpoint in de configuratie van een client.
const Name = "git-client-mx"

// mcpRemote: Claude Desktop start een server op deze computer als programma (stdio); mcp-remote
// zet dat om naar HTTP. Een vaste versie, zodat npx niet bij elke start de nieuwste van npm haalt.
const mcpRemote = "mcp-remote@0.14.3"

// De clients waarvoor de app een configuratie maakt.
const (
	ClientClaudeCode    = "claudeCode"
	ClientClaudeDesktop = "claudeDesktop"
	ClientVibe          = "vibe"
	ClientGemini        = "gemini"
	ClientCodex         = "codex"
)

// ConfigText is de configuratie van een client voor het endpoint op url, om te kopiëren: een
// commando voor Claude Code, Mistral Vibe of Gemini CLI, een stuk TOML voor ~/.codex/config.toml, of het stuk JSON voor
// claude_desktop_config.json.
func ConfigText(client, url, token string) (string, error) {
	switch client {
	case ClientClaudeCode:
		// Voor de gebruiker, niet per project: het endpoint toont wat er in de app open is, in
		// welke map Claude Code ook draait.
		return fmt.Sprintf(`claude mcp add --scope user --transport http %s %s --header "Authorization: Bearer %s"`, Name, url, token), nil
	case ClientVibe:
		// Ook voor de gebruiker (vibe mcp add schrijft in ~/.vibe/config.toml); een kop is daar NAAM=waarde.
		return fmt.Sprintf(`vibe mcp add %s --url %s --transport streamable-http --header "Authorization=Bearer %s"`, Name, url, token), nil
	case ClientGemini:
		// -s user: in ~/.gemini/settings.json, zodat het voor elke repository geldt (de standaard is het project).
		return fmt.Sprintf(`gemini mcp add -s user --transport http --header "Authorization: Bearer %s" %s %s`, token, Name, url), nil
	case ClientCodex:
		// codex mcp add kent geen vaste kop; in config.toml wel (http_headers).
		return fmt.Sprintf("[mcp_servers.%s]\nurl = %q\nhttp_headers = { \"Authorization\" = \"Bearer %s\" }\n", Name, url, token), nil
	case ClientClaudeDesktop:
		// De kop via een variabele: Claude Desktop op Windows geeft argumenten met een spatie niet
		// heel door, zoals de handleiding van mcp-remote zegt.
		config := map[string]any{"mcpServers": map[string]any{Name: map[string]any{
			"command": "npx",
			"args":    []string{"-y", mcpRemote, url, "--header", "Authorization:${MCP_AUTHORIZATION}"},
			"env":     map[string]string{"MCP_AUTHORIZATION": "Bearer " + token},
		}}}
		data, err := json.MarshalIndent(config, "", "  ")

		return string(data), err
	default:
		return "", fmt.Errorf("unknown client: %s", client)
	}
}
