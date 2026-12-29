# Shared Report lifecycle integration obligations

Public sharing remains disabled outside test environments until all required safeguards are complete. When the following capabilities are integrated, extend the platform lifecycle suite before enabling rollout:

- Race republication and renewal against Publisher removal, explicit source deletion, and Project deletion. Once removal succeeds, every resulting URL must remain unavailable, including after reinvitation. Verify both Test Run and QA Finding links.
- Exercise renewal after published evidence has been removed: require review and republication with the missing item replaced or omitted. A failed renewal must not restore access to an incomplete Snapshot.
- Expire original Test Artifacts through routine retention while a Share Link remains active. Confirm published copies remain accessible, then revoke or replace the Snapshot and exercise final-copy cleanup and cleanup retries.
- Check current link, password, scope and download permissions on every image, video range and PDF request, including requests after withdrawal and while physical cleanup is pending. Compare withdrawn and invalid responses and ensure unrelated published copies remain accessible.
- Exercise these cases through the real recipient endpoints and browser journeys once the corresponding operations exist; do not enable sharing on the strength of the current test-only report endpoints.
