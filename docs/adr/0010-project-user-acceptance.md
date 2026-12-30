---
status: accepted
---

# Measure User Acceptance against the agreed business requirements

Each Project has a User Acceptance section where QA can bring together multiple Test Runs, manual checks and QA Findings in an Acceptance Review. A single delivery can involve several rounds of testing, and a successful Test Run alone cannot establish that the business received what it agreed to.

## Preserve the agreement for each review

An Acceptance Review has a descriptive name and optional version and phase. Reviews can overlap and share a version or phase. The Project needs no fixed delivery methodology.

Group reusable Business Requirements by Business Area in the Project. Each requirement has its own Acceptance Criteria and a permanent Requirement Reference. Keep the client's reference where available and generate a readable one otherwise.

QA can prepare requirements by hand, import documents or spreadsheets, or ask the agent to draft them. Distinguish documented expectations from behavior inferred from the product. Agent suggestions remain drafts until QA reviews them.

During preparation, QA can freely edit the selection and wording. Explicitly confirm the Agreed Scope before verification begins. Each review preserves the requirements and Acceptance Criteria as agreed for that delivery. Editing a reusable requirement leaves existing agreements and past reports intact.

QA may propose a Scope Change. A designated business representative approves additions, removals and revisions directly or through a documented external agreement. Record the reason, date and responsible parties. Pending changes leave official figures untouched. On approval, recalculate progress immediately and show both original and current scope in stakeholder reports. For example, approving 20 additional requirements changes 80 of 100 met (80%) to 80 of 120 (66.7%). Label this as scope expansion so readers can see that no working capability was lost.

QA can start a review by selecting requirements from an earlier one. Keep prior evidence available for comparison. The agent can recommend which checks to repeat. Only explicit QA confirmation that earlier evidence still applies can carry a successful result into the new review.

## Keep the agent focused on the agreement

QA can select an Acceptance Review, Business Area and testing focus in a private Chat Thread. Keep the agent's context current with approved changes. Include the agreed expectations, priorities, exclusions, prior results, outstanding issues, Regressions, relevant Scenarios and Test Specs, and unresolved Acceptance Conditions. It can propose additional work and flag risks outside the agreement. QA controls whether to expand the work. Preserve Chat Thread privacy under [ADR-0008](0008-project-sharing-and-personal-ownership.md).

Alongside conversation, provide guided actions to prepare a review, assess coverage, verify outstanding requirements, assess recent changes, recheck outstanding issues and prepare either report. The same permissions, confirmation and publication rules apply regardless of how the action starts.

## Keep delivery and verification independent

QA can check a partially delivered requirement before the entire capability is available. Only Delivered requirements count toward Delivery Progress. A verified failure does not by itself change Delivery Status.

Record every Verification Attempt against an Acceptance Criterion, including the person or agent performing the check, date, observation and Supporting Evidence. Manual checks can include notes, screenshots and documents without a Test Run. The agent can propose results. QA confirms official results individually or in bulk.

Derive the requirement's current outcome from confirmed results and the progress of its checks. Apply the first matching row.

| Condition | Outcome |
| --- | --- |
| A current confirmed result shows any mandatory criterion fails | Changes required |
| QA requires fresh evidence for a previously verified mandatory criterion | Reverification required |
| Current confirmed results satisfy all mandatory criteria | Meets expectations |
| Remaining mandatory checks cannot be completed | Unable to verify |
| Verification has started but is incomplete | In review |
| No checks have started | Awaiting verification |

## Distinguish uncertainty from a confirmed Regression

The agent uses repository changes, related Scenarios, Test Specs and past results to identify potentially affected Business Requirements. It can recommend targeted Reverification and run checks automatically under rules authorized by QA. A change or a failed automated check alone cannot overturn a confirmed result.

QA decides whether previous evidence still applies. When QA requires fresh evidence for a mandatory criterion, immediately exclude the requirement from Requirements Met. Keep the earlier successful attempt and its evidence. If another mandatory criterion has a confirmed failure, keep Changes required visible while the outstanding check proceeds.

When QA confirms that the same agreed criterion worked before and now fails, record a Regression alongside the failed result. A new expectation or a newly discovered longstanding problem alone does not establish a Regression. Explain the impact in business terms and show Previously working. When QA confirms recovery, record Restored. If the problem returns, record the recurrence and show Recurring issue. Preserve each occurrence and recovery even when several happen between reports.

## Count requirements once

Show counts and percentages against the current agreed Business Requirements for the review, with breakdowns by Business Area and Business Priority. A requirement with fifty automated checks counts as much as one assessed manually. Reruns do not increase the count.

| Measure | What counts |
| --- | --- |
| Delivery Progress | Requirements reported as delivered and available to check |
| Verification Progress | Requirements currently assessed as Meets expectations or Changes required |
| Requirements Met | Requirements satisfying every mandatory Acceptance Criterion |

Keep delivery tracking at the requirement level. Task assignments, effort estimates and scheduling stay outside User Acceptance. These measures describe the review's scope. They cannot establish completion of the entire Project.

Progress can decrease. Preserve dated measurements and explain changes caused by revised scope, evidence that needs to be checked again and confirmed Regressions. For example, if 18 of 90 previously satisfied requirements now fail out of 100 agreed, Requirements Met falls from 90% to 72%. Those 18 still count toward Verification Progress because QA confirmed the failures. Delivery Progress is unchanged.

When QA withdraws the evidence supporting 20 of 100 verified requirements and all 20 become Reverification required, Verification Progress falls to 80%. Keep the earlier 100% measurement in the history.

Show Essential, Important and Desirable requirements separately. A confirmed Regression affecting an Essential requirement immediately makes Business Readiness **Not ready**. An Essential requirement awaiting Reverification rules out **Ready**. Keep QA's Business Readiness recommendation separate from the authorized stakeholder's Acceptance Decision.

## Compare progress across the Project and against plans

Show each Acceptance Review's version or phase, progress, readiness and decision in the Project overview. Calculate overall figures only for explicitly selected scope. Count each distinct Business Requirement once across the selected reviews, even when later versions reuse it. Averaging review percentages would give small reviews disproportionate influence and could count the same requirement repeatedly.

Use the latest applicable delivery for each requirement according to explicit Delivery Order. If payments worked in versions 1.0 and 1.1 but failed in 1.2, the current overview counts one failing requirement. Preserve earlier results for comparison. Let people select parallel releases independently so that an unrelated delivery cannot silently replace the one being assessed.

Each Acceptance Review can have a target date and Planned Checkpoints. Show actual delivery, verification and requirements met alongside agreed targets and explain deviations. Avoid forecasting a completion date without sufficient evidence.

## Assign responsibilities within the review

The Project Owner controls Project access and acceptance settings. QA Engineers prepare reviews, confirm verification results and produce reports. Delivery Representatives confirm delivery progress. Business Reviewers perform assigned checks. Decision Makers decide for their assigned scope. One person may hold several responsibilities.

External participants need no Project membership. Limit their access to authorized acceptance information and actions. Keep the Project access boundaries in [ADR-0008](0008-project-sharing-and-personal-ownership.md) and keep Share Links read-only.

## Publish progress and record acceptance separately

Keep the internal Progress Overview current. Publish dated Progress Reports during the review and an Acceptance Report at its conclusion. Preserve historical reports for comparison. Use business language to describe what works, what remains unverified and how outstanding issues affect people.

Include stability in the Progress Overview and stakeholder reports. Show which previously working requirements now fail, which need another check, which have been restored since the preceding report, which problems have recurred and how many Essential requirements are affected. Count each affected requirement once per measure even if several criteria failed.

Extend the publication safeguards in [ADR-0009](0009-publish-selected-qa-results.md) to these reports. Stakeholders see only explicitly published updates. Share Links remain read-only.

Schedules can prepare Progress Report drafts with measured changes, risks, regressions and suggested explanations. QA reviews drafts and an authorized Publisher explicitly publishes them. A schedule cannot publish on its own.

Provide Executive Summary, Business Acceptance and Detailed Verification templates. The level of detail can vary by audience. Use the same official counts and percentages for a given scope and reporting date in every template. The report language can be English or Indonesian independently of the dashboard. Localize headings, business terms, dates and numbers. A person must review AI translations of business content before publication.

Give stakeholders a separate view of published progress, business expectations, results, outstanding issues, selected evidence, reports and decisions. Keep private Project tools and technical details out of that view.

Initially QA can record checks and decisions made outside Edgerunner, identifying the stakeholder and preserving the supporting evidence. Later, authorized stakeholders can perform assigned checks and make decisions directly through a separate participation process. Viewing a report, a QA recommendation or an agent's assessment cannot grant acceptance.

Preserve each Decision Maker's decision independently. By default, overall acceptance requires approval from every mandatory Decision Maker for their assigned scope. Advisory opinions cannot block acceptance. The choices are Accepted, Accepted with conditions, Changes required and Decision deferred. For every Acceptance Condition, record the commitment, responsible party, due date and resolution history.

Derive the Overall Decision from current mandatory responses in this order. The first applicable outcome wins.

1. **Changes required** if anyone requires changes.
2. **Decision deferred** if anyone defers.
3. **Awaiting outstanding decisions** if any required response is missing.
4. **Accepted with conditions** if all approve and at least one approval has conditions.
5. **Accepted** if all approve unconditionally.

Keep outstanding Acceptance Conditions visible across the Project after the review ends. Show overdue commitments and record resolution evidence and history separately from the completed review.

## Preserve completed reviews

Keep the completed review's agreement, verification history, dated progress, decisions and final report as they stood at completion. Assess later problems in a linked Follow-up Review. Show what was accepted and when separately from the current delivery's readiness.

Give each Acceptance Report a permanent document reference. Record each issued Report Revision with its revision number, publication date, author and reason. Corrections and subsequent decisions produce new revisions while preserving prior editions. Republishing a Snapshot at a Share Link under ADR-0009 changes what that link displays. It leaves the history of issued reports intact.

Only an authorized stakeholder can supersede an earlier Acceptance Decision. Record the new decision, its reason, who made it, when and which decision it supersedes. Preserve both records. QA can document a stakeholder's external decision, but neither QA nor the agent can withdraw acceptance on the stakeholder's behalf.

## Delivery

The [product specification in issue #52](https://github.com/yhagus/edgerunner/issues/52) describes the stakeholder experience, acceptance examples and dependencies for each phase.

1. **Acceptance foundations** — Deliver a usable manual review with scope history, delivery and verification, progress calculations, externally made decisions and a readable summary.
2. **Agent-assisted verification** — Add imports, review context, guided checks, coverage and change analysis, automation and Regression tracking.
3. **Stakeholder reporting** — Add dashboards, historical comparisons, scheduled drafts, bilingual templates, reviewed publication and PDF exports.
4. **Stakeholder participation** — Give authorized external participants direct access to assigned checks, approvals, decisions and follow-through on conditions.
