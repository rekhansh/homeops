import { defineConfig } from 'vitepress'

const base = process.env.VITEPRESS_BASE || '/docs/'

export default defineConfig({
  base,
  title: 'HomeOps Docs',
  description: 'Cross-platform self-hosted homelab control plane in Go + Flutter.',
  cleanUrls: true,
  lastUpdated: process.env.CI === 'true',
  ignoreDeadLinks: [/^http:\/\/localhost/, /^http:\/\/127\.0\.0\.1/, /deploy\/docker\/Dockerfile/],
  head: [
    ['link', { rel: 'icon', type: 'image/png', href: `${base}assets/images/favicon.png` }]
  ],
  themeConfig: {
      logo: '/assets/images/logo.png',
      siteTitle: 'HomeOps Docs',
      search: {
        provider: 'local'
      },
      nav: [
        { text: 'Home', link: '../', target: '_self' },
        { text: 'Guides', link: '/guides/installation-and-setup' },
        { text: 'Integrations', link: '/integrations/' },
        { text: 'Compatibility', link: '/compatibility/matrix' },
        { text: 'Releases', link: '/releases/release-plan' },
        { text: 'Known Bugs', link: '/releases/known-bugs' }
      ],
      sidebar: [
        {
          text: 'Getting Started',
          items: [
            { text: 'Docs Overview', link: '/' },
            { text: 'Installation & Setup', link: '/guides/installation-and-setup' },
            { text: 'Tailscale, Domains & Public Access', link: '/guides/tailscale-and-domain-access' },
            { text: 'Access Modes & Networking', link: '/guides/access-modes' },
            { text: 'Security & Public Exposure', link: '/guides/security-and-public-exposure' },
            { text: 'Apps & Compose YAML', link: '/guides/apps-and-compose' },
            { text: 'Local CA & TLS Certificates', link: '/guides/local-ca-and-tls' },
            { text: 'Providers Reference', link: '/guides/providers-reference' },
            { text: 'CLI & Environment Variables', link: '/guides/cli-and-env-reference' },
            { text: 'Password Reset & Recovery', link: '/guides/password-reset-and-recovery' },
            { text: 'Running & Testing from Source', link: '/guides/running-and-testing' },
            { text: 'Troubleshooting', link: '/guides/troubleshooting' }
          ]
        },
        {
          text: 'Integrations',
          collapsed: false,
          items: [
            { text: 'Overview', link: '/integrations/' },
            { text: 'Docker Compose', link: '/integrations/docker-compose' },
            { text: 'Podman Rootless Compose', link: '/integrations/podman' },
            { text: 'Tailscale', link: '/integrations/tailscale' },
            { text: 'WireGuard / Headscale', link: '/integrations/wireguard' },
            { text: 'Cloudflare DNS', link: '/integrations/cloudflare-dns' },
            { text: 'AWS Route 53', link: '/integrations/aws-route53' },
            { text: 'Caddy Reverse Proxy', link: '/integrations/caddy' },
            { text: 'Traefik Dynamic Ingress', link: '/integrations/traefik' },
            { text: 'Cloudflare Tunnel', link: '/integrations/cloudflared' },
            { text: 'ACME DNS-01', link: '/integrations/acme-dns01' },
            { text: 'Local Internal CA', link: '/integrations/local-ca' },
            { text: 'Restic Backup Engine', link: '/integrations/restic' },
            { text: 'ntfy Push Notifications', link: '/integrations/ntfy' },
            { text: 'Discord Webhooks', link: '/integrations/discord' },
            { text: 'Ollama (Local AI)', link: '/integrations/ai-ollama' },
            { text: 'OpenAI / Compatible API', link: '/integrations/ai-openai-compatible' },
            { text: 'Google Gemini', link: '/integrations/ai-gemini' },
            { text: 'Anthropic Claude', link: '/integrations/ai-anthropic' },
            { text: 'Local Admin & Device Tokens', link: '/integrations/auth-local-token' },
            { text: 'OpenID Connect (OIDC)', link: '/integrations/auth-oidc' },
            { text: 'Catalog Sources', link: '/integrations/catalog-sources' },
            { text: 'Encrypted Vault File', link: '/integrations/secret-store-encrypted-file' },
            { text: 'Pending & Planned', link: '/integrations/planned' }
          ]
        },
        {
          text: 'Compatibility',
          items: [
            { text: 'OS & Integration Matrix', link: '/compatibility/matrix' },
            { text: 'OS Support & Storage', link: '/architecture/os-and-storage' }
          ]
        },
        {
          text: 'Releases & Status',
          items: [
            { text: 'Release Plan', link: '/releases/release-plan' },
            { text: 'Known Bugs & Limitations', link: '/releases/known-bugs' },
            { text: 'Project Roadmap', link: '/development/roadmap' },
            { text: 'CI/CD & Releases', link: '/development/ci-cd-and-releases' }
          ]
        },
        {
          text: 'Architecture & Specs',
          collapsed: true,
          items: [
            { text: 'Architecture Overview', link: '/architecture/overview' },
            { text: 'Providers & Interfaces', link: '/architecture/providers-and-interfaces' },
            { text: 'User Flows', link: '/flows/user-flows' },
            { text: 'System Pipelines', link: '/flows/system-pipelines' },
            { text: 'UI Design & Architecture', link: '/ui/design-and-architecture' },
            { text: 'Screens & Navigation', link: '/ui/screens-and-navigation' },
            { text: 'Theming & Widgets', link: '/ui/theming-and-widgets' },
            { text: 'API Contract', link: '/specs/api-contract' },
            { text: 'App Catalog Spec', link: '/specs/app-catalog-spec' },
            { text: 'Extensibility Guide', link: '/development/extensibility-guide' },
            { text: 'Repository Structure', link: '/development/repo-structure' }
          ]
        }
      ],
      socialLinks: [
        { icon: 'github', link: 'https://github.com/rekhansh/homeops' }
      ],
      editLink: {
        pattern: 'https://github.com/rekhansh/homeops/edit/main/docs/:path',
        text: 'Edit this page on GitHub'
      },
      footer: {
        message: 'Released under the Apache-2.0 License.',
        copyright: 'HomeOps'
      }
    }
  })
