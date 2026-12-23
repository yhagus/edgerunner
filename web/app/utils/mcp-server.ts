/** Limit of the API for the name of any MCP server. */
export const mcpServerNameLength = 40

/** Wording for the failures of every request that names an MCP server. */
export const mcpServerErrors = {
  MCP_SERVER_NAME_TAKEN: 'Another MCP server already has this name.',
  MCP_CATALOG_ENTRY_DISABLED:
    'An administrator has disabled this entry, so it cannot be switched on.',
  AGENT_PROFILE_LIMIT_REACHED: 'Your Agent Profile is full. Delete something you no longer use.',
}
