import { defineConfig } from 'vitepress'
import feTerminalTheme from './fe-terminal-theme.json'

const appId = process.env.ALGOLIA_APP_ID
const apiKey = process.env.ALGOLIA_API_KEY
const indexName = process.env.ALGOLIA_INDEX_NAME
const hasDocSearch = Boolean(appId && apiKey && indexName)

export default defineConfig({
  title: 'Fe',
  description: 'Guides and command reference for the Fe developer workflow CLI.',
  base: '/fe/docs/',
  cleanUrls: true,
  markdown: {
    theme: { light: feTerminalTheme, dark: feTerminalTheme },
  },
  lastUpdated: true,
  themeConfig: {
    siteTitle: 'Fe docs',
    nav: [
      { text: 'Home', link: '/index' },
      { text: 'Commands', link: '/commands/' },
      { text: 'Guides', link: '/getting-started' },
      { text: 'GitHub', link: 'https://github.com/flushwhy/fe' },
    ],
    sidebar: [
      {
        text: 'Start here',
        items: [
          { text: 'Documentation home', link: '/index' },
          { text: 'Getting started', link: '/getting-started' },
        ],
      },
      {
        text: 'Command reference',
        collapsed: false,
        items: [
          { text: 'All commands', link: '/commands/' },
          { text: 'Build & verify', items: [
            { text: 'build', link: '/commands/build' },
            { text: 'check', link: '/commands/check' },
            { text: 'preflight', link: '/commands/preflight' },
            { text: 'doctor', link: '/commands/doctor' },
            { text: 'validate', link: '/commands/validate' },
            { text: 'fix', link: '/commands/fix' },
          ] },
          { text: 'Project workflow', items: [
            { text: 'init', link: '/commands/init' },
            { text: 'setup', link: '/commands/setup' },
            { text: 'sync', link: '/commands/sync' },
            { text: 'watch', link: '/commands/watch' },
            { text: 'inspect', link: '/commands/inspect' },
            { text: 'project', link: '/commands/project' },
            { text: 'add', link: '/commands/add' },
            { text: 'clean', link: '/commands/clean' },
          ] },
          { text: 'Ship & distribute', items: [
            { text: 'package', link: '/commands/package' },
            { text: 'release', link: '/commands/release' },
            { text: 'publish', link: '/commands/publish' },
            { text: 'repo', link: '/commands/repo' },
            { text: 'pack', link: '/commands/pack' },
            { text: 'export', link: '/commands/export' },
            { text: 'manifest', link: '/commands/manifest' },
            { text: 'changelog', link: '/commands/changelog' },
          ] },
          { text: 'Tools & updates', items: [
            { text: 'template', link: '/commands/template' },
            { text: 'install', link: '/commands/install' },
            { text: 'get', link: '/commands/get' },
            { text: 'update', link: '/commands/update' },
            { text: 'tui', link: '/commands/tui' },
          ] },
        ],
      },
      {
        text: 'Guides',
        items: [
          { text: 'Releasing', link: '/releasing' },
          { text: 'Signed update repositories', link: '/signed-update-repos' },
        ],
      },
    ],
    search: hasDocSearch
      ? {
          provider: 'algolia',
          options: {
            appId,
            apiKey,
            indexName,
          },
        }
      : { provider: 'local' },
  },
})

// Once Algolia DocSearch is approved, add ALGOLIA_APP_ID, ALGOLIA_API_KEY,
// and ALGOLIA_INDEX_NAME as GitHub Actions secrets/variables. Until all three
// exist, VitePress uses its built-in local search so Pages builds stay self-contained.
