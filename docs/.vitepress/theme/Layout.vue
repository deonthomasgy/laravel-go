<script setup lang="ts">
import DefaultTheme from 'vitepress/theme'
import { useData } from 'vitepress'
import { computed } from 'vue'

const { page } = useData()

const categories: Record<string, string> = {
  installation: 'Getting Started',
  development: 'Getting Started',
  configuration: 'Getting Started',
  structure: 'Getting Started',
  prelude: 'Getting Started',
  deployment: 'Getting Started',
  lifecycle: 'Architecture Concepts',
  container: 'Architecture Concepts',
  context: 'Architecture Concepts',
  routing: 'The Basics',
  handlers: 'The Basics',
  middleware: 'The Basics',
  requests: 'The Basics',
  validation: 'The Basics',
  responses: 'The Basics',
  urls: 'The Basics',
  session: 'The Basics',
  cookies: 'The Basics',
  csrf: 'The Basics',
  errors: 'The Basics',
  logging: 'The Basics',
  tracing: 'The Basics',
  inertia: 'Frontend',
  views: 'Frontend',
  templates: 'Frontend',
  head: 'Frontend',
  broadcasting: 'Digging Deeper',
  cache: 'Digging Deeper',
  tasks: 'Digging Deeper',
  console: 'Digging Deeper',
  events: 'Digging Deeper',
  'feature-flags': 'Digging Deeper',
  filesystem: 'Digging Deeper',
  'http-client': 'Digging Deeper',
  packages: 'Digging Deeper',
  processes: 'Digging Deeper',
  queues: 'Digging Deeper',
  'rate-limiting': 'Digging Deeper',
  scheduling: 'Digging Deeper',
  websockets: 'Digging Deeper',
  workflows: 'Digging Deeper',
  database: 'Database',
  queries: 'Database',
  pagination: 'Database',
  schema: 'Database',
  migrations: 'Database',
  seeding: 'Database',
  redis: 'Database',
  models: 'Models',
  'model-relationships': 'Models',
  factories: 'Models',
  search: 'Models',
  authentication: 'Security',
  authorization: 'Security',
  verification: 'Security',
  encryption: 'Security',
  hashing: 'Security',
  passwords: 'Security',
  'social-login': 'Security',
  mail: 'Communication',
  notifications: 'Communication',
  slack: 'Communication',
  sms: 'Communication',
  time: 'Utilities',
  lottery: 'Utilities',
  strings: 'Utilities',
  testing: 'Testing',
}

const category = computed(() => {
  const path = page.value.relativePath.replace(/\.md$/, '')
  return categories[path] ?? 'Laravel Go'
})

const rawMarkdownURL = computed(
  () => `https://raw.githubusercontent.com/deonthomasgy/laravel-go/main/docs/${page.value.relativePath}`,
)

async function copyMarkdown() {
  try {
    const response = await fetch(rawMarkdownURL.value)
    await navigator.clipboard.writeText(await response.text())
  } catch {
    // Clipboard access may be denied; the link remains available for manual use.
  }
}

function openSearch() {
  window.dispatchEvent(
    new KeyboardEvent('keydown', {
      key: 'k',
      ctrlKey: true,
      bubbles: true,
      cancelable: true,
    }),
  )
}
</script>

<template>
  <DefaultTheme.Layout>
    <template #layout-top>
      <header class="laravel-header">
        <div class="laravel-header__inner">
          <a class="laravel-header__brand" href="/" aria-label="Laravel Go home">
            <svg viewBox="0 0 32 32" aria-hidden="true">
              <path d="M22.9 16.1275L28.5 13.0164V6.7942L22.9 3.68309L17.3 6.7942V13.0164L22.9 16.1275M28.5 6.7942L22.9 9.90531M17.3 6.7942L22.9 9.90531M22.9 16.1275V9.90531" />
              <path d="M17.3 13.0164L6.1 19.2386M11.7 16.1275V3.68309L6.1 0.571979L0.5 3.68309V22.3498L11.7 28.572L22.9 22.3498V16.1275M22.9 16.1275L11.7 22.3498M6.1 6.7942V19.2386L11.7 22.3498M0.5 3.68309L6.1 6.7942M11.7 28.572V22.3498M6.1 6.7942L11.7 3.68309M17.3 13.0164L22.9 16.1275" />
            </svg>
            <span class="laravel-header__wordmark">Laravel Go</span>
          </a>

          <nav class="laravel-header__nav" aria-label="Primary navigation">
            <a href="https://laravel.com/cloud">Cloud</a>
            <span class="laravel-header__dropdown">
              Frameworks
              <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 6 4 4 4-4" /></svg>
            </span>
            <a class="is-active" href="/installation">Docs</a>
            <span class="laravel-header__dropdown">
              Community
              <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 6 4 4 4-4" /></svg>
            </span>
            <a href="https://github.com/deonthomasgy/laravel-go">Blog</a>
          </nav>

          <div class="laravel-header__actions">
            <a class="laravel-header__github" href="https://github.com/deonthomasgy/laravel-go" aria-label="GitHub">
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 .7a11.5 11.5 0 0 0-3.6 22.4c.6.1.8-.2.8-.6v-2.2c-3.3.7-4-1.4-4-1.4-.6-1.4-1.4-1.8-1.4-1.8-1.1-.8.1-.8.1-.8 1.2.1 1.9 1.3 1.9 1.3 1.1 1.8 2.8 1.3 3.5 1 .1-.8.4-1.3.8-1.6-2.7-.3-5.5-1.3-5.5-5.9 0-1.3.5-2.4 1.2-3.2-.1-.3-.5-1.5.1-3.2 0 0 1-.3 3.3 1.2a11.5 11.5 0 0 1 6 0C16.5 3.8 17.5 4.1 17.5 4.1c.6 1.7.2 2.9.1 3.2.8.8 1.2 1.9 1.2 3.2 0 4.6-2.8 5.6-5.5 5.9.4.4.8 1.1.8 2.2v3.3c0 .4.2.7.8.6A11.5 11.5 0 0 0 12 .7Z" /></svg>
            </a>
            <a class="laravel-header__deploy" href="https://github.com/deonthomasgy/laravel-go">
              Deploy on Cloud
              <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m6 3 5 5-5 5" /></svg>
            </a>
          </div>
        </div>
      </header>
    </template>

    <template #aside-top>
      <button class="laravel-copy-markdown" type="button" @click="copyMarkdown">
        <svg viewBox="0 0 20 20" aria-hidden="true">
          <rect x="6" y="6" width="9" height="9" rx="1.5" />
          <path d="M4 13H3.5A1.5 1.5 0 0 1 2 11.5v-8A1.5 1.5 0 0 1 3.5 2h8A1.5 1.5 0 0 1 13 3.5V4" />
        </svg>
        Copy as markdown
      </button>
    </template>

    <template #doc-before>
      <div class="laravel-doc-category">{{ category }}</div>
    </template>

    <template #sidebar-nav-before>
      <div class="laravel-sidebar__tools">
        <div class="laravel-language" aria-label="Language">
          <a href="https://laravel.com/php/docs/installation">PHP</a>
          <a class="is-active" href="/installation">Go</a>
        </div>
        <button class="laravel-search" type="button" @click="openSearch">
          <svg viewBox="0 0 20 20" aria-hidden="true"><circle cx="8.5" cy="8.5" r="5.5" /><path d="m13 13 4 4" /></svg>
          <span>Search</span>
          <kbd>⌘ K</kbd>
        </button>
        <label class="laravel-version">
          <select aria-label="Documentation version">
            <option>0.1.x</option>
          </select>
          <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 6 4 4 4-4" /></svg>
        </label>
        <hr />
      </div>
    </template>
  </DefaultTheme.Layout>
</template>
