# Webhook delivery and business-state failures

Sources checked on 6 December 2026. The evidence comprises primary provider documentation, public issue text and linked maintainer activity. Issue rows describe what their authors reported. Historical app runs, release ranges and incident frequency remain unmeasured.

## Delivery semantics

- Stripe documents possible duplicate delivery, no guarantee of generation order, live retry for up to three days and distinct sandbox retry behavior. Snapshot-event creation timestamps have second granularity, and Stripe cautions against treating them as an ordering oracle. [Stripe webhooks](https://docs.stripe.com/webhooks)
- GitHub records a delivery failure when its endpoint does not respond in time and documents manual or user-implemented redelivery of failed attempts. Its policy does not support generalizing Stripe's automatic retry behavior to GitHub. [GitHub failed-delivery handling](https://docs.github.com/en/webhooks/using-webhooks/handling-failed-webhook-deliveries)

## Report audit

| Report | What the source supports | Revision and fix evidence |
| --- | --- | --- |
| [Open SaaS #748](https://github.com/wasp-lang/open-saas/issues/748) | Reporter describes a stale subscription state in a template test and an ordered control | Reporter identifies `d60ea0a` and cites `7a97e01` for a separate duplicate fix. The issue is closed as a duplicate of [#737](https://github.com/wasp-lang/open-saas/issues/737), with candidate fix commits referenced in the thread. A validated fixed release range remains unknown. |
| [Rowset #462](https://github.com/LVTD-LLC/rowset/issues/462) | Report describes distinct ordering, deduplication and asynchronous handoff risks | Report links source at `51e90e3500a2048e72d79122927838a0f657fc9a`. Open in the checked issue metadata. Fixed revision and affected release range remain unknown. |
| [TicketTower #111](https://github.com/adammcgrogan/tickettower/issues/111) | Audit report describes stale billing state when application writes follow delivery order | Open in the checked issue metadata. The report proposes changes without an independently verified patch or affected release range. |
| [Dub #4659](https://github.com/dubinc/dub.link/issues/4659) | Report describes a stale subscription-plan update | Open in the checked issue metadata. Report links a contributor branch with proposed tests. A merged fix and release range remain unverified. |
| [NearYou #606](https://github.com/aditrioka/nearyou-id/issues/606) | Report concerns RevenueCat and describes stale subscription state and a downstream scheduling effect | [PR #601](https://github.com/aditrioka/nearyou-id/pull/601) merged as `55627e4` and describes a downstream guard. It tracks stale state under #606, which remained open in the checked metadata. A full fix and release range remain unknown. |

Issue verification confirms provenance and reported behavior, while provider documentation establishes the underlying delivery conditions. Multiple reports cover related billing logic and cannot be treated as an independent sample of incidents. Some defects depend on asynchronous processing or external provider reads, which the synchronous generic proof cannot model.

## Initial decision

**Promising, validate first.** Compare a synthetic HTTP service with two controlled defects and a corrected implementation. Use the same fixture bytes, state probe and reset for all cases. Test ordered delivery and assert an actual side-effect count and final revision. Replay the results against the two implementations. A business failure requires valid state showing a violated rule.

Alternative explanations include a broken starting fixture, an incorrect assertion and state leaking between cases. The ordered control, validated probe, successful reset and corrected control help distinguish these from the intended fault effects. A demo with known injected defects demonstrates detection and controls. A matched external-tool comparison and independent integration remain necessary evidence for an engineering advantage. [Competitive analysis](competitive-analysis.md)
