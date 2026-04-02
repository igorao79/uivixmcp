package main

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// ─── Configuration ───────────────────────────────────────────────────────────

const (
	baseURL  = "https://uivix-docs.vercel.app"
	docsBase = baseURL + "/docs/components"
	cacheTTL = 1 * time.Hour
)

// Known component slugs grouped by category (fallback if sidebar scraping fails)
var knownSlugs = map[string][]string{
	"Button": {"button"},
	"Input":  {"input", "password-input", "search-input", "otp-input"},
	"Text Animations": {
		"typewriter-text", "gradient-text", "glitch-text", "shimmer-text",
		"wave-text", "blur-text", "counter-text", "media-text",
		"sparkles-text", "highlight-text",
	},
	"Card": {"card"},
	"Backgrounds": {
		"particle-background", "aurora-background", "grid-background",
		"starfield-background", "wave-background", "gradient-mesh-background",
		"matrix-rain-background", "bokeh-background", "pixel-background",
		"ripple-background", "dot-pattern-background", "retro-grid-background",
		"meteor-background", "beam-background", "noise-background",
		"geometric-background", "flow-field-background",
	},
	"Other": {
		"badge", "tooltip", "toggle", "separator", "skeleton",
		"progress", "avatar", "marquee", "watermark",
	},
}

// ─── Types ───────────────────────────────────────────────────────────────────

type Prop struct {
	Name        string
	Type        string
	Default     string
	Description string
}

type Example struct {
	Title       string
	Description string
	Code        string
}

type Component struct {
	Name            string
	Slug            string
	Category        string
	Description     string
	ImportStatement string
	Props           []Prop
	Examples        []Example
	URL             string
}

// ─── Cache ───────────────────────────────────────────────────────────────────

var (
	componentCache = make(map[string]*Component)
	cacheTimestamp  time.Time
	cacheMu        sync.RWMutex
)

func isCacheValid() bool {
	cacheMu.RLock()
	defer cacheMu.RUnlock()
	return time.Since(cacheTimestamp) < cacheTTL && len(componentCache) > 0
}

// ─── HTTP Client ─────────────────────────────────────────────────────────────

var httpClient = &http.Client{Timeout: 30 * time.Second}

func fetchPage(url string) (*goquery.Document, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "UIVixMCP/1.0")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}

	return goquery.NewDocumentFromReader(resp.Body)
}

// ─── Scraping ────────────────────────────────────────────────────────────────

func discoverSlugs() []string {
	doc, err := fetchPage(baseURL + "/docs/installation")
	if err != nil {
		return nil
	}

	var slugs []string
	doc.Find("aside a").Each(func(_ int, s *goquery.Selection) {
		href, exists := s.Attr("href")
		if !exists {
			return
		}
		prefix := "/docs/components/"
		if idx := strings.Index(href, prefix); idx >= 0 {
			slug := href[idx+len(prefix):]
			if slug != "" {
				slugs = append(slugs, slug)
			}
		}
	})

	return slugs
}

func decodeEntities(text string) string {
	return html.UnescapeString(text)
}

func parseComponentPage(doc *goquery.Document, slug, category string) *Component {
	main := doc.Find("main")
	if main.Length() == 0 {
		return nil
	}

	// Title
	h1 := main.Find("h1").First()
	name := strings.TrimSpace(h1.Text())
	if name == "" {
		name = slug
	}

	// Description
	description := ""
	h1.Next().Each(func(_ int, s *goquery.Selection) {
		if goquery.NodeName(s) == "p" {
			description = strings.TrimSpace(s.Text())
		}
	})

	// Import statement
	importStatement := ""
	main.Find("pre code").Each(func(_ int, s *goquery.Selection) {
		text := strings.TrimSpace(s.Text())
		if strings.Contains(text, "import") && strings.Contains(text, "@igorao79/uivix") {
			importStatement = decodeEntities(text)
		}
	})
	if importStatement == "" {
		importStatement = fmt.Sprintf(`import { %s } from "@igorao79/uivix";`, name)
	}

	// Props table
	var props []Prop
	main.Find("table tbody tr").Each(func(_ int, row *goquery.Selection) {
		cells := row.Find("td")
		if cells.Length() >= 4 {
			props = append(props, Prop{
				Name:        strings.TrimSpace(cells.Eq(0).Text()),
				Type:        strings.TrimSpace(cells.Eq(1).Text()),
				Default:     strings.TrimSpace(cells.Eq(2).Text()),
				Description: strings.TrimSpace(cells.Eq(3).Text()),
			})
		} else if cells.Length() == 3 {
			props = append(props, Prop{
				Name:        strings.TrimSpace(cells.Eq(0).Text()),
				Type:        strings.TrimSpace(cells.Eq(1).Text()),
				Default:     "-",
				Description: strings.TrimSpace(cells.Eq(2).Text()),
			})
		}
	})

	// Code examples from example cards
	var examples []Example
	main.Find("div.mb-8.border").Each(func(_ int, card *goquery.Selection) {
		titleEl := card.Find("h3").First()
		if titleEl.Length() == 0 {
			return
		}
		title := strings.TrimSpace(titleEl.Text())
		desc := ""
		descEl := card.Find("p.text-xs")
		if descEl.Length() > 0 {
			desc = strings.TrimSpace(descEl.First().Text())
		}
		code := ""
		codeEl := card.Find("pre code")
		if codeEl.Length() > 0 {
			code = decodeEntities(strings.TrimSpace(codeEl.First().Text()))
		}
		examples = append(examples, Example{
			Title:       title,
			Description: desc,
			Code:        code,
		})
	})

	// Fallback: grab code blocks after import
	if len(examples) == 0 {
		foundImport := false
		main.Find("pre code").Each(func(_ int, s *goquery.Selection) {
			text := strings.TrimSpace(s.Text())
			if strings.Contains(text, "import") && strings.Contains(text, "@igorao79/uivix") {
				foundImport = true
				return
			}
			if foundImport && len(text) > 10 {
				examples = append(examples, Example{
					Title: "Example",
					Code:  decodeEntities(text),
				})
			}
		})
	}

	return &Component{
		Name:            name,
		Slug:            slug,
		Category:        category,
		Description:     description,
		ImportStatement: importStatement,
		Props:           props,
		Examples:        examples,
		URL:             docsBase + "/" + slug,
	}
}

// ─── Loading ─────────────────────────────────────────────────────────────────

func loadAllComponents(force bool) map[string]*Component {
	if !force && isCacheValid() {
		cacheMu.RLock()
		defer cacheMu.RUnlock()
		return componentCache
	}

	// Build slug -> category map
	slugCategory := make(map[string]string)
	allSlugs := make(map[string]bool)
	for cat, slugs := range knownSlugs {
		for _, s := range slugs {
			slugCategory[s] = cat
			allSlugs[s] = true
		}
	}

	// Discover new slugs from live site
	if discovered := discoverSlugs(); len(discovered) > 0 {
		for _, s := range discovered {
			if !allSlugs[s] {
				slugCategory[s] = "Other"
				allSlugs[s] = true
			}
		}
	}

	// Fetch all pages concurrently
	slugList := make([]string, 0, len(allSlugs))
	for s := range allSlugs {
		slugList = append(slugList, s)
	}
	sort.Strings(slugList)

	results := make(map[string]*Component)
	var mu sync.Mutex
	var wg sync.WaitGroup

	// Process in batches of 10
	for i := 0; i < len(slugList); i += 10 {
		end := i + 10
		if end > len(slugList) {
			end = len(slugList)
		}
		batch := slugList[i:end]

		for _, slug := range batch {
			wg.Add(1)
			go func(s string) {
				defer wg.Done()
				doc, err := fetchPage(docsBase + "/" + s)
				if err != nil {
					return
				}
				cat := slugCategory[s]
				comp := parseComponentPage(doc, s, cat)
				if comp != nil {
					key := normalizeKey(comp.Name)
					slugKey := normalizeKey(s)
					mu.Lock()
					results[key] = comp
					results[slugKey] = comp
					mu.Unlock()
				}
			}(slug)
		}
		wg.Wait()
	}

	if len(results) > 0 {
		cacheMu.Lock()
		componentCache = results
		cacheTimestamp = time.Now()
		cacheMu.Unlock()
	}

	return results
}

func getComponent(nameOrSlug string) *Component {
	components := loadAllComponents(false)
	key := normalizeKey(nameOrSlug)

	if comp, ok := components[key]; ok {
		return comp
	}

	// Fuzzy match
	lower := strings.ToLower(nameOrSlug)
	for _, comp := range components {
		if strings.ToLower(comp.Name) == lower || comp.Slug == nameOrSlug || comp.Slug == lower {
			return comp
		}
	}

	// Try fetching directly
	slug := strings.ToLower(strings.ReplaceAll(nameOrSlug, " ", "-"))
	doc, err := fetchPage(docsBase + "/" + slug)
	if err != nil {
		return nil
	}
	comp := parseComponentPage(doc, slug, "Other")
	if comp != nil {
		cacheMu.Lock()
		componentCache[key] = comp
		cacheMu.Unlock()
	}
	return comp
}

func normalizeKey(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, "_", "")
	return s
}

// ─── Formatting ──────────────────────────────────────────────────────────────

func formatComponent(comp *Component) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# %s\n\n", comp.Name)
	fmt.Fprintf(&b, "**Category:** %s\n", comp.Category)
	fmt.Fprintf(&b, "**Docs:** %s\n\n", comp.URL)
	fmt.Fprintf(&b, "%s\n\n", comp.Description)
	fmt.Fprintf(&b, "## Import\n```tsx\n%s\n```\n\n", comp.ImportStatement)

	if len(comp.Props) > 0 {
		b.WriteString("## Props\n\n")
		b.WriteString("| Prop | Type | Default | Description |\n")
		b.WriteString("|------|------|---------|-------------|\n")
		for _, p := range comp.Props {
			fmt.Fprintf(&b, "| `%s` | `%s` | `%s` | %s |\n", p.Name, p.Type, p.Default, p.Description)
		}
		b.WriteString("\n")
	}

	if len(comp.Examples) > 0 {
		b.WriteString("## Examples\n\n")
		for _, ex := range comp.Examples {
			fmt.Fprintf(&b, "### %s\n", ex.Title)
			if ex.Description != "" {
				fmt.Fprintf(&b, "%s\n", ex.Description)
			}
			if ex.Code != "" {
				fmt.Fprintf(&b, "\n```tsx\n%s\n```\n", ex.Code)
			}
			b.WriteString("\n")
		}
	}

	return b.String()
}

func uniqueComponents(components map[string]*Component) []*Component {
	seen := make(map[string]bool)
	var result []*Component
	for _, comp := range components {
		if !seen[comp.Slug] {
			seen[comp.Slug] = true
			result = append(result, comp)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Category != result[j].Category {
			return result[i].Category < result[j].Category
		}
		return result[i].Name < result[j].Name
	})
	return result
}

// ─── MCP Server ──────────────────────────────────────────────────────────────

func main() {
	s := server.NewMCPServer(
		"uivix-docs",
		"1.0.0",
		server.WithToolCapabilities(true),
	)

	// Tool: list_components
	s.AddTool(
		mcp.NewTool("list_components",
			mcp.WithDescription("List all available UIVix components, optionally filtered by category (Button, Input, Text Animations, Card, Backgrounds, Other)."),
			mcp.WithString("category",
				mcp.Description("Filter by category: Button, Input, Text Animations, Card, Backgrounds, Other"),
			),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			category := req.GetString("category", "")
			components := loadAllComponents(false)
			unique := uniqueComponents(components)

			var filtered []*Component
			if category != "" {
				for _, c := range unique {
					if strings.EqualFold(c.Category, category) {
						filtered = append(filtered, c)
					}
				}
				if len(filtered) == 0 {
					cats := make(map[string]bool)
					for _, c := range unique {
						cats[c.Category] = true
					}
					catList := make([]string, 0, len(cats))
					for c := range cats {
						catList = append(catList, c)
					}
					sort.Strings(catList)
					return mcp.NewToolResultText(fmt.Sprintf("No components in category %q. Available: %s", category, strings.Join(catList, ", "))), nil
				}
			} else {
				filtered = unique
			}

			// Group by category
			grouped := make(map[string][]*Component)
			for _, c := range filtered {
				grouped[c.Category] = append(grouped[c.Category], c)
			}

			var b strings.Builder
			fmt.Fprintf(&b, "# UIVix Components (%d total)\n\n", len(filtered))
			cats := make([]string, 0, len(grouped))
			for c := range grouped {
				cats = append(cats, c)
			}
			sort.Strings(cats)
			for _, cat := range cats {
				fmt.Fprintf(&b, "## %s\n\n", cat)
				for _, c := range grouped[cat] {
					fmt.Fprintf(&b, "- **%s** — %s\n", c.Name, c.Description)
				}
				b.WriteString("\n")
			}
			b.WriteString("\nUse `get_component` with a component name to see full documentation.")

			return mcp.NewToolResultText(b.String()), nil
		},
	)

	// Tool: get_component
	s.AddTool(
		mcp.NewTool("get_component",
			mcp.WithDescription("Get detailed documentation for a specific UIVix component including all props and code examples."),
			mcp.WithString("name",
				mcp.Required(),
				mcp.Description("Component name (e.g. 'Button', 'GradientText', 'AuroraBackground') or slug (e.g. 'gradient-text')"),
			),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name := req.GetString("name", "")
			comp := getComponent(name)

			if comp == nil {
				components := loadAllComponents(false)
				unique := uniqueComponents(components)
				names := make([]string, 0, len(unique))
				for _, c := range unique {
					names = append(names, c.Name)
				}
				return mcp.NewToolResultText(fmt.Sprintf("Component %q not found.\n\nAvailable components:\n%s", name, strings.Join(names, ", "))), nil
			}

			return mcp.NewToolResultText(formatComponent(comp)), nil
		},
	)

	// Tool: search_components
	s.AddTool(
		mcp.NewTool("search_components",
			mcp.WithDescription("Search UIVix components by keyword in name, description, or category."),
			mcp.WithString("query",
				mcp.Required(),
				mcp.Description("Search keyword (e.g. 'animation', 'background', 'gradient', 'input')"),
			),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			query := req.GetString("query", "")
			q := strings.ToLower(query)
			components := loadAllComponents(false)
			unique := uniqueComponents(components)

			var matches []*Component
			for _, comp := range unique {
				if strings.Contains(strings.ToLower(comp.Name), q) ||
					strings.Contains(strings.ToLower(comp.Description), q) ||
					strings.Contains(strings.ToLower(comp.Category), q) ||
					strings.Contains(comp.Slug, q) {
					matches = append(matches, comp)
				}
			}

			if len(matches) == 0 {
				return mcp.NewToolResultText(fmt.Sprintf("No components found matching %q.", query)), nil
			}

			var b strings.Builder
			fmt.Fprintf(&b, "## Search results for %q (%d found)\n\n", query, len(matches))
			for _, comp := range matches {
				fmt.Fprintf(&b, "- **%s** (%s) — %s\n", comp.Name, comp.Category, comp.Description)
			}
			b.WriteString("\nUse `get_component` with a component name to see full details.")

			return mcp.NewToolResultText(b.String()), nil
		},
	)

	// Tool: get_installation
	s.AddTool(
		mcp.NewTool("get_installation",
			mcp.WithDescription("Get UIVix library installation and setup instructions."),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			doc, err := fetchPage(baseURL + "/docs/installation")
			if err == nil {
				main := doc.Find("main")
				if main.Length() > 0 {
					var b strings.Builder
					h1 := main.Find("h1").First()
					title := strings.TrimSpace(h1.Text())
					if title == "" {
						title = "Installation"
					}
					fmt.Fprintf(&b, "# %s\n\n", title)

					main.Find("h2, h3, p, pre code, li").Each(func(_ int, s *goquery.Selection) {
						tag := goquery.NodeName(s)
						text := strings.TrimSpace(s.Text())
						switch tag {
						case "h2", "h3":
							fmt.Fprintf(&b, "\n## %s\n\n", text)
						case "p":
							fmt.Fprintf(&b, "%s\n\n", text)
						case "code":
							fmt.Fprintf(&b, "```\n%s\n```\n\n", decodeEntities(text))
						case "li":
							fmt.Fprintf(&b, "- %s\n", text)
						}
					})

					if b.Len() > 0 {
						return mcp.NewToolResultText(b.String()), nil
					}
				}
			}

			// Fallback
			return mcp.NewToolResultText(`# UIVix Installation

## Install the package
` + "```bash\nnpm install @igorao79/uivix\n```" + `

## Prerequisites
- React 18+
- Tailwind CSS configured in your project

## Usage
` + "```tsx\nimport { Button, Card, GradientText } from \"@igorao79/uivix\";\n```" + `

## Documentation
https://uivix-docs.vercel.app/
`), nil
		},
	)

	// Tool: refresh_docs
	s.AddTool(
		mcp.NewTool("refresh_docs",
			mcp.WithDescription("Force refresh the component documentation cache from the live UIVix docs site."),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			cacheMu.RLock()
			oldUnique := uniqueComponents(componentCache)
			oldCount := len(oldUnique)
			cacheMu.RUnlock()

			loadAllComponents(true)

			cacheMu.RLock()
			newUnique := uniqueComponents(componentCache)
			newCount := len(newUnique)
			cacheMu.RUnlock()

			countInfo := fmt.Sprintf("Components loaded: %d", newCount)
			if newCount != oldCount {
				countInfo += fmt.Sprintf(" (was %d)", oldCount)
			}

			return mcp.NewToolResultText(fmt.Sprintf("Documentation cache refreshed.\n\n%s\nCache valid for: 1 hour\n\nNew components will be automatically discovered from the docs site.", countInfo)), nil
		},
	)

	// Pre-load in background
	go loadAllComponents(false)

	// Start stdio server
	if err := server.ServeStdio(s); err != nil {
		fmt.Printf("Server error: %v\n", err)
	}
}
