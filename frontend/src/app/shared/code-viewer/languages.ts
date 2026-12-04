/** Welke taal van Monaco bij welke extensie hoort. De talen hier zijn die welke `monaco-setup.ts` registreert. */
const EXTENSIONS: Record<string, string> = {
  bat: 'bat', cmd: 'bat',
  c: 'cpp', h: 'cpp', cc: 'cpp', cpp: 'cpp', cxx: 'cpp', hpp: 'cpp', hh: 'cpp',
  cs: 'csharp',
  css: 'css',
  dart: 'dart',
  dockerfile: 'dockerfile',
  go: 'go',
  graphql: 'graphql', gql: 'graphql',
  tf: 'hcl', hcl: 'hcl',
  html: 'html', htm: 'html', vue: 'html',
  ini: 'ini', conf: 'ini', toml: 'ini', env: 'ini',
  java: 'java',
  js: 'javascript', jsx: 'javascript', mjs: 'javascript', cjs: 'javascript',
  json: 'json', jsonc: 'json', webmanifest: 'json',
  kt: 'kotlin', kts: 'kotlin',
  less: 'less',
  lua: 'lua',
  md: 'markdown', markdown: 'markdown',
  pl: 'perl', pm: 'perl',
  php: 'php',
  ps1: 'powershell', psm1: 'powershell', psd1: 'powershell',
  proto: 'protobuf',
  py: 'python',
  r: 'r',
  rb: 'ruby',
  rs: 'rust',
  scala: 'scala',
  scss: 'scss',
  sh: 'shell', bash: 'shell', zsh: 'shell',
  sql: 'sql',
  swift: 'swift',
  ts: 'typescript', tsx: 'typescript', mts: 'typescript', cts: 'typescript',
  xml: 'xml', svg: 'xml',
  yml: 'yaml', yaml: 'yaml',
};

/** Een bestand zonder extensie waarvan de naam de taal zegt. */
const NAMES: Record<string, string> = {
  dockerfile: 'dockerfile',
  makefile: 'shell',
  '.gitignore': 'shell',
  '.gitattributes': 'shell',
  '.editorconfig': 'ini',
};

/** De taal van een bestand voor Monaco, naar zijn naam of extensie; wat hier niet staat, is `plaintext`. */
export function languageForPath(path: string): string {

  const name = (path.split('/').pop() ?? '').toLowerCase();
  const dot = name.lastIndexOf('.');
  // hasOwn: een bestand dat "constructor" heet, mag niet bij een eigenschap van Object uitkomen.
  const lookup = (table: Record<string, string>, key: string): string | undefined => (Object.hasOwn(table, key) ? table[key] : undefined);

  return lookup(NAMES, name) ?? (dot > 0 ? lookup(EXTENSIONS, name.slice(dot + 1)) : undefined) ?? 'plaintext';
}
