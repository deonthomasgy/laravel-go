import { defineConfig } from 'vitepress'

export default defineConfig({
  title: 'Laravel Go',
  description: 'An independent, idiomatic Go implementation of the Laravel application framework.',
  lang: 'en-US',
  cleanUrls: true,
  lastUpdated: true,
  ignoreDeadLinks: false,

  themeConfig: {
    logo: '/logo.svg',
    siteTitle: 'Laravel Go',

    nav: [
      { text: 'Documentation', link: '/installation' },
      { text: 'GitHub', link: 'https://github.com/deonthomasgy/laravel-go' },
    ],

    sidebar: [
      {
        text: 'Getting Started',
        items: [
          { text: 'Introduction', link: '/' },
          { text: 'Installation', link: '/installation' },
          { text: 'Application Structure', link: '/structure' },
        ],
      },
      {
        text: 'Essentials',
        items: [
          { text: 'Configuration', link: '/configuration' },
          { text: 'Routing', link: '/routing' },
          { text: 'Testing', link: '/testing' },
        ],
      },
      {
        text: 'Project',
        items: [
          { text: 'Architecture', link: '/architecture' },
          { text: 'Roadmap', link: '/roadmap' },
        ],
      },
    ],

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
