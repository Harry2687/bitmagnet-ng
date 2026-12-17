import fs from "node:fs";
import path from "node:path";
import type { HeadConfig, SiteConfig, TransformContext } from "vitepress";

export const SITE_URL = "https://bitmagnet-ng.github.io";
export const REPO_URL = "https://github.com/bitmagnet-ng/bitmagnet-ng";
export const SITE_NAME = "bitmagnet-ng";
export const SITE_DESCRIPTION =
  "Self-hosted BitTorrent indexer, dual-stack DHT crawler, content classifier, and torrent search engine with Web UI, GraphQL API, Torznab, Prowlarr, and Servarr stack integration.";
export const OG_IMAGE_URL = `${SITE_URL}/images/webui-1.png`;

interface ParsedDoc {
  relativePath: string;
  routePath: string;
  url: string;
  mdUrl: string;
  title: string;
  description: string;
  body: string;
  raw: string;
}

const ORDERED_SECTION_GROUPS: Array<{
  heading: string;
  prefixes: string[];
}> = [
  { heading: "Overview", prefixes: ["index.md"] },
  { heading: "Setup", prefixes: ["setup/"] },
  { heading: "Guides", prefixes: ["guides/"] },
  {
    heading: "Reference",
    prefixes: ["reference/", "faq.md", "external-resources.md"],
  },
];

export function routePathFromPage(relativePath: string): string {
  const normalized = relativePath.replace(/\\/g, "/");
  if (normalized === "index.md") {
    return "/";
  }
  if (normalized.endsWith("/index.md")) {
    return `/${normalized.slice(0, -"index.md".length)}`;
  }
  return `/${normalized.replace(/\.md$/, "")}`;
}

export function urlFromPage(relativePath: string): string {
  return `${SITE_URL}${routePathFromPage(relativePath)}`;
}

export function mdUrlFromPage(relativePath: string): string {
  const normalized = relativePath.replace(/\\/g, "/");
  return `${SITE_URL}/${normalized}`;
}

function unquoteYamlValue(value: string): string {
  const trimmed = value.trim();
  if (
    (trimmed.startsWith('"') && trimmed.endsWith('"')) ||
    (trimmed.startsWith("'") && trimmed.endsWith("'"))
  ) {
    return trimmed.slice(1, -1);
  }
  return trimmed;
}

function parseFrontmatter(raw: string): {
  title?: string;
  description?: string;
  body: string;
  frontmatterBlock: string;
} {
  const match = raw.match(/^---\r?\n([\s\S]*?)\r?\n---\r?\n?([\s\S]*)$/);
  if (!match) {
    return { body: raw.trim(), frontmatterBlock: "" };
  }

  const frontmatterBlock = match[1];
  const body = match[2].trim();
  let title: string | undefined;
  let description: string | undefined;

  for (const line of frontmatterBlock.split(/\r?\n/)) {
    const titleMatch = line.match(/^title:\s*(.+)$/);
    if (titleMatch) {
      title = unquoteYamlValue(titleMatch[1]);
    }
    const descMatch = line.match(/^description:\s*(.+)$/);
    if (descMatch) {
      description = unquoteYamlValue(descMatch[1]);
    }
  }

  return { title, description, body, frontmatterBlock };
}

function stripMarkdownForText(md: string): string {
  return md
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/`([^`]+)`/g, "$1")
    .replace(/\*\*([^*]+)\*\*/g, "$1")
    .replace(/\*([^*]+)\*/g, "$1")
    .replace(/^:::.*$/gm, "")
    .replace(/\s+/g, " ")
    .trim();
}

function extractHomeSummaryFromFrontmatter(frontmatterBlock: string): string {
  const lines: string[] = [];
  const nameMatch = frontmatterBlock.match(/^\s*name:\s*(.+)$/m);
  const textMatch = frontmatterBlock.match(/^\s*text:\s*(.+)$/m);
  const taglineMatch = frontmatterBlock.match(/^\s*tagline:\s*(.+)$/m);

  if (nameMatch) {
    lines.push(`# ${unquoteYamlValue(nameMatch[1])}`);
  }
  if (textMatch) {
    lines.push("", unquoteYamlValue(textMatch[1]));
  }
  if (taglineMatch) {
    lines.push("", unquoteYamlValue(taglineMatch[1]));
  }

  const featureMatches = [
    ...frontmatterBlock.matchAll(
      /^\s*-\s*title:\s*(.+)\r?\n\s*details:\s*(.+)$/gm,
    ),
  ];
  if (featureMatches.length > 0) {
    lines.push("", "## Key Features", "");
    for (const feature of featureMatches) {
      lines.push(
        `- **${unquoteYamlValue(feature[1])}:** ${unquoteYamlValue(feature[2])}`,
      );
    }
  }

  return lines.join("\n").trim();
}

function extractFaqEntries(rawMarkdown: string): Array<{
  question: string;
  answer: string;
}> {
  const { body } = parseFrontmatter(rawMarkdown);
  const sections = body.split(/^##\s+/m).slice(1);
  const entries: Array<{ question: string; answer: string }> = [];

  for (const section of sections) {
    const newlineIdx = section.indexOf("\n");
    if (newlineIdx === -1) continue;
    const question = section.slice(0, newlineIdx).trim();
    const answerRaw = section.slice(newlineIdx + 1).trim();
    const answer = stripMarkdownForText(answerRaw);
    if (question && answer) {
      entries.push({ question, answer });
    }
  }

  return entries;
}

export function buildTransformHead(context: TransformContext): HeadConfig[] {
  const relativePath = context.pageData.relativePath.replace(/\\/g, "/");
  if (relativePath === "404.md") {
    return [["meta", { name: "robots", content: "noindex" }]];
  }

  const isHome = relativePath === "index.md";
  const canonicalUrl = urlFromPage(relativePath);
  const rawTitle = context.pageData.title || context.title || SITE_NAME;
  const pageTitle = isHome
    ? `${SITE_NAME} | Self-Hosted BitTorrent Indexer & DHT Crawler`
    : context.title;
  const pageDescription = context.description || SITE_DESCRIPTION;

  const head: HeadConfig[] = [
    ["link", { rel: "canonical", href: canonicalUrl }],
    ["meta", { property: "og:site_name", content: SITE_NAME }],
    ["meta", { property: "og:type", content: isHome ? "website" : "article" }],
    ["meta", { property: "og:title", content: pageTitle }],
    ["meta", { property: "og:description", content: pageDescription }],
    ["meta", { property: "og:url", content: canonicalUrl }],
    ["meta", { property: "og:image", content: OG_IMAGE_URL }],
    ["meta", { property: "og:image:alt", content: "bitmagnet-ng Web UI" }],
    ["meta", { name: "twitter:card", content: "summary_large_image" }],
    ["meta", { name: "twitter:title", content: pageTitle }],
    ["meta", { name: "twitter:description", content: pageDescription }],
    ["meta", { name: "twitter:image", content: OG_IMAGE_URL }],
  ];

  const jsonLdEntries: Record<string, unknown>[] = [];

  if (isHome) {
    jsonLdEntries.push({
      "@context": "https://schema.org",
      "@type": "SoftwareApplication",
      name: SITE_NAME,
      alternateName: "bitmagnet",
      description: SITE_DESCRIPTION,
      url: `${SITE_URL}/`,
      applicationCategory: "UtilitiesApplication",
      operatingSystem: "Linux, macOS, Windows, FreeBSD, Docker",
      license: "https://opensource.org/licenses/MIT",
      softwareHelp: `${SITE_URL}/setup/installation`,
      downloadUrl: `${REPO_URL}/releases`,
      codeRepository: REPO_URL,
      isBasedOn: "https://github.com/bitmagnet-io/bitmagnet",
      offers: {
        "@type": "Offer",
        price: "0",
        priceCurrency: "USD",
      },
    });
  } else if (relativePath === "faq.md") {
    const faqFilePath = path.join(context.siteConfig.srcDir, relativePath);
    if (fs.existsSync(faqFilePath)) {
      const rawFaq = fs.readFileSync(faqFilePath, "utf8");
      const entries = extractFaqEntries(rawFaq);
      if (entries.length > 0) {
        jsonLdEntries.push({
          "@context": "https://schema.org",
          "@type": "FAQPage",
          mainEntity: entries.map((entry) => ({
            "@type": "Question",
            name: entry.question,
            acceptedAnswer: {
              "@type": "Answer",
              text: entry.answer,
            },
          })),
        });
      }
    }
  } else {
    const article: Record<string, unknown> = {
      "@context": "https://schema.org",
      "@type": "TechArticle",
      headline: rawTitle,
      description: pageDescription,
      url: canonicalUrl,
      mainEntityOfPage: canonicalUrl,
      isPartOf: {
        "@type": "WebSite",
        name: SITE_NAME,
        url: `${SITE_URL}/`,
      },
    };
    if (context.pageData.lastUpdated) {
      article.dateModified = new Date(
        context.pageData.lastUpdated,
      ).toISOString();
    }
    jsonLdEntries.push(article);
  }

  for (const payload of jsonLdEntries) {
    head.push([
      "script",
      { type: "application/ld+json" },
      JSON.stringify(payload),
    ]);
  }

  return head;
}

function readParsedDocs(siteConfig: SiteConfig): ParsedDoc[] {
  const docs: ParsedDoc[] = [];

  for (const rawPage of siteConfig.pages) {
    const relativePath = rawPage.replace(/\\/g, "/");
    if (relativePath === "404.md") continue;

    const fullPath = path.join(siteConfig.srcDir, relativePath);
    if (!fs.existsSync(fullPath)) continue;

    const raw = fs.readFileSync(fullPath, "utf8");
    const parsed = parseFrontmatter(raw);
    const headingMatch = parsed.body.match(/^#\s+(.+)$/m);
    const title =
      parsed.title ||
      (headingMatch ? headingMatch[1].trim() : "") ||
      (relativePath === "index.md" ? SITE_NAME : relativePath);
    const description = parsed.description || SITE_DESCRIPTION;

    let body = parsed.body;
    if (relativePath === "index.md") {
      const homeSummary = extractHomeSummaryFromFrontmatter(
        parsed.frontmatterBlock,
      );
      body = [homeSummary, parsed.body].filter(Boolean).join("\n\n");
    }

    docs.push({
      relativePath,
      routePath: routePathFromPage(relativePath),
      url: urlFromPage(relativePath),
      mdUrl: mdUrlFromPage(relativePath),
      title,
      description,
      body,
      raw,
    });
  }

  return docs;
}

export function buildLlmsArtifacts(siteConfig: SiteConfig): void {
  const docs = readParsedDocs(siteConfig);
  const outDir = siteConfig.outDir;

  // Emit raw Markdown mirrors alongside HTML pages for token-efficient agent retrieval.
  for (const doc of docs) {
    const destPath = path.join(outDir, doc.relativePath);
    fs.mkdirSync(path.dirname(destPath), { recursive: true });
    fs.writeFileSync(destPath, doc.raw, "utf8");
  }

  const llmsLines: string[] = [
    `# ${SITE_NAME}`,
    "",
    `> ${SITE_DESCRIPTION}`,
    "",
    `- Full documentation bundle: [llms-full.txt](${SITE_URL}/llms-full.txt)`,
    `- GitHub repository: [${REPO_URL}](${REPO_URL})`,
    `- Container image: \`ghcr.io/bitmagnet-ng/bitmagnet-ng:latest\``,
  ];

  const grouped = new Map<string, ParsedDoc[]>();
  for (const group of ORDERED_SECTION_GROUPS) {
    grouped.set(group.heading, []);
  }
  const otherDocs: ParsedDoc[] = [];

  for (const doc of docs) {
    const matchedGroup = ORDERED_SECTION_GROUPS.find((group) =>
      group.prefixes.some((prefix) => doc.relativePath.startsWith(prefix)),
    );
    if (matchedGroup) {
      grouped.get(matchedGroup.heading)?.push(doc);
    } else {
      otherDocs.push(doc);
    }
  }

  for (const group of ORDERED_SECTION_GROUPS) {
    const items = grouped.get(group.heading) ?? [];
    if (items.length === 0) continue;
    llmsLines.push("", `## ${group.heading}`, "");
    for (const doc of items) {
      llmsLines.push(
        `- [${doc.title}](${doc.mdUrl}): ${doc.description} ([HTML](${doc.url}))`,
      );
    }
  }

  if (otherDocs.length > 0) {
    llmsLines.push("", "## Additional Pages", "");
    for (const doc of otherDocs) {
      llmsLines.push(
        `- [${doc.title}](${doc.mdUrl}): ${doc.description} ([HTML](${doc.url}))`,
      );
    }
  }

  llmsLines.push(
    "",
    "## JSON Schemas",
    "",
    `- [Classifier Configuration Schema v1.0](${SITE_URL}/schemas/classifier-1.0.json): JSON Schema for classifier.yml rules, actions, and workflows.`,
    `- [Batch Import Schema v1.0](${SITE_URL}/schemas/import-1.0.json): JSON Schema for POST /import NDJSON payloads.`,
    "",
  );

  fs.writeFileSync(path.join(outDir, "llms.txt"), llmsLines.join("\n"), "utf8");

  const orderedDocs: ParsedDoc[] = [];
  for (const group of ORDERED_SECTION_GROUPS) {
    orderedDocs.push(...(grouped.get(group.heading) ?? []));
  }
  orderedDocs.push(...otherDocs);

  const fullSections = orderedDocs.map((doc) => {
    const header = [
      `<!-- Source: ${doc.url} | Markdown: ${doc.mdUrl} -->`,
      `# ${doc.title}`,
      "",
      doc.description ? `> ${doc.description}` : "",
    ]
      .filter(Boolean)
      .join("\n");
    return `${header}\n\n${doc.body}`;
  });

  const fullOutput = [
    `# ${SITE_NAME} — Complete Documentation`,
    "",
    `> ${SITE_DESCRIPTION}`,
    "",
    `Repository: ${REPO_URL}`,
    `Documentation: ${SITE_URL}/`,
    "",
    "---",
    "",
    fullSections.join("\n\n---\n\n"),
    "",
  ].join("\n");

  fs.writeFileSync(path.join(outDir, "llms-full.txt"), fullOutput, "utf8");
}
