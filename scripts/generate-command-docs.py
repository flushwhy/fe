#!/usr/bin/env python3
"""Generate command-reference pages from the compiled Fe CLI's Cobra help."""
from __future__ import annotations
import json
import re
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / 'docs' / 'commands'
COMMANDS = [
    'build', 'check', 'preflight', 'doctor', 'validate', 'fix', 'init', 'watch',
    'package', 'release', 'inspect', 'project', 'publish', 'repo', 'sync', 'clean',
    'pack', 'export', 'setup', 'manifest', 'changelog', 'template', 'add', 'install',
    'get', 'update', 'tui',
]
SUBCOMMANDS = {
    'fix': ['compile-commands'], 'project': ['status'], 'publish': ['github'],
    'repo': ['init', 'publish'], 'manifest': ['scoop', 'steamworks', 'winget'],
    'template': ['list', 'update'], 'update': ['check'],
}
PREVIEWS = {
    'build': ('Detected go.mod → go build ./...', 'JSON.stringify({ build_source: \"detected\", detected_command: \"go build ./...\", dry_run: true, targets: [] }, null, 2)'),
    'check': ('Detected go.mod → go test ./...', 'JSON.stringify({ check_source: \"detected\", detected_command: \"go test ./...\", dry_run: true }, null, 2)'),
    'preflight': ('Preflight checks are read-only. Missing tools and safe repair guidance are reported.', 'JSON.stringify({ checks: [{ name: \"Python\", ok: true, message: \"python3 available\" }] }, null, 2)'),
    'doctor': ('Doctor reports project checks, required tools, and suggested fixes.', 'JSON.stringify({ checks: [{ name: \"project type\", ok: true, message: \"Go project detected\" }, { name: \"gopls\", ok: false, message: \"not found in PATH\", fix: \"go install golang.org/x/tools/gopls@latest\" }] }, null, 2)'),
    'inspect': ('Detected project types: Go. Inspection is read-only.', 'JSON.stringify({ cache_hit: false, report: { root: \"<project>\", projects: [{ type: \"Go\", markers: [\"go.mod\"] }], suggestions: [{ project_type: \"Go\", command: \"go\", args: [\"build\", \"./...\"] }] } }, null, 2)'),
    'release': ('Release dry run: build → pack → publish. Review sanity checks before shipping.', 'JSON.stringify({ dry_run: true, git: { IsRepo: true, Dirty: false, Unpushed: 0 }, sanity: [{ name: \"release.version\", ok: true, message: \"1.2.3\" }], steps: [\"build\", \"pack\", \"publish\"], version: \"1.2.3\" }, null, 2)'),
    'project status': ('Project status: no project configuration is active.', 'JSON.stringify({ schema_version: 1, fe_version: \"dev\", project: { configured: false, root: \"\", config_file: \"\" } }, null, 2)'),
}
FLAG_PATTERN = re.compile(r'^\s*(?:(-[A-Za-z]),\s*)?(--[\w-]+)(?:\s+(string|stringArray|stringSlice|int|int64|float64|duration|bool))?\s+(.*)$')


def run_help(binary: Path, args: list[str]) -> str:
    result = subprocess.run([str(binary), *args, '--help'], cwd=ROOT, text=True,
                            stdout=subprocess.PIPE, stderr=subprocess.STDOUT, check=False)
    if result.returncode != 0:
        raise RuntimeError(f'fe {" ".join(args)} --help failed:\n{result.stdout}')
    return result.stdout


def parse_options(help_text: str):
    lines = help_text.splitlines()
    try:
        start = next(i for i, line in enumerate(lines) if line.strip() == 'Flags:') + 1
    except StopIteration:
        return []
    end = next((i for i in range(start, len(lines)) if lines[i].strip() == 'Global Flags:' or lines[i].startswith('Use "fe ')), len(lines))
    options = []
    for line in lines[start:end]:
        match = FLAG_PATTERN.match(line)
        if not match:
            continue
        short, name, kind, description = match.groups()
        if name == '--help':
            continue
        kind = kind or 'boolean'
        default = None
        default_match = re.search(r'\s+\(default\s+(.+?)\)\s*$', description)
        if default_match:
            default = default_match.group(1).strip('"')
            description = description[:default_match.start()].rstrip()
        elif kind == 'boolean':
            default = 'false'
        elif kind == 'string':
            default = '""'
        elif kind in ('stringArray', 'stringSlice'):
            default = 'nil'
        elif kind == 'duration':
            default = '0s'
        elif kind in ('int', 'int64'):
            default = '0'
        options.append({'name': name, 'kind': kind, 'description': description, 'default': default, 'short': short})
    return options


def safe_prose(value: str) -> str:
    return re.sub(r'<[^>\n]+>', lambda match: '`' + match.group(0) + '`', value)


def markdown_options(options):
    if not options:
        return 'This command has no command-specific options. The global `--config` flag is available on every command.\n'
    rows = ['| Option | Type | Default | Description |', '| --- | --- | --- | --- |']
    for option in options:
        default = '—' if option['default'] is None else f'`{option["default"]}`'
        short = f' ({option["short"]})' if option['short'] else ''
        desc = safe_prose(option['description']).replace('|', '\\|')
        rows.append(f'| `{option["name"]}`{short} | {option["kind"]} | {default} | {desc} |')
    return '\n'.join(rows) + '\n'


def demo_options(options):
    rows = []
    for option in options:
        kind = 'boolean' if option['kind'] == 'boolean' else 'value'
        default = False if kind == 'boolean' else option['default']
        default_js = 'false' if kind == 'boolean' else ('undefined' if default is None else json.dumps(default))
        rows.append('  { name: ' + json.dumps(option['name']) + ', type: ' + json.dumps(kind) +
                    ', default: ' + default_js + ', repeatable: ' + str(option['kind'] in ('stringArray', 'stringSlice')).lower() + ', description: ' + json.dumps(option['description']) + ' },')
    return '\n'.join(rows).replace("'", '&#39;')


def extract_summary(help_text):
    before_usage = help_text.split('Usage:', 1)[0].strip()
    return safe_prose(re.sub(r'\nExit codes:.*', '', before_usage, flags=re.S).strip()) or 'Run this command from the project directory.'


def usage_for(help_text, fallback):
    if 'Usage:' not in help_text:
        return fallback
    match = re.search(r'^\s*(fe .+)$', help_text.split('Usage:', 1)[1], re.M)
    return match.group(1).strip() if match else fallback


def demo_block(command, options, preview, json_preview=None):
    lines = ['<CommandDemo', f'  command="{command}"']
    if options:
        lines += ["  :options='[", demo_options(options), "  ]'"]
    else:
        lines += ['  :options="[]"']
    lines += [f'  preview="{preview}"']
    if json_preview:
        lines += [f"  :json-preview='{json_preview}'"]
    lines += ['/>' ]
    return lines


def write_page(binary, command):
    help_text = run_help(binary, [command])
    options = parse_options(help_text)
    page = [f'# `fe {command}`', '', extract_summary(help_text), '', '## Usage', '',
            f'```sh\n{usage_for(help_text, f"fe {command}")}\n```', '', '## Options', '',
            markdown_options(options), '## Interactive command builder', '',
            'Edit the options below to build a copy-ready command. The preview is illustrative and local-only; it does not execute Fe.', '']
    preview, json_preview = PREVIEWS.get(command, ('Example output — preview only; this command was not run.', None))
    page += demo_block(command, options, preview, json_preview)
    page += ['']

    for sub in SUBCOMMANDS.get(command, []):
        sub_help = run_help(binary, [command, sub])
        sub_options = parse_options(sub_help)
        page += [f'## `{command} {sub}`', '', f'```sh\n{usage_for(sub_help, f"fe {command} {sub}")}\n```', '',
                 markdown_options(sub_options), '']
        sub_name = f'{command} {sub}'
        sub_preview, sub_json_preview = PREVIEWS.get(sub_name, ('Example output — preview only; this command was not run.', None))
        page += demo_block(sub_name, sub_options, sub_preview, sub_json_preview)
        page += ['']

    page += ['## Global option', '', '`--config` selects a Fe configuration file. It is available to all commands and defaults to `.fe.yaml` in the current directory or the user home directory.', '',
             'See also: [all commands](./), [getting started](../getting-started).', '']
    (OUT / f'{command}.md').write_text('\n'.join(page), encoding='utf-8')


with tempfile.TemporaryDirectory(prefix='fe-docs-') as temp:
    binary = Path(temp) / 'fe'
    subprocess.run(['go', 'build', '-o', str(binary), '.'], cwd=ROOT, check=True)
    OUT.mkdir(parents=True, exist_ok=True)
    for command in COMMANDS:
        write_page(binary, command)

index = ['# Command reference', '', 'Fe commands are grouped by the work they help you do. Every option below is taken from the compiled CLI help, so the reference follows the command implementation rather than a hand-maintained flag list.', '', '## Build and verify', '']
index += [f'- [`{c}`]({c})' for c in ['build', 'check', 'preflight', 'doctor', 'validate', 'fix']]
index += ['', '## Project workflow', '']
index += [f'- [`{c}`]({c})' for c in ['init', 'setup', 'sync', 'watch', 'inspect', 'project', 'add', 'clean']]
index += ['', '## Ship and distribute', '']
index += [f'- [`{c}`]({c})' for c in ['package', 'release', 'publish', 'repo', 'pack', 'export', 'manifest', 'changelog']]
index += ['', '## Tools and updates', '']
index += [f'- [`{c}`]({c})' for c in ['template', 'install', 'get', 'update', 'tui']]
index += ['', 'Nested commands are documented on their parent command pages. Global options are inherited by every command.', '']
(OUT / 'index.md').write_text('\n'.join(index), encoding='utf-8')
