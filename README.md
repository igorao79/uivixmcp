# UIVix MCP Server

MCP (Model Context Protocol) server providing documentation for the [UIVix](https://uivix-docs.vercel.app/) UI component library.

Gives AI assistants (Claude, Cursor, etc.) access to full UIVix component documentation, props, and code examples.

## Available Tools

| Tool | Description |
|------|-------------|
| `list_components` | List all 37 UIVix components, optionally filtered by category |
| `get_component` | Get detailed docs for a specific component (props, examples) |
| `search_components` | Search components by keyword |
| `get_installation` | Get UIVix installation and setup instructions |

## Installation

### 1. Clone the repository

```bash
git clone https://github.com/igorao79/uivixmcp.git
cd uivixmcp
```

### 2. Install dependencies

```bash
npm install
```

### 3. Configure in your AI tool

#### Claude Desktop

Add to your `claude_desktop_config.json`:

**Windows:** `%APPDATA%\Claude\claude_desktop_config.json`
**macOS:** `~/Library/Application Support/Claude/claude_desktop_config.json`

```json
{
  "mcpServers": {
    "uivix-docs": {
      "command": "node",
      "args": ["C:/path/to/uivixmcp/index.js"]
    }
  }
}
```

#### Claude Code

Add to your project's `.claude/settings.json` or global settings:

```json
{
  "mcpServers": {
    "uivix-docs": {
      "command": "node",
      "args": ["C:/path/to/uivixmcp/index.js"]
    }
  }
}
```

#### Cursor

Add to `.cursor/mcp.json` in your project:

```json
{
  "mcpServers": {
    "uivix-docs": {
      "command": "node",
      "args": ["C:/path/to/uivixmcp/index.js"]
    }
  }
}
```

> Replace `C:/path/to/uivixmcp/index.js` with the actual absolute path to `index.js`.

### 4. Test locally

```bash
npm start
```

The server communicates via stdio — it will wait for MCP protocol messages.

## Component Categories

- **Button** — 1 component, 9 variants
- **Input** — 4 components (Input, PasswordInput, SearchInput, OTPInput)
- **Text Animations** — 10 components (Typewriter, Gradient, Glitch, Shimmer, Wave, Blur, Counter, Media, Sparkles, Highlight)
- **Card** — 1 component, 12 variants
- **Backgrounds** — 17 animated background components
- **Other** — 9 components (Badge, Tooltip, Toggle, Separator, Skeleton, Progress, Avatar, Marquee, Watermark)

## License

ISC
