---
status: accepted
---

# Headed Chromium in Xvfb with noVNC-over-WebSocket for live preview and Interactive Takeover

Live Playwright browser previews run headed Chromium inside an Xvfb virtual display streamed to the dashboard using noVNC (RFB over WebSocket) through an authenticated Go backend proxy (with Playwright action highlights and visible cursor), rather than headless CDP screencasts or WebRTC. This costs more runner memory (~300–500 MB per active browser) in exchange for accurate native OS cursor and hover rendering, crisp UI text, full support for multi-tab SSO/OAuth popups and native dialogs, immunity to target-site CSP, reliable pointer/keyboard forwarding during Interactive Takeover, and zero UDP/TURN firewall configuration behind standard HTTPS reverse proxies.

## Considered Options

- **Headless Chromium + CDP `Page.startScreencast` + DOM cursor overlay**: Lighter weight, but breaks on strict CSP sites, misses native browser chrome/popups, and makes Interactive Takeover across multi-tab SSO flows fragile.
- **Headed Chromium + WebRTC (Selkies/GStreamer)**: Smoother 60 FPS video, but adds heavy media dependencies to the runner image and requires ICE/UDP/TURN setup in self-hosted corporate networks.
