# Edgerunner

A web-based QA automation platform where teams inspect read-only product codebases, converse with an AI QA agent, and run live browser and API tests against published environments.

## Language

### Project & Codebase

**Project**:
A QA scope for one product under test, private to its creator by default and shareable with other users. Administrators can see every Project.
_Avoid_: App, product, workspace

**Project Owner**:
The user responsible for Project settings, deletion, and sharing. The creator initially owns the Project and can transfer ownership to another eligible Project Member.

**Project Member**:
The Project Owner or a user with whom the Project has been shared. Administrators have read-only oversight of Projects outside their membership.

**Tracked Repository**:
A read-only Git repository registered to a Project for code scanning, branch inspection, commit history, and diff analysis.
_Avoid_: Codebase, repo, source folder

**Target Environment**:
A published deployment target of a Project (such as `dev` or `stg`) defining the live web and API endpoints against which tests execute.
_Avoid_: Stage, server, host

**Branch Mapping**:
The default association between a Target Environment and a branch of each Tracked Repository, aligning code scanning with what is deployed to that environment while remaining overridable per Chat Thread or Test Run.
_Avoid_: Branch config, pinned branch

**Git Credential**:
A stored authentication secret (HTTPS token or SSH key) used by the platform to fetch read-only Tracked Repositories.
_Avoid_: Git auth, repo token

**Environment Secret**:
A sensitive test credential or variable scoped to a Target Environment (such as a QA test account or API key) injected only into test execution runtimes and withheld from the LLM context.
_Avoid_: Env var, test credential

**Workspace**:
An isolated directory view assembled for a Project execution that exposes read-only snapshots of Tracked Repositories alongside writable QA Assets and run artifacts.
_Avoid_: Sandbox, folder, checkout

### Agent & Collaboration

**Login Session**:
An authenticated user's active device sign-in to the web dashboard.
_Avoid_: Session (when unqualified)

**Auth Profile**:
A reusable LLM provider credential preset (endpoint, token, and allowed models) used when invoking the agent runtime, shareable across a team or kept private.
_Avoid_: Session auth, API session, preset auth

**Agent Profile**:
A user's personal customization bundle of MCP servers, Skills, and extra instructions applied whenever that user prompts the agent.
_Avoid_: Framework, user preset, agent config

**MCP Catalog**:
An administrator-curated registry of local MCP servers pre-installed in the runner environment that users may enable in their Agent Profiles.
_Avoid_: Plugin list, local MCP list

**Chat Thread**:
A private conversation between one user and the agent within a Project. Only its creator can read or continue it while they remain a Project Member.
_Avoid_: Session, chat room, agent session

### Testing & Execution

**QA Asset**:
A versioned testing artifact owned by a Project — including Scenarios, Test Specs, and test fixtures — authored by the agent or QA engineers and executable deterministically.
_Avoid_: Script, test file

**Scenario**:
A human-readable QA test specification documenting preconditions, flows, and case classifications (`positive`, `negative`, `edge`, `security`) for a feature under test.
_Avoid_: Story, doc, spec doc

**Test Spec**:
An executable Playwright test file (browser E2E or API-only) implementing one or more Scenarios with standardized tags such as `@smoke`, `@regression`, `@uat`, and `@edge`.
_Avoid_: Script, automation file

**Run Preset**:
A saved one-click test execution configuration on a Project specifying a Target Environment, tag or file filters, retry settings, and artifact capture options.
_Avoid_: Preset script, profile, job config

**Scheduled Run**:
A recurring schedule attached to a Run Preset for automated regression testing. The user who last saved the schedule owns it.
_Avoid_: Cron job, nightly build

**Test Run**:
A single execution of QA Assets or an exploratory automation session against a Target Environment. Each Test Run has one owner and produces immutable reports, traces, recordings, and logs.
_Avoid_: Job, build, run log

**Test Run Owner**:
The user on whose behalf a Test Run started, whether they launched it directly, prompted the agent, or owned the Scheduled Run at launch. Only this user can control the Test Run while they remain a Project Member.

**Test Artifact**:
An immutable output file produced by a Test Run, such as an HTML/JSON report, Playwright trace, video recording, or screenshot.
_Avoid_: Run file, blob, log

**Interactive Takeover**:
A live browser capability allowing the Test Run Owner to pause an active Test Run, interact with the browser (for example to complete SSO, MFA, or CAPTCHA), and resume automation.
_Avoid_: Manual mode, remote control

**Browser Auth State**:
An encrypted, labeled browser session snapshot (cookies and local storage) captured per Target Environment—such as after an Interactive Takeover—and reusable across subsequent Test Runs.
_Avoid_: Saved cookies, login state

**QA Finding**:
A structured defect or edge-case report scoped to a Project that links a Test Run and its Test Artifacts directly to the relevant Tracked Repository, branch, commit, and source code location.
_Avoid_: Bug ticket, issue, alert

### Sharing QA Results

**Test Run Report**:
A summary of what a single Test Run tested and how the tests turned out.

**Pass Rate**:
The share of tests that passed without a retry, expressed as a percentage of all passed, failed and flaky tests. Each test counts once, and skipped tests are excluded.

**Sharing Template**:
A starting selection of report sections that a Publisher can customize for an audience. The Publisher always selects individual screenshots and videos separately.

**Publication Draft**:
A private work in progress for sharing a Test Run Report or QA Finding. Recipients cannot see it until the Publisher publishes it as a Snapshot.

**Share Link**:
An unlisted link that grants read-only access to one published Snapshot without an Edgerunner account. Each Share Link can have its own password and expiry and can be revoked independently.

**Snapshot**:
A reviewed selection of content from one Test Run Report or QA Finding. Changes to the original appear through the Share Link only after explicit republication.

**Publisher**:
The Project Member who prepares a publication and creates its Share Link.
