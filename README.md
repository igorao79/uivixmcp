# UIVix MCP Server

MCP (Model Context Protocol) server providing live documentation for the [UIVix](https://uivix-docs.vercel.app/) UI component library.

Gives AI assistants (Claude, Cursor, etc.) access to full UIVix component documentation, props, and code examples. **Auto-updates** from the docs site — new components are discovered automatically.

Built with Go for fast startup and single-binary distribution.

## Available Tools

| Tool | Description |
|------|-------------|
| `list_components` | List all UIVix components, optionally filtered by category |
| `get_component` | Get detailed docs for a specific component (props, examples) |
| `search_components` | Search components by keyword |
| `get_installation` | Get UIVix installation and setup instructions |
| `refresh_docs` | Force refresh the documentation cache |

## Installation

### 1. Clone and build

```bash
git clone https://github.com/igorao79/uivixmcp.git
cd uivixmcp
go build -o uivix-mcp.exe .
```

### 2. Configure in your AI tool

#### Claude Desktop

Add to your `claude_desktop_config.json`:

**Windows:** `%APPDATA%\Claude\claude_desktop_config.json`
**macOS:** `~/Library/Application Support/Claude/claude_desktop_config.json`

```json
{
  "mcpServers": {
    "uivix-docs": {
      "command": "C:/path/to/uivixmcp/uivix-mcp.exe",
      "args": []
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
      "command": "C:/path/to/uivixmcp/uivix-mcp.exe",
      "args": []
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
      "command": "C:/path/to/uivixmcp/uivix-mcp.exe",
      "args": []
    }
  }
}
```

> Replace the path with the actual absolute path to the built binary.

## How It Works

The server scrapes [uivix-docs.vercel.app](https://uivix-docs.vercel.app/) at startup and caches documentation for 1 hour. When new components are added to the docs site, the server discovers them automatically via sidebar parsing.

## Component Categories

- **Button** — 1 component, 9 variants
- **Input** — 4 components (Input, PasswordInput, SearchInput, OTPInput)
- **Text Animations** — 10 components (Typewriter, Gradient, Glitch, Shimmer, Wave, Blur, Counter, Media, Sparkles, Highlight)
- **Card** — 1 component, 12 variants
- **Backgrounds** — 17 animated background components
- **Other** — 9 components (Badge, Tooltip, Toggle, Separator, Skeleton, Progress, Avatar, Marquee, Watermark)

## License

ISC
