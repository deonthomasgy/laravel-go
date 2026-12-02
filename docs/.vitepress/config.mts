import { defineConfig, type MarkdownRenderer } from 'vitepress'

const namedAnchor = /^<a name="([^"]+)"><\/a>$/

// The documentation follows the Laravel docs source conventions: every heading
// is preceded by `<a name="..."></a>`, and each page may open with a status
// note above the title. Reshape both so the rendered page reads title first
// and headings carry the documented anchor as their own id.
function laravelDocsMarkdown(md: MarkdownRenderer) {
  md.core.ruler.before('anchor', 'laravel_docs', (state) => {
    const tokens = state.tokens

    for (let i = 0; i + 3 < tokens.length; i++) {
      if (tokens[i].type !== 'paragraph_open' || tokens[i + 1].type !== 'inline') continue
      const match = namedAnchor.exec(tokens[i + 1].content.trim())
      if (!match || tokens[i + 3].type !== 'heading_open') continue
      tokens[i + 3].attrSet('id', match[1])
      tokens.splice(i, 3)
      i--
    }

    if (tokens[0]?.type !== 'blockquote_open') return
    const noteEnd = tokens.findIndex((token) => token.type === 'blockquote_close' && token.level === 0)
    const title = tokens[noteEnd + 1]
    if (noteEnd < 0 || title?.type !== 'heading_open' || title.tag !== 'h1') return

    let insertAt = noteEnd + 4
    if (tokens[insertAt]?.type === 'bullet_list_open') {
      insertAt = tokens.findIndex(
        (token, index) => index > insertAt && token.type === 'bullet_list_close' && token.level === 0,
      ) + 1
    }
    tokens[0].attrJoin('class', 'docs-status')
    const note = tokens.splice(0, noteEnd + 1)
    tokens.splice(insertAt - note.length, 0, ...note)
  })
}

export default defineConfig({
  title: 'Laravel Go',
  description: 'An independent, idiomatic Go implementation of the Laravel application framework.',
  lang: 'en-US',
  cleanUrls: true,
  lastUpdated: true,
  ignoreDeadLinks: false,

  markdown: {
    theme: { light: 'min-light', dark: 'material-theme-palenight' },
    lineNumbers: true,
    headers: { level: [2, 3] },
    config: laravelDocsMarkdown,
  },

  themeConfig: {
    logo: '/logo.svg',
    siteTitle: 'Laravel Go',

    nav: [
      { text: 'Documentation', link: '/installation' },
      { text: 'Benchmarks', link: '/benchmark/', target: '_self' },
      { text: 'GitHub', link: 'https://github.com/deonthomasgy/laravel-go' },
    ],

    sidebar: [
      {
        text: 'Getting Started',
        items: [
          { text: 'Introduction', link: '/' },
          { text: 'Installation', link: '/installation' },
          { text: 'Development', link: '/development' },
          { text: 'Configuration', link: '/configuration' },
          { text: 'Directory Structure', link: '/structure' },
          { text: 'The Prelude', link: '/prelude' },
          { text: 'Deployment', link: '/deployment' },
        ],
      },
      {
        text: 'Architecture Concepts',
        collapsed: true,
        items: [
          { text: 'Request Lifecycle', link: '/lifecycle' },
          { text: 'Service Container', link: '/container' },
          { text: 'The Context', link: '/context' },
        ],
      },
      {
        text: 'The Basics',
        collapsed: true,
        items: [
          { text: 'Routing', link: '/routing' },
          { text: 'Handlers', link: '/handlers' },
          { text: 'Middleware', link: '/middleware' },
          { text: 'Requests', link: '/requests' },
          { text: 'Validation', link: '/validation' },
          { text: 'Responses', link: '/responses' },
          { text: 'URL Generation', link: '/urls' },
          { text: 'Session', link: '/session' },
          { text: 'Cookies', link: '/cookies' },
          { text: 'CSRF Protection', link: '/csrf' },
          { text: 'Error Handling', link: '/errors' },
          { text: 'Logging', link: '/logging' },
          { text: 'Tracing', link: '/tracing' },
        ],
      },
      {
        text: 'Frontend',
        collapsed: true,
        items: [
          { text: 'Inertia', link: '/inertia' },
          { text: 'Views', link: '/views' },
          { text: 'Templates', link: '/templates' },
          { text: 'Head Metadata', link: '/head' },
        ],
      },
      {
        text: 'Digging Deeper',
        collapsed: true,
        items: [
          { text: 'Broadcasting', link: '/broadcasting' },
          { text: 'Cache', link: '/cache' },
          { text: 'Concurrency and Tasks', link: '/tasks' },
          { text: 'Console', link: '/console' },
          { text: 'Events', link: '/events' },
          { text: 'Feature Flags', link: '/feature-flags' },
          { text: 'File Storage', link: '/filesystem' },
          { text: 'HTTP Client', link: '/http-client' },
          { text: 'Package Development', link: '/packages' },
          { text: 'Processes', link: '/processes' },
          { text: 'Queues', link: '/queues' },
          { text: 'Rate Limiting', link: '/rate-limiting' },
          { text: 'Task Scheduling', link: '/scheduling' },
          { text: 'WebSockets', link: '/websockets' },
          { text: 'Workflows', link: '/workflows' },
        ],
      },
      {
        text: 'Database',
        collapsed: true,
        items: [
          { text: 'Getting Started', link: '/database' },
          { text: 'Query Builder', link: '/queries' },
          { text: 'Pagination', link: '/pagination' },
          { text: 'Schema Builder', link: '/schema' },
          { text: 'Migrations', link: '/migrations' },
          { text: 'Seeding', link: '/seeding' },
          { text: 'Redis', link: '/redis' },
        ],
      },
      {
        text: 'Models',
        collapsed: true,
        items: [
          { text: 'Getting Started', link: '/models' },
          { text: 'Relationships', link: '/model-relationships' },
          { text: 'Factories', link: '/factories' },
          { text: 'Search', link: '/search' },
        ],
      },
      {
        text: 'Security',
        collapsed: true,
        items: [
          { text: 'Authentication', link: '/authentication' },
          { text: 'Authorization', link: '/authorization' },
          { text: 'Email Verification', link: '/verification' },
          { text: 'Encryption', link: '/encryption' },
          { text: 'Hashing', link: '/hashing' },
          { text: 'Resetting Passwords', link: '/passwords' },
          { text: 'Social Login', link: '/social-login' },
        ],
      },
      {
        text: 'Communication',
        collapsed: true,
        items: [
          { text: 'Mail', link: '/mail' },
          { text: 'Notifications', link: '/notifications' },
          { text: 'Slack', link: '/slack' },
          { text: 'SMS', link: '/sms' },
        ],
      },
      {
        text: 'Utilities',
        collapsed: true,
        items: [
          { text: 'Dates and Time', link: '/time' },
          { text: 'Lottery', link: '/lottery' },
          { text: 'Strings', link: '/strings' },
        ],
      },
      {
        text: 'Testing',
        collapsed: true,
        items: [
          { text: 'Testing', link: '/testing' },
        ],
      },
      {
        text: 'Project',
        collapsed: true,
        items: [
          { text: 'Architecture', link: '/architecture' },
          { text: 'Roadmap', link: '/roadmap' },
        ],
      },
    ],

    search: { provider: 'local' },

    socialLinks: [
      { icon: 'github', link: 'https://github.com/deonthomasgy/laravel-go' },
    ],

    editLink: {
      pattern: 'https://github.com/deonthomasgy/laravel-go/edit/main/docs/:path',
      text: 'Edit this page on GitHub',
    },

    footer: {
      message: 'Released under the MIT License.',
      copyright: 'Copyright © Laravel Go contributors',
    },
  },
})
