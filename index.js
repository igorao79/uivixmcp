#!/usr/bin/env node

import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { z } from "zod";
import { parse } from "node-html-parser";

// ─── Configuration ────────────────────────────────────────────────────────────

const BASE_URL = "https://uivix-docs.vercel.app";
const DOCS_BASE = `${BASE_URL}/docs/components`;
const CACHE_TTL = 60 * 60 * 1000; // 1 hour

// Known component slugs and their categories (scraped from sidebar)
const COMPONENT_SLUGS = {
  "Button": ["button"],
  "Input": ["input", "password-input", "search-input", "otp-input"],
  "Text Animations": [
    "typewriter-text", "gradient-text", "glitch-text", "shimmer-text",
    "wave-text", "blur-text", "counter-text", "media-text",
    "sparkles-text", "highlight-text",
  ],
  "Card": ["card"],
  "Backgrounds": [
    "particle-background", "aurora-background", "grid-background",
    "starfield-background", "wave-background", "gradient-mesh-background",
    "matrix-rain-background", "bokeh-background", "pixel-background",
    "ripple-background", "dot-pattern-background", "retro-grid-background",
    "meteor-background", "beam-background", "noise-background",
    "geometric-background", "flow-field-background",
  ],
  "Other": [
    "badge", "tooltip", "toggle", "separator", "skeleton",
    "progress", "avatar", "marquee", "watermark",
  ],
};

// ─── Cache ────────────────────────────────────────────────────────────────────

let componentCache = {};
let cacheTimestamp = 0;
let sidebarCache = null;

function isCacheValid() {
  return Date.now() - cacheTimestamp < CACHE_TTL && Object.keys(componentCache).length > 0;
}

// ─── Scraping ─────────────────────────────────────────────────────────────────

async function fetchPage(url) {
  try {
    const res = await fetch(url, {
      headers: { "User-Agent": "UIVixMCP/1.0" },
    });
    if (!res.ok) return null;
    return await res.text();
  } catch {
    return null;
  }
}

/** Try to discover component slugs from the sidebar HTML. */
async function discoverSlugs() {
  const html = await fetchPage(`${BASE_URL}/docs/installation`);
  if (!html) return null;

  const root = parse(html);
  const links = root.querySelectorAll("aside a");
  const categories = {};
  let currentCategory = "Other";

  // Walk sidebar structure to find categories and links
  const sidebar = root.querySelector("aside");
  if (!sidebar) return null;

  const navItems = sidebar.querySelectorAll("a");
  const categoryHeadings = sidebar.querySelectorAll("p, h2, h3, h4, span");

  // Build slug list from links
  const slugs = [];
  for (const link of navItems) {
    const href = link.getAttribute("href") || "";
    const match = href.match(/\/docs\/components\/(.+)/);
    if (match) {
      slugs.push(match[1]);
    }
  }

  return slugs.length > 0 ? slugs : null;
}

/** Parse a single component page HTML and extract structured data. */
function parseComponentPage(html, slug, category) {
  const root = parse(html);
  const main = root.querySelector("main");
  if (!main) return null;

  // Title
  const h1 = main.querySelector("h1");
  const name = h1 ? h1.text.trim() : slug;

  // Description
  const descP = h1 ? h1.nextElementSibling : null;
  const description = descP && descP.tagName === "P" ? descP.text.trim() : "";

  // Import statement
  const codeBlocks = main.querySelectorAll("pre code");
  let importStatement = "";
  for (const cb of codeBlocks) {
    const text = cb.text.trim();
    if (text.includes("import") && text.includes("@igorao79/uivix")) {
      importStatement = text;
      break;
    }
  }

  // Props table
  const props = [];
  const tables = main.querySelectorAll("table");
  for (const table of tables) {
    const rows = table.querySelectorAll("tbody tr");
    for (const row of rows) {
      const cells = row.querySelectorAll("td");
      if (cells.length >= 4) {
        props.push({
          name: cells[0].text.trim(),
          type: cells[1].text.trim(),
          default: cells[2].text.trim(),
          description: cells[3].text.trim(),
        });
      } else if (cells.length === 3) {
        props.push({
          name: cells[0].text.trim(),
          type: cells[1].text.trim(),
          default: "-",
          description: cells[2].text.trim(),
        });
      }
    }
  }

  // Code examples
  const examples = [];
  // Example cards: div.mb-8 containing h3 title and pre>code
  const exampleCards = main.querySelectorAll("div.mb-8.border");
  for (const card of exampleCards) {
    const titleEl = card.querySelector("h3");
    const descEl = card.querySelector("p.text-xs");
    const codeEl = card.querySelector("pre code");

    if (titleEl) {
      examples.push({
        title: titleEl.text.trim(),
        description: descEl ? descEl.text.trim() : "",
        code: codeEl ? decodeHtmlEntities(codeEl.text.trim()) : "",
      });
    }
  }

  // If no examples found in cards, try all code blocks after the import
  if (examples.length === 0) {
    let foundImport = false;
    for (const cb of codeBlocks) {
      const text = cb.text.trim();
      if (text.includes("import") && text.includes("@igorao79/uivix")) {
        foundImport = true;
        continue;
      }
      if (foundImport && text.length > 10) {
        examples.push({
          title: "Example",
          description: "",
          code: decodeHtmlEntities(text),
        });
      }
    }
  }

  return {
    name,
    slug,
    category,
    description,
    importStatement: importStatement || `import { ${name} } from "@igorao79/uivix";`,
    props,
    examples,
    url: `${DOCS_BASE}/${slug}`,
  };
}

function decodeHtmlEntities(text) {
  return text
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&amp;/g, "&")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&#x27;/g, "'");
}

/** Fetch and parse all component pages. */
async function loadAllComponents(force = false) {
  if (!force && isCacheValid()) return componentCache;

  // Try to discover new slugs from the live site
  const discoveredSlugs = await discoverSlugs();

  // Build the slug-to-category map
  const slugCategoryMap = {};
  for (const [cat, slugs] of Object.entries(COMPONENT_SLUGS)) {
    for (const s of slugs) slugCategoryMap[s] = cat;
  }

  // Merge discovered slugs (assign "Other" if category unknown)
  const allSlugs = new Set(Object.values(COMPONENT_SLUGS).flat());
  if (discoveredSlugs) {
    for (const s of discoveredSlugs) {
      if (!allSlugs.has(s)) {
        slugCategoryMap[s] = "Other";
        allSlugs.add(s);
      }
    }
  }

  // Fetch all pages concurrently (batched to avoid rate limiting)
  const slugArray = [...allSlugs];
  const batchSize = 10;
  const results = {};

  for (let i = 0; i < slugArray.length; i += batchSize) {
    const batch = slugArray.slice(i, i + batchSize);
    const pages = await Promise.all(
      batch.map(async (slug) => {
        const html = await fetchPage(`${DOCS_BASE}/${slug}`);
        if (!html) return null;
        const category = slugCategoryMap[slug] || "Other";
        return parseComponentPage(html, slug, category);
      })
    );
    for (const comp of pages) {
      if (comp) {
        const key = comp.name.toLowerCase().replace(/[\s\-_]/g, "");
        results[key] = comp;
        // Also index by slug
        results[comp.slug.replace(/-/g, "")] = comp;
      }
    }
  }

  if (Object.keys(results).length > 0) {
    componentCache = results;
    cacheTimestamp = Date.now();
  }

  return componentCache;
}

/** Get a single component, loading from cache or fetching. */
async function getComponent(nameOrSlug) {
  const components = await loadAllComponents();
  const key = nameOrSlug.toLowerCase().replace(/[\s\-_]/g, "");

  if (components[key]) return components[key];

  // Try fuzzy match
  for (const comp of Object.values(components)) {
    if (
      comp.name.toLowerCase() === nameOrSlug.toLowerCase() ||
      comp.slug === nameOrSlug ||
      comp.slug === nameOrSlug.toLowerCase()
    ) {
      return comp;
    }
  }

  // Try fetching directly if not in cache
  const slug = nameOrSlug.toLowerCase().replace(/\s+/g, "-");
  const html = await fetchPage(`${DOCS_BASE}/${slug}`);
  if (html) {
    const comp = parseComponentPage(html, slug, "Other");
    if (comp) {
      componentCache[key] = comp;
      return comp;
    }
  }

  return null;
}

// ─── Formatting ───────────────────────────────────────────────────────────────

function formatComponent(comp) {
  let text = `# ${comp.name}\n\n`;
  text += `**Category:** ${comp.category}\n`;
  text += `**Docs:** ${comp.url}\n\n`;
  text += `${comp.description}\n\n`;
  text += `## Import\n\`\`\`tsx\n${comp.importStatement}\n\`\`\`\n\n`;

  if (comp.props.length > 0) {
    text += `## Props\n\n`;
    text += `| Prop | Type | Default | Description |\n`;
    text += `|------|------|---------|-------------|\n`;
    for (const p of comp.props) {
      text += `| \`${p.name}\` | \`${p.type}\` | \`${p.default}\` | ${p.description} |\n`;
    }
    text += "\n";
  }

  if (comp.examples.length > 0) {
    text += `## Examples\n\n`;
    for (const ex of comp.examples) {
      text += `### ${ex.title}\n`;
      if (ex.description) text += `${ex.description}\n`;
      if (ex.code) text += `\n\`\`\`tsx\n${ex.code}\n\`\`\`\n`;
      text += "\n";
    }
  }

  return text;
}

// ─── MCP Server ───────────────────────────────────────────────────────────────

const server = new McpServer({
  name: "uivix-docs",
  version: "1.0.0",
  description: "MCP server providing live documentation for UIVix UI component library (@igorao79/uivix). Auto-updates from https://uivix-docs.vercel.app/",
});

// Tool: list all components
server.tool(
  "list_components",
  "List all available UIVix components, optionally filtered by category (Button, Input, Text Animations, Card, Backgrounds, Other).",
  {
    category: z.string().optional().describe("Filter by category: Button, Input, Text Animations, Card, Backgrounds, Other"),
  },
  async ({ category }) => {
    const components = await loadAllComponents();

    // Deduplicate (we index by both name-key and slug-key)
    const seen = new Set();
    const unique = [];
    for (const comp of Object.values(components)) {
      if (seen.has(comp.slug)) continue;
      seen.add(comp.slug);
      unique.push(comp);
    }

    let filtered = unique;
    if (category) {
      filtered = unique.filter(
        (c) => c.category.toLowerCase() === category.toLowerCase()
      );
      if (filtered.length === 0) {
        const cats = [...new Set(unique.map((c) => c.category))];
        return {
          content: [{
            type: "text",
            text: `No components in category "${category}". Available categories: ${cats.join(", ")}`,
          }],
        };
      }
    }

    // Group by category
    const grouped = {};
    for (const comp of filtered) {
      if (!grouped[comp.category]) grouped[comp.category] = [];
      grouped[comp.category].push(comp);
    }

    let text = `# UIVix Components (${filtered.length} total)\n\n`;
    for (const [cat, comps] of Object.entries(grouped)) {
      text += `## ${cat}\n\n`;
      for (const c of comps) {
        text += `- **${c.name}** — ${c.description}\n`;
      }
      text += "\n";
    }
    text += `\nUse \`get_component\` with a component name to see full documentation.`;

    return { content: [{ type: "text", text }] };
  }
);

// Tool: get component details
server.tool(
  "get_component",
  "Get detailed documentation for a specific UIVix component including all props and code examples.",
  {
    name: z.string().describe("Component name (e.g. 'Button', 'GradientText', 'AuroraBackground') or slug (e.g. 'gradient-text')"),
  },
  async ({ name }) => {
    const comp = await getComponent(name);

    if (!comp) {
      const components = await loadAllComponents();
      const seen = new Set();
      const names = [];
      for (const c of Object.values(components)) {
        if (!seen.has(c.slug)) {
          seen.add(c.slug);
          names.push(c.name);
        }
      }
      return {
        content: [{
          type: "text",
          text: `Component "${name}" not found.\n\nAvailable components:\n${names.join(", ")}`,
        }],
      };
    }

    return { content: [{ type: "text", text: formatComponent(comp) }] };
  }
);

// Tool: search components
server.tool(
  "search_components",
  "Search UIVix components by keyword in name, description, or category.",
  {
    query: z.string().describe("Search keyword (e.g. 'animation', 'background', 'gradient', 'input')"),
  },
  async ({ query }) => {
    const components = await loadAllComponents();
    const q = query.toLowerCase();

    const seen = new Set();
    const matches = [];
    for (const comp of Object.values(components)) {
      if (seen.has(comp.slug)) continue;
      seen.add(comp.slug);

      if (
        comp.name.toLowerCase().includes(q) ||
        comp.description.toLowerCase().includes(q) ||
        comp.category.toLowerCase().includes(q) ||
        comp.slug.includes(q)
      ) {
        matches.push(comp);
      }
    }

    if (matches.length === 0) {
      return {
        content: [{ type: "text", text: `No components found matching "${query}".` }],
      };
    }

    let text = `## Search results for "${query}" (${matches.length} found)\n\n`;
    for (const comp of matches) {
      text += `- **${comp.name}** (${comp.category}) — ${comp.description}\n`;
    }
    text += `\nUse \`get_component\` with a component name to see full details.`;

    return { content: [{ type: "text", text }] };
  }
);

// Tool: get installation guide
server.tool(
  "get_installation",
  "Get UIVix library installation and setup instructions.",
  {},
  async () => {
    // Try to fetch the live installation page
    const html = await fetchPage(`${BASE_URL}/docs/installation`);
    let text = "";

    if (html) {
      const root = parse(html);
      const main = root.querySelector("main");

      if (main) {
        const h1 = main.querySelector("h1");
        const title = h1 ? h1.text.trim() : "Installation";

        text += `# ${title}\n\n`;

        // Extract all code blocks and text
        const children = main.querySelectorAll("h1, h2, h3, p, pre code, li");
        for (const el of children) {
          if (el.tagName === "H1") continue; // already added
          if (el.tagName === "H2" || el.tagName === "H3") {
            text += `\n## ${el.text.trim()}\n\n`;
          } else if (el.tagName === "P") {
            text += `${el.text.trim()}\n\n`;
          } else if (el.tagName === "CODE") {
            text += `\`\`\`\n${decodeHtmlEntities(el.text.trim())}\n\`\`\`\n\n`;
          } else if (el.tagName === "LI") {
            text += `- ${el.text.trim()}\n`;
          }
        }
      }
    }

    if (!text) {
      text = `# UIVix Installation

## Install the package
\`\`\`bash
npm install @igorao79/uivix
\`\`\`

## Prerequisites
- React 18+
- Tailwind CSS configured in your project

## Usage
\`\`\`tsx
import { Button, Card, GradientText } from "@igorao79/uivix";
\`\`\`

## Documentation
https://uivix-docs.vercel.app/
`;
    }

    return { content: [{ type: "text", text }] };
  }
);

// Tool: refresh cache
server.tool(
  "refresh_docs",
  "Force refresh the component documentation cache from the live UIVix docs site.",
  {},
  async () => {
    const oldCount = new Set(Object.values(componentCache).map((c) => c.slug)).size;
    await loadAllComponents(true);
    const newCount = new Set(Object.values(componentCache).map((c) => c.slug)).size;

    return {
      content: [{
        type: "text",
        text: `Documentation cache refreshed.\n\nComponents loaded: ${newCount}${newCount !== oldCount ? ` (was ${oldCount})` : ""}\nCache valid for: 1 hour\n\nNew components will be automatically discovered from the docs site.`,
      }],
    };
  }
);

// ─── Start ────────────────────────────────────────────────────────────────────

// Pre-load components in background (don't block server startup)
loadAllComponents().catch(() => {});

const transport = new StdioServerTransport();
await server.connect(transport);
