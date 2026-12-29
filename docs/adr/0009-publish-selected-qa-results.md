---
status: accepted
---

# Publish selected QA results without granting Project access

External reviewers need to inspect test results or reproduce a defect without joining a Project. A Publisher selects and previews content from one Test Run Report or QA Finding before explicitly publishing it through a read-only Share Link.

Anyone who receives the link, including someone it was forwarded to, can view the published content without signing in until the link expires or is revoked. If the Publisher sets a password, recipients must also supply it. Edgerunner keeps these pages out of public listings and requests that search engines exclude them from their indexes.

The underlying Test Run, QA Finding and Project remain subject to the access rules in [ADR-0008](0008-project-sharing-and-personal-ownership.md). A Share Link grants no access to the original records or their linked resources. Recipients cannot comment, approve, rerun tests or change findings.

## Project controls

The Project Owner controls public sharing separately from Project membership. Sharing starts disabled. The following defaults apply when the owner enables it.

| Setting | Default |
| --- | --- |
| Allow QA Engineers to publish | Yes |
| Require a password for every Share Link | No |
| Default expiry | 7 days |
| Maximum expiry for time-limited links | 90 days |
| Allow the Project Owner to issue permanent links | No |
| Allow selected screenshots and videos | Yes |
| Allow Publishers to enable downloads | Yes, with downloads off on each new link |

Project settings limit the choices available for each Share Link. Disabling public sharing requires confirmation and immediately revokes all Share Links in the Project. Enabling it again cannot restore revoked links.

## Publication

When sharing is enabled, the Project Owner and permitted QA Engineers who are Project Members can publish results, including results from another member's Test Run. Publishing gives them no control over that execution. Viewers and administrators outside the Project cannot publish. Only Test Runs that have ended and QA Findings that have left draft status are eligible.

Each Share Link has its own Snapshot and an optional internal name. A QA Engineer can share a summary with a client and more detail with a developer. Later edits could expose confidential information, so each link keeps its reviewed Snapshot until explicit republication. Recipients see when the Snapshot was published.

From a Test Run or QA Finding, the Publisher chooses **Share** and works through four steps. Edgerunner automatically saves a private Publication Draft with no public URL.

1. **Content** — Choose a template, title, sections and QA notes.
2. **Evidence** — Select evidence, redact screenshots and review videos.
3. **Access** — Set expiry, password and download permissions.
4. **Preview** — Review the page as a recipient will see it, then publish.

After publication the Publisher can copy the link, open the report or manage the link. The Publisher distributes the URL through their preferred channel. The initial release requires no email delivery, messaging service or issue tracker integration.

Republishing requires another review and preview. It replaces the Snapshot at the same URL, preserves access settings and updates the publication timestamp. Editing a Publication Draft leaves the currently published Snapshot unchanged.

## Publication safeguards

Before every publication, scan the selected text, including the Publisher's edits, for known Environment Secrets, authorization headers, tokens, cookies, session identifiers, internal URLs, email addresses and other potential personal information. Block known secrets and require the Publisher to review warnings about possible personal information.

Even a Custom template cannot expose Chat Threads, agent transcripts, Environment Secrets, Browser Auth State, Git Credentials, Auth Profiles, Tracked Repository source code, raw execution logs, network or Playwright traces, or original HTML and JSON reports. Publishers can describe a failure in reviewed text and include selected evidence.

Text checks cannot establish what appears in images or recordings. Before publishing any evidence, the Publisher must confirm that they reviewed it and found no credentials, confidential information or unintended personal data. Changing the selected evidence invalidates that confirmation.

## What recipients see

Recipients open a standalone, responsive, print-friendly page with the report title, Project branding, publication date, QA commentary and permitted downloads. They can expand test details, browse screenshots and play videos when included. The page follows the system's light or dark theme and allows manual switching. It has no dashboard navigation, links into the private Project or registration prompts.

Project branding can include an organization name, logo, accent color, footer and confidentiality notice.

### Test Run Reports

Publishers can customize the starting sections of a Test Run Report with a Sharing Template.

| Template | Starting sections |
| --- | --- |
| Executive | Summary, Pass Rate, duration and QA notes |
| Developer | Executive sections, individual test results, failure details and space for selected screenshots and videos |
| Client | Executive sections, individual test results and space for selected screenshots and videos |
| Custom | Publisher's choice of sections |

The Publisher can write a title, summary, known limitations and recommendation for the Snapshot without changing the Test Run. The recommendation is independent of the recorded outcome.

The Publisher can filter individual results. Label filtered lists and always show the overall counts for the full Test Run. Publishers cannot edit execution statistics. For example, if 80 tests pass and 20 fail, filtering the list to passing tests leaves the Pass Rate at 80%.

Compute Pass Rate as `passed / (passed + failed + flaky)` and display it as a percentage. For example, 85 passed, 5 failed, 5 flaky and 5 skipped gives 85 out of 95, or 89.47%. Show flaky tests separately. Display `N/A` when the denominator is zero. Label incomplete executions even if every recorded result passed. Distinguish cancellation, timeout and infrastructure errors from failed tests.

### QA Findings

A QA Finding has its own layout. By default it shows the title, severity, status, description, reproduction steps, expected and actual behavior when provided, and Target Environment display name. The Publisher can include a related Test Run summary. Source code references, internal URLs and author identity stay private.

## Evidence and downloads

Every screenshot and video requires explicit selection. The Publisher can edit text and permanently obscure regions of a screenshot in the published copy. The originals stay unchanged. Videos can only be included or excluded, so the Publisher must review the entire recording before including it.

Download controls start disabled. When Project settings permit, the Publisher can allow a PDF containing only published content, selected screenshot downloads and selected video downloads. PDFs always use a print-friendly light theme. Hiding download controls cannot prevent recipients from capturing visible content or retaining copies they already obtained.

## Managing Share Links

The Project's **Shared Reports** page lets the Project Owner see every publication and QA Engineers manage their own. They can search and filter by report, review the Publisher, views, expiry and status, and copy, preview, republish, change access settings or revoke links within their permissions.

For each Share Link, show successful view counts, first and last view times and download counts. These counts measure activity and cannot establish who viewed a report. Do not fingerprint visitors.

Keep a private audit history of creation, publication, republication, expiry changes, password protection changes, download permission changes, renewals and revocations. Record the actor and time for each action. For automatic revocations, identify the system action and its cause. Exclude confidential report content, passwords and full Share Link URLs.

## Expiration and revocation

Offer 1, 7, 30 and 90 days within the Project's expiry limit. Only the Project Owner can choose no expiry, and only when permanent links are enabled.

The Publisher can revoke their own Share Links. The Project Owner can revoke every Share Link in the Project. When a Publisher leaves the Project, all their Share Links for that Project are automatically revoked. Explicitly deleting a Test Run, QA Finding or Project revokes its associated Share Links.

Published copies of evidence survive routine Test Artifact expiration so recipients can still review the evidence for the lifetime of the Share Link. On expiry or revocation, remove published copies unless another active publication still needs them.

An expired Share Link can be renewed. If its evidence has been removed, the Publisher must preview and republish before restoring access. Revocation is permanent because the URL may have reached unintended recipients. Sharing again requires a new URL.

Invalid, expired, revoked and deleted links all show the same unavailable page directing the recipient to contact the person who shared the report.

## Delivery

1. Establish Project permissions, Share Links, Snapshots, passwords, expiration and revocation.
2. Add publication for Test Run Reports and QA Findings, including templates, drafts, preview and commentary.
3. Add selected evidence, screenshot redaction, branding and PDF exports.
4. Complete Shared Reports management, analytics, audit history and sensitive content checks.

Keep public access disabled throughout development until the access controls and publication safeguards are in place.
