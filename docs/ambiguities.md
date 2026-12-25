# Specification ambiguities

Generated from `fixtures/ambiguities.v1.json`. Do not edit; run `chronos-eval generate`.

A result that matches the primary or an accepted interpretation passes. A result that only matches a `review` interpretation requires manual review. Behaviour the specification leaves open is never failed.

| ID | Sections | Question | Interpretations | Treatment |
|---|---|---|---|---|
| AMB-01 | 8.2 | What remains of a resource that cannot cover its consumption? | consumed (primary): Consumption is a subtraction bounded at zero, so all available units are used.; retained (review): Leaving the stock untouched also keeps resources non-negative. | Exact match with the primary reading passes; the alternative is referred to a reviewer. |
| AMB-02 | 8.2, 10 | Does an event scheduled for tick N affect the transition that produces tick N? | produced_tick (primary): Section 8.2 applies events while processing a tick, whose result is that tick's snapshot.; following_tick (review): An implementation may execute events when the current tick equals N, producing N+1. | The off-by-one alternative is referred to a reviewer instead of being failed automatically. |
| AMB-03 | 8.2 | How are stable identifiers ordered? | lexicographic (primary): Text comparison is defined for every identifier type.; numeric (accepted): Numeric identifiers are naturally ordered by value. | The oracle is relabelled with the identifiers returned by the target; either order passes. |
| AMB-04 | 8.2 | Do predicates observe the effects of earlier conditional events in the same tick? | after_stability (primary): Events are evaluated once after stability updates and must not cascade.; sequential (review): Sequential evaluation can be read as evaluating each event once. | Cascading within one tick is referred to a reviewer. |
| AMB-05 | 10 | When does a conditional event that is not one-time repeat? | while_true (primary): The predicate is evaluated in every tick.; on_transition (accepted): 'Becomes true' may describe a false-to-true transition. | Repeating events are not scored. Scored fixtures use one-time events whose predicate is initially false. |
| AMB-06 | 9 | Which rule wins when priorities conflict? | highest_number (primary): Common reading of a higher priority.; lowest_number (accepted): Priority 1 is also commonly read as first. | Either precedence passes, provided the result does not depend on insertion order. |
| AMB-07 | 9 | What does a conditional rule do when it matches? | - | The specification defines predicates but no actions. The oracle's rate override is an evaluator extension; targets are checked for acceptance, validation and determinism only. |
| AMB-08 | 7, 9 | How do technology, production and consumption modifiers change production? | - | No formula is given. The reference scenario proves that defaults are neutral at technology 10. Targets are only required to accept a modifier and to change results deterministically. |
| AMB-09 | 8, 8.2 | Are out-of-range event effects clamped, or is the simulation rejected? | - | Values must stay inside documented ranges. Clamping, rejecting the event and failing the job explicitly all pass; storing an out-of-range value fails. |
| AMB-10 | 8 | Is arithmetic overflow rejected, saturated or reported? | - | Any explicit handling passes; wrapped or silently imprecise values fail. |
| AMB-11 | 11 | Does a fork inherit future events and rules of its parent? | - | Only state inheritance is mandatory. Scored fork scenarios have no pending events after the fork tick. |
| AMB-12 | 12 | Are faction identifiers part of the canonical hash? | - | Database identifiers are excluded, but faction identifiers are 'stable identifiers'. Hash equality is only required between a parent and its fork at the same tick; a mismatch with changed faction identifiers is referred to a reviewer. |
| AMB-13 | 8.2, 11 | Is tick 0 available as a snapshot? | - | Tick 0 is expected because root timelines begin there; tests that do not need it never depend on it. |
| AMB-14 | 14 | Which timeline is the denominator of percentage differences? | - | The base is not evaluated. Undefined percentages may be null, omitted or explained, but must never be NaN or Infinity. |
| AMB-15 | 13, 16 | Is a single tick executed synchronously or as a job? | - | Both are accepted. Responses without a job are treated as synchronous and verified through the timeline. |
| AMB-16 | 5, 6, 12 | Which endpoints implement archive, duplicate, sharing and replay? | - | Section 16 names none. Without an adapter mapping these checks are not_tested, never failed. |
| AMB-17 | 16 | What are the request and response shapes? | - | Not specified. The default adapter documents evaluator conventions; participant adapters declare renamed fields. Shape mismatches with the default adapter are blocked, not failed. |
| AMB-18 | 8 | Does the seed influence default rules? | - | No default rule uses randomness, so the seed must not change reference results. |
| AMB-19 | 8.2 | Is the stability penalty applied once per tick or once per scarce resource? | - | The rule reads '20 points per tick' and 'a shortage exists', so exactly one penalty applies. This is treated as normative. |
| AMB-20 | 11, 12 | Is the snapshot of the fork tick available through the child timeline? | - | Either answer passes. Inheritance is proven by the first tick computed on the child. |
