# Browser evidence checklist

Record these fields for browser-dependent conclusions:

- top-level URL and origin;
- frame URL and origin, if different;
- source of attacker-controlled data;
- transformation and DOM/browser sink;
- relevant CSP, CORS, sandbox, cookie, and storage state;
- exact visible or script-observable effect;
- matched non-executing or cross-origin control;
- browser tool-call and captured traffic identifiers.

Raw HTTP can establish response content but cannot by itself prove DOM
execution, same-origin access, cookie attachment, preflight enforcement, or
whether a response is exposed to script. Use browser automation when one of
those properties is decisive.
