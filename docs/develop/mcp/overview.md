---
sidebar_position: 1
title: MCP Overview
sidebar_label: Overview
slug: /mcp_overview
sidebar_custom_props:
  categoryIcon: LucideBookOpen
---

# MCP Overview

Model Context Protocol (MCP) lets AI applications discover and call tools exposed by an MCP server.

## Use RAGFlow as an MCP server

The Go API server exposes RAGFlow tools directly at its built-in MCP endpoint.

```text
External MCP client
        ↓ MCP request
Go API server: /api/v1/mcp or optional MCP listener
        ↓
RAGFlow services (datasets and retrieval)
```

Use the built-in `POST /api/v1/mcp` route, or enable the optional listener when you need a separate `/mcp` endpoint or legacy SSE. Both are owned by the Go API process and call RAGFlow services directly.

See [Use RAGFlow as an MCP Server](./use_ragflow_as_mcp_server.md) for endpoints and authentication, [RAGFlow MCP Tools](./mcp_tools.md) for the registered tools, and [RAGFlow MCP Client Examples](./mcp_client_example.md) for requests.
