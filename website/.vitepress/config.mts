// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company and Greenhouse contributors
// SPDX-License-Identifier: Apache-2.0

// Set by deploy-docs.yml; locally the site is served at "/".
const docsVersion = process.env.DOCS_VERSION || ''
const pagesBase = process.env.PAGES_BASE || ''
const base = '/' + [pagesBase, docsVersion].filter(Boolean).map((s) => `${s}/`).join('')

const repoUrl =
  process.env.DOCUMENTATION_REPOSITORY_URL || 'https://github.com/cloudoperators/rootstock'

export default {
  title: 'rootstock',
  description: 'Prometheus exporter for datacenter PDU energy and power metrics via Redfish.',

  base,
  cleanUrls: true,
  lastUpdated: true,

  themeConfig: {
    siteTitle: 'rootstock',
    externalLinkIcon: true,

    nav: [
      { text: 'Get Started', link: '/getting-started' },
      { text: 'Architecture', link: '/architecture/high-level' },
      { text: 'Operations', link: '/operations/deployment' },
      { text: 'Development', link: '/development-setup' },
      { text: 'Roadmap', link: '/roadmap' },
    ],

    sidebar: [
      {
        text: 'Get Started',
        items: [{ text: 'How to get started', link: '/getting-started' }],
      },
      {
        text: 'Architecture',
        items: [
          { text: 'High level', link: '/architecture/high-level' },
          { text: 'Package level', link: '/architecture/package-level' },
          { text: 'Dependencies', link: '/architecture/dependencies' },
        ],
      },
      {
        text: 'Operations',
        items: [
          { text: 'Deployment', link: '/operations/deployment' },
          { text: 'Key rotations', link: '/operations/key-rotations' },
        ],
      },
      {
        text: 'Development',
        items: [{ text: 'Development setup', link: '/development-setup' }],
      },
      {
        text: 'Roadmap',
        items: [{ text: 'Roadmap', link: '/roadmap' }],
      },
    ],

    socialLinks: [{ icon: 'github', link: repoUrl }],

    search: { provider: 'local' },

    editLink: {
      pattern: `${repoUrl}/edit/main/website/:path`,
      text: 'Edit this page on GitHub',
    },

    outline: [2, 3],
  },
}
