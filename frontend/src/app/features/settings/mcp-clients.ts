import { ClientChoice, McpConfigKind } from '../../core/wails/backend';

/** Wat er onder een client staat, in gewone taal: wat de keuze betekent, en of hij de vraag van de app kan tonen. */
export function clientHint(client: ClientChoice): string {

  if (client.approval === 'trust' && !client.usesOwnToken) {
    return 'Until the program connects with its own token, this app asks you. Give it the configuration below in place of its old one, then restart it.';
  }

  if (client.approval === 'trust') {
    return 'You say yes or no in the program itself. This app still asks for things that cannot be undone, such as push, and for everything that goes to the forge.';
  }

  if (client.approval === 'ask') {
    return 'The program shows you the same question as this app would, with all the details.';
  }

  if (!client.seen) {
    return 'A window in this app asks you. Not connected since this app started.';
  }

  return client.canAsk
    ? 'A window in this app asks you. This program could also show the question itself.'
    : 'A window in this app asks you. This program cannot show the question of this app.';
}

/** Voor welke soort client de app de configuratie van een vertrouwde client maakt: bij een bekende naam die ene, anders beide. */
export function configKinds(name: string): readonly { kind: McpConfigKind; label: string }[] {

  const code = { kind: 'claudeCode', label: 'Copy command for Claude Code' } as const;
  const desktop = { kind: 'claudeDesktop', label: 'Copy configuration for Claude Desktop' } as const;

  if (name === 'claude-code') {
    return [code];
  }

  const lower = name.toLowerCase();

  if (lower.includes('vibe')) {
    return [{ kind: 'vibe', label: 'Copy command for Mistral Vibe' }];
  }

  if (lower.includes('gemini')) {
    return [{ kind: 'gemini', label: 'Copy command for Gemini CLI' }];
  }

  if (lower.includes('codex')) {
    return [{ kind: 'codex', label: 'Copy configuration for Codex' }];
  }

  if (name.startsWith('claude-ai') || name.startsWith('local-agent-mode-')) {
    return [desktop];
  }

  return [code, desktop];
}

/** Een herkenbare naam voor een bekende client; anders de naam die hij zichzelf gaf. */
export function clientLabel(name: string): string {

  if (name === 'claude-code') {
    return 'Claude Code';
  }

  if (name.startsWith('claude-ai')) {
    return 'Claude Desktop (chat)';
  }

  if (name.startsWith('local-agent-mode-')) {
    return 'Claude Desktop (agent mode)';
  }

  return name;
}
