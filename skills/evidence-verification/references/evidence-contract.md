# Evidence contract

Use this checklist before recording a fact or finding.

| Claim | Minimum support | Do not substitute |
|---|---|---|
| Service or route exists | Direct response, banner, or target read-back | A wordlist entry or documentation |
| Negative result | Bounded attempt, named technique, and observed failure mode | One timeout or one rejected payload |
| Vulnerability exists | Reproducible proof plus a matched baseline/control | Scanner severity, version matching, or model confidence |
| Browser impact | Browser-observed behavior with origin/frame context | Raw reflection or response headers alone |
| Goal complete | Observed evidence on the goal's intent lineage and any required lab oracle/count | A worker summary or lack of remaining ideas |

For every conclusion retain:

1. The exact target and operation.
2. The tool-call or traffic identifier when available.
3. The decisive output, response, or state change.
4. A baseline or negative control for vulnerability claims.
5. What remains untested or uncertain.

Classify direct observations as `observed`. Use `inferred` only for a useful
hypothesis that still needs proof. An inferred fact must never satisfy task
completion.
