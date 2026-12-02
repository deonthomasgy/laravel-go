<script setup lang="ts">
import { computed, nextTick, onMounted, provide, ref, watch } from 'vue'
import { Content, useData, useRoute, withBase } from 'vitepress'
import { VPHomeFeatures, VPHomeHero, VPNavBarSearch } from 'vitepress/theme'

interface SidebarLink {
  text: string
  link: string
}

interface SidebarGroup {
  text: string
  items: SidebarLink[]
}

interface Heading {
  title: string
  link: string
  level: number
  children?: Heading[]
}

const repository = 'https://github.com/deonthomasgy/laravel-go'

const { frontmatter, isDark, page, theme } = useData()
const route = useRoute()

// VPHomeHero looks this up; the home page has no hero image slot.
provide('hero-image-slot-exists', ref(false))

function normalize(path: string) {
  const clean = path.replace(/[?#].*$/, '').replace(/\.html$/, '').replace(/\/index$/, '/')
  return clean.length > 1 ? clean.replace(/\/$/, '') : '/'
}

const currentPath = computed(() => normalize(route.path))
const groups = computed<SidebarGroup[]>(() => (Array.isArray(theme.value.sidebar) ? theme.value.sidebar : []))

function isCurrent(link: string) {
  return normalize(withBase(link)) === currentPath.value
}

const activeGroup = computed(() => groups.value.find((group) => group.items.some((item) => isCurrent(item.link))))
const activeItem = computed(() => activeGroup.value?.items.find((item) => isCurrent(item.link)))
const category = computed(() => activeGroup.value?.text ?? 'Laravel Go')

// Like the reference, only the section holding the current page starts open.
const toggled = ref<Record<string, boolean>>({})

function isOpen(group: SidebarGroup) {
  return toggled.value[group.text] ?? group === activeGroup.value
}

function toggle(group: SidebarGroup) {
  toggled.value = { ...toggled.value, [group.text]: !isOpen(group) }
}

const menuOpen = ref(false)

watch(currentPath, () => {
  menuOpen.value = false
  if (activeGroup.value) {
    toggled.value = { ...toggled.value, [activeGroup.value.text]: true }
  }
})

const isHome = computed(() => frontmatter.value.layout === 'home')

const outline = computed<Heading[]>(() => {
  const headings = (page.value.headers ?? []) as Heading[]
  return headings
    .filter((heading) => heading.level === 2)
    .map((heading) => ({
      ...heading,
      children: (heading.children ?? []).filter((child) => child.level === 3),
    }))
})

const rawMarkdownURL = computed(
  () => `https://raw.githubusercontent.com/deonthomasgy/laravel-go/main/docs/${page.value.relativePath}`,
)

const copied = ref(false)

async function copyMarkdown() {
  try {
    const response = await fetch(rawMarkdownURL.value)
    await navigator.clipboard.writeText(await response.text())
    copied.value = true
    setTimeout(() => (copied.value = false), 2000)
  } catch {
    // Clipboard access may be denied; the page source stays available on GitHub.
  }
}

function openSearch() {
  menuOpen.value = false
  window.dispatchEvent(
    new KeyboardEvent('keydown', {
      key: 'k',
      ctrlKey: true,
      bubbles: true,
      cancelable: true,
    }),
  )
}

// VitePress stores "auto" while the choice matches the operating system.
const appearance = ref<'auto' | 'light' | 'dark'>('auto')

function readAppearance() {
  try {
    const stored = localStorage.getItem('vitepress-theme-appearance')
    appearance.value = stored === 'light' || stored === 'dark' ? stored : 'auto'
  } catch {
    appearance.value = 'auto'
  }
}

async function toggleAppearance() {
  isDark.value = !isDark.value
  await nextTick()
  readAppearance()
}

const appearanceLabel = computed(() => `Switch to ${isDark.value ? 'light' : 'dark'} mode`)

onMounted(readAppearance)
</script>

<template>
  <div class="docs-page" :class="{ 'is-home': isHome, 'menu-open': menuOpen }">
    <a class="lv-skip" href="#main-content">Skip to content</a>

    <header class="lv-header">
      <nav class="lv-header__nav" aria-label="Main">
        <div class="lv-header__inner">
          <a class="lv-header__brand" :href="withBase('/')" aria-label="Laravel Go">
            <svg viewBox="-0.316 -0.316 29.632 29.776" fill="none" aria-hidden="true">
              <path
                d="M22.9 16.1275L28.5 13.0164V6.7942L22.9 3.68309L17.3 6.7942V13.0164M28.5 6.7942L22.9 9.90531M17.3 6.7942L22.9 9.90531M17.3 13.0164L22.9 16.1275M17.3 13.0164L6.1 19.2386M11.7 16.1275V3.68309L6.1 0.571979L0.5 3.68309V22.3498L11.7 28.572L22.9 22.3498V16.1275M22.9 16.1275V9.90531M22.9 16.1275L11.7 22.3498M6.1 6.7942V19.2386L11.7 22.3498M0.5 3.68309L6.1 6.7942M11.7 28.572V22.3498M6.1 6.7942L11.7 3.68309"
                stroke="currentColor"
                stroke-width="1.8975"
              />
            </svg>
          </a>

          <ul class="lv-header__links" role="list">
            <li><a href="https://laravel.com/cloud">Cloud</a></li>
            <li>
              <span class="lv-header__menu">
                Frameworks
                <svg viewBox="0 0 20 20" fill="none" aria-hidden="true"><path d="M5.75 8.75 10 13l4.25-4.25" /></svg>
              </span>
            </li>
            <li><a :href="withBase('/installation')" aria-current="page">Docs</a></li>
            <li>
              <span class="lv-header__menu">
                Community
                <svg viewBox="0 0 20 20" fill="none" aria-hidden="true"><path d="M5.75 8.75 10 13l4.25-4.25" /></svg>
              </span>
            </li>
            <li><a :href="repository">Blog</a></li>
          </ul>

          <div class="lv-header__actions">
            <button class="lv-icon-button lv-header__search" type="button" aria-label="Search the docs" @click="openSearch">
              <svg viewBox="0 0 24 24" fill="none" aria-hidden="true">
                <path
                  d="M19 19L15.6629 15.6629M15.6629 15.6629C16.7932 14.5325 17.4923 12.971 17.4923 11.2462C17.4923 7.7965 14.6958 5 11.2462 5C7.7965 5 5 7.7965 5 11.2462C5 14.6958 7.7965 17.4923 11.2462 17.4923C12.971 17.4923 14.5325 16.7932 15.6629 15.6629Z"
                  stroke="currentColor"
                  stroke-width="1.5"
                  stroke-linecap="square"
                />
              </svg>
            </button>
            <button class="lv-icon-button lv-header__theme" type="button" :title="appearanceLabel" @click="toggleAppearance">
              <svg v-if="appearance === 'auto'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
                <path
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  d="M9 17.25v1.007a3 3 0 0 1-.879 2.122L7.5 21h9l-.621-.621A3 3 0 0 1 15 18.257V17.25m6-12V15a2.25 2.25 0 0 1-2.25 2.25H5.25A2.25 2.25 0 0 1 3 15V5.25m18 0A2.25 2.25 0 0 0 18.75 3H5.25A2.25 2.25 0 0 0 3 5.25m18 0V12a2.25 2.25 0 0 1-2.25 2.25H5.25A2.25 2.25 0 0 1 3 12V5.25"
                />
              </svg>
              <svg v-else-if="appearance === 'dark'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
                <path
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  d="M21.752 15.002A9.72 9.72 0 0 1 18 15.75c-5.385 0-9.75-4.365-9.75-9.75 0-1.33.266-2.597.748-3.752A9.753 9.753 0 0 0 3 11.25C3 16.635 7.365 21 12.75 21a9.753 9.753 0 0 0 9.002-5.998Z"
                />
              </svg>
              <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
                <path
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  d="M12 3v2.25m6.364.386-1.591 1.591M21 12h-2.25m-.386 6.364-1.591-1.591M12 18.75V21m-4.773-4.227-1.591 1.591M5.25 12H3m4.227-4.773L5.636 5.636M15.75 12a3.75 3.75 0 1 1-7.5 0 3.75 3.75 0 0 1 7.5 0Z"
                />
              </svg>
              <span class="lv-sr-only">{{ appearanceLabel }}</span>
            </button>
            <a class="lv-header__deploy" :href="repository">
              Deploy on Cloud
              <svg viewBox="0 0 16 16" fill="none" aria-hidden="true">
                <path d="M6.66666 10.6663L9.33333 7.99967L6.66666 5.33301" stroke="currentColor" stroke-width="1.5" stroke-linecap="square" />
              </svg>
            </a>
          </div>
        </div>
      </nav>
    </header>

    <div class="lv-search-host" aria-hidden="true"><VPNavBarSearch /></div>

    <template v-if="isHome">
      <main id="main-content" class="lv-home">
        <div class="VPHome">
          <VPHomeHero />
          <VPHomeFeatures />
          <Content />
        </div>
      </main>
    </template>

    <template v-else>
      <div class="lv-menubar">
        <button type="button" :aria-expanded="menuOpen" @click="menuOpen = !menuOpen">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
            <path stroke-linecap="round" stroke-linejoin="round" d="M3.75 9h16.5m-16.5 6.75h16.5" />
          </svg>
          Menu
        </button>
        <p>
          <svg viewBox="0 0 16 16" fill="none" aria-hidden="true">
            <path d="M6.66666 10.6663L9.33333 7.99967L6.66666 5.33301" stroke="currentColor" stroke-width="1.5" stroke-linecap="square" />
          </svg>
          <span>{{ activeItem?.text ?? page.title }}</span>
        </p>
      </div>

      <div class="lv-backdrop" @click="menuOpen = false" />

      <div class="lv-layout">
        <aside class="lv-sidebar">
          <div class="lv-sidebar__tools">
            <nav class="lv-language" aria-label="Documentation language">
              <a href="https://laravel.com/php/docs/installation">PHP</a>
              <a :href="withBase('/installation')" aria-current="page"><span />Go</a>
            </nav>

            <button class="lv-search" type="button" aria-label="Search the docs" @click="openSearch">
              <svg viewBox="0 0 24 24" fill="none" aria-hidden="true">
                <path
                  d="M19 19L15.6629 15.6629M15.6629 15.6629C16.7932 14.5325 17.4923 12.971 17.4923 11.2462C17.4923 7.7965 14.6958 5 11.2462 5C7.7965 5 5 7.7965 5 11.2462C5 14.6958 7.7965 17.4923 11.2462 17.4923C12.971 17.4923 14.5325 16.7932 15.6629 15.6629Z"
                  stroke="currentColor"
                  stroke-width="1.5"
                  stroke-linecap="square"
                />
              </svg>
              <span>Search</span>
              <kbd><span>⌘</span><span>K</span></kbd>
            </button>

            <div class="lv-version">
              <select aria-label="Documentation version">
                <option>0.1.x</option>
              </select>
              <svg viewBox="0 0 16 16" fill="none" aria-hidden="true">
                <path d="M6.66666 10.6663L9.33333 7.99967L6.66666 5.33301" stroke="currentColor" stroke-width="1.5" stroke-linecap="square" />
              </svg>
            </div>
          </div>

          <nav class="lv-sidebar__nav" aria-label="Documentation">
            <ul role="list">
              <li v-for="group in groups" :key="group.text">
                <h2>
                  <button type="button" :aria-expanded="isOpen(group)" @click="toggle(group)">
                    {{ group.text }}
                    <svg viewBox="0 0 16 16" fill="none" aria-hidden="true">
                      <path d="M6.66666 10.6663L9.33333 7.99967L6.66666 5.33301" stroke="currentColor" stroke-width="1.5" stroke-linecap="square" />
                    </svg>
                  </button>
                </h2>
                <ul v-show="isOpen(group)" role="list">
                  <li v-for="item in group.items" :key="item.link">
                    <a :href="withBase(item.link)" :aria-current="isCurrent(item.link) ? 'page' : undefined">{{ item.text }}</a>
                  </li>
                </ul>
              </li>
            </ul>
          </nav>
        </aside>

        <div class="lv-screen">
          <div class="lv-screen__inner">
            <section v-if="page.isNotFound" class="docs_main">
              <div class="lv-eyebrow">404</div>
              <div id="main-content" class="vp-doc">
                <h1>Page not found</h1>
                <p>The page you are looking for does not exist. Head back to the <a :href="withBase('/installation')">documentation</a>.</p>
              </div>
            </section>
            <section v-else class="docs_main">
              <div class="lv-eyebrow">{{ category }}</div>
              <Content id="main-content" class="vp-doc" />
            </section>
          </div>
        </div>

        <aside class="lv-aside">
          <div class="lv-aside__inner">
            <button v-if="!page.isNotFound" class="lv-copy" type="button" @click="copyMarkdown">
              <svg viewBox="0 0 16 16" fill="none" aria-hidden="true">
                <path d="M5.83301 5.83325V1.83325H14.1663V10.1666H10.1663" stroke="currentColor" stroke-width="1.25" stroke-linecap="square" />
                <path d="M1.83301 5.83325H10.1663V14.1666H1.83301V5.83325Z" stroke="currentColor" stroke-width="1.25" stroke-linecap="square" />
              </svg>
              <span>{{ copied ? 'Copied' : 'Copy as markdown' }}</span>
            </button>

            <nav v-if="outline.length" class="lv-outline" aria-labelledby="on-this-page-label">
              <p id="on-this-page-label">On this page</p>
              <ul role="list">
                <li v-for="heading in outline" :key="heading.link">
                  <a :href="heading.link">{{ heading.title }}</a>
                  <ul v-if="heading.children?.length" role="list">
                    <li v-for="child in heading.children" :key="child.link">
                      <a :href="child.link">{{ child.title }}</a>
                    </li>
                  </ul>
                </li>
              </ul>
            </nav>
          </div>
        </aside>
      </div>
    </template>

    <footer class="lv-footer">
      <p>{{ theme.footer?.message }}</p>
      <p>{{ theme.footer?.copyright }}</p>
    </footer>
  </div>
</template>
