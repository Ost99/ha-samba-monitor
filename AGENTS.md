## Confidentiality and access

- Only commit synthetic fixtures. Keep users, excerpts, logs and user data, exports, screenshots, credentials and private keys out of Git, PRs and comments.

## Engineering practice

1. **Think before coding.** State material assumptions. Explain meaningful trade-offs and recommend an approach. Ask when ambiguity affects contractual meaning, money, security, data integrity or architecture. Use existing conventions for routine reversible decisions.
2. **Keep it simple.** Solve the requested problem with readable, testable code. Avoid speculative abstractions. Handle failures at input, upload, PDF, OCR, model, API, database, job and notification boundaries. Avoid redundant handling of states already excluded by validated types.
3. **Keep changes focused.** Match existing style. Avoid unrelated formatting, cleanup and refactoring. Remove only code made unused by your change. Flag unrelated issues separately.
4. **Verify the goal.** For multi-step work, give a brief plan with a check for each step. Write tests first for pricing, eligibility, inheritance, deadlines, authorization and recurring activity generation. Reproduce bugs with a failing test before fixing them. Verify refactors before and after. Report actual checks and limitations.

## Git workflow

- Never force-push or delete `main`.
- Small documentation changes, typo fixes, comments, translation tweaks and non-behavioural tooling fixes may go directly to `main`.
- Use a short-lived branch and PR for everything else. Always use a PR for contractual logic, prices, deadlines, authorization, schemas, migrations, infrastructure, new dependencies and broad changes.
- Use `feat/<topic>`, `fix/<topic>`, `chore/<topic>`, `test/<topic>` or `docs/<topic>`. Use Conventional Commits, one logical change per commit and small, focused PRs.
- Before pushing, run applicable checks. 
- Exclude generated output and local environment files. A sanitized `.env.example` is allowed.
- Never include AI session links or confidential data in commits, PR descriptions or comments.

