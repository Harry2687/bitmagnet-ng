import { defineConfig } from "vitepress";

export default defineConfig({
  base: "/bitmagnet-ng/",
  title: "bitmagnet-ng",
  description:
    "Self-hosted BitTorrent indexer, DHT crawler, content classifier and torrent search engine with Web UI, GraphQL API and Servarr stack integration.",
  cleanUrls: true,
  lastUpdated: true,

  head: [
    [
      "link",
      {
        rel: "icon",
        type: "image/svg+xml",
        href: "/bitmagnet-ng/images/logo.svg",
      },
    ],
    [
      "link",
      {
        rel: "icon",
        type: "image/png",
        href: "/bitmagnet-ng/images/favicon.png",
      },
    ],
  ],

  themeConfig: {
    logo: "/images/logo.svg",
    siteTitle: "bitmagnet-ng",

    nav: [
      { text: "Setup", link: "/setup/installation" },
      { text: "Guides", link: "/guides/endpoints" },
      { text: "FAQ", link: "/faq" },
      {
        text: "Releases",
        link: "https://github.com/bitmagnet-ng/bitmagnet-ng/releases",
      },
    ],

    sidebar: [
      {
        text: "Setup",
        items: [
          { text: "Installation", link: "/setup/installation" },
          { text: "Configuration", link: "/setup/configuration" },
          {
            text: "Authentication & Access Control",
            link: "/setup/authentication",
          },
        ],
      },
      {
        text: "Guides",
        items: [
          { text: "Endpoints", link: "/guides/endpoints" },
          { text: "Text Search & Saved Searches", link: "/guides/text-search" },
          { text: "Classifier & Metadata", link: "/guides/classifier" },
          {
            text: "Reprocess & Reclassify",
            link: "/guides/reprocess-reclassify",
          },
          {
            text: "Ingestion: Prowlarr, RSS & Import",
            link: "/guides/ingestion",
          },
          {
            text: "Servarr & BitTorrent Clients",
            link: "/guides/servarr-integration",
          },
          {
            text: "Backup, Export & Restore",
            link: "/guides/backup-restore-merge",
          },
          {
            text: "Observability & Telemetry",
            link: "/guides/observability-telemetry",
          },
          { text: "Tech Stack & Architecture", link: "/guides/tech-stack" },
        ],
      },
      {
        text: "Reference",
        items: [
          {
            text: "Compatibility & Support Policy",
            link: "/reference/compatibility",
          },
          { text: "FAQ", link: "/faq" },
          { text: "External Resources", link: "/external-resources" },
        ],
      },
    ],

    search: {
      provider: "local",
    },

    socialLinks: [
      { icon: "github", link: "https://github.com/bitmagnet-ng/bitmagnet-ng" },
    ],

    editLink: {
      pattern:
        "https://github.com/bitmagnet-ng/bitmagnet-ng/edit/main/docs/:path",
      text: "Edit this page on GitHub",
    },

    footer: {
      message:
        "Released under the MIT License. Community-maintained drop-in continuation of bitmagnet.",
      copyright: "bitmagnet-ng contributors",
    },
  },
});
