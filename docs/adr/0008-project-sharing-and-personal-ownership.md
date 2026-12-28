---
status: accepted
---

# Keep Chat Threads private and Test Runs under one user's control

Projects start private to their creators. Only the Project Owner can share a Project with individual users or revoke membership. Sharing lets teams collaborate on QA work while keeping each person's conversations private and giving one person control of each test execution.

## Project access

Sharing preserves each member's role permissions within the following limits. Administrators outside a Project have read-only oversight and need an invitation to participate in QA work. They can also recover Projects that have lost their owner.

| Capability | Project Owner | Invited QA Engineer | Invited Viewer |
| --- | --- | --- | --- |
| Edit or delete the Project, manage sharing | Yes | No | No |
| Manage Tracked Repositories, Target Environments, Environment Secrets, and Branch Mappings | Yes | No | No |
| QA Assets, QA Findings, Run Presets, and Scheduled Runs | Manage | Manage | Read |
| Create private Chat Threads and launch Test Runs | Yes | Yes | No |

The searchable, paginated Project list defaults to **All accessible**, the union of **My Projects** and **Shared with me**. Shared Projects show their owner's name. Administrators have a separate **All Projects** view so oversight does not crowd their daily list.

## Chat Threads and Test Runs

Sharing a Project never lets anyone else, including an administrator, read or continue a user's Chat Thread. QA Asset history, QA Findings, Test Runs, and Usage can show shared work without exposing another user's thread identifiers, titles, links, prompts, attachments, or transcripts.

Test Run visibility requires Project access. Project Members and administrators can inspect results, logs, Test Artifacts, and watch-only live previews. Only the Test Run Owner can cancel the execution, use Interactive Takeover, or otherwise change the Test Run. Neither Project ownership nor administrator status overrides that rule.

The launcher owns a manual Test Run. The prompting user owns a Test Run started by the agent. A Scheduled Run acts for the user who last saved it. Ownership of each resulting Test Run is fixed at launch.

Members can reuse another user's Test Run configuration within their own permissions. A rerun creates a new Test Run owned by the requester and leaves the original unchanged.

## Ownership and membership changes

Only active users with permission to create and manage Projects can receive ownership. The Project Owner can transfer ownership to an eligible Project Member and remains a regular member afterward. If the owner's account is deleted or permanently disabled, an administrator must assign an eligible replacement. Preserve the Project and its data. Neither transfer nor reassignment changes who owns existing Chat Threads or Test Runs.

Revoking membership immediately ends the user's access to the Project, stops their active work, and suspends their Scheduled Runs. A removed administrator retains read-only oversight, including access to Test Run results, but loses access to their own Chat Threads and control of their Test Runs. Preserve the user's data. Reinviting them restores their private history. Suspended schedules require manual reactivation.

Before deleting a Project, the owner must explicitly confirm a warning that deletion permanently removes all associated data, including every user's Chat Threads and Test Runs.

## Existing data

Make existing Projects private at rollout and preserve all data. Recover Project Owners from creation audit records where possible. An administrator assigns an owner when the creator cannot be identified. Owners must explicitly invite collaborators. Preserve each existing Chat Thread in full for its original creator, even if other users participated. A Chat Thread whose creator no longer exists stays inaccessible.
