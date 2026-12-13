"""Synthetic MCP server used by offline unit and loopback acceptance tests."""

from mcp.server import MCPServer


def upstream() -> MCPServer[None]:
    server: MCPServer[None] = MCPServer("Example", log_level="WARNING", instructions="Use the published example data.")

    @server.tool()
    def echo(value: str) -> str:
        """Return the supplied example text."""
        return value

    @server.resource("example://profile")
    def profile() -> str:
        return "Synthetic profile"

    @server.resource("example://articles/{slug}")
    def article(slug: str) -> str:
        return f"Article {slug}"

    @server.prompt()
    def brief(audience: str) -> str:
        return f"Brief for {audience}"

    return server
