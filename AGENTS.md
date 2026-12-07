# AGENTS.md

## Commit granularity

Keep commits small and focused. Split larger changes into logical commits by feature, module, or purpose so each commit is easy to review on its own. Keep closely related changes together, such as an implementation and its tests, and avoid bundling unrelated changes in the same commit.

## Commit messages

Use [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/) for new commits: `type(scope): summary` or `type: summary`. Do not rewrite existing history just to update commit messages.

- Use `feat` for a feature, `fix` for a bug fix, `docs` for documentation, `refactor` for behavior-preserving code changes, `test` for test-only changes, `build` for build or packaging changes, and `ci` for CI changes.
- The scope is optional. Add one when it helps identify the affected area, such as `cli`, `winget`, or `packaging`. There is no fixed scope list.
- Write a short English summary starting with a verb. Describe what changed; add a body to explain why when it is not obvious.
- Mark breaking changes with `!` before the colon or a `BREAKING CHANGE:` footer. Explain what users need to change.

Examples:

```text
docs: link to the WinGet package submission
ci(winget): verify the official package on Windows
build(packaging): add Homebrew and WinGet packaging
fix(cli): preserve quoted arguments
```
