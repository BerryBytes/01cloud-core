# Contributing to 01cloud-core

Thanks for your interest in contributing to 01cloud-core.

## How to report bugs

1. Open a new issue in GitHub Issues.
2. Use the Bug Report template.
3. Include:
   - expected behavior
   - actual behavior
   - reproduction steps
   - logs/error messages
   - environment details (OS, Go version, Kubernetes version)

## How to suggest features

1. Open a new issue with the Feature Request template.
2. Describe:
   - the problem you are trying to solve
   - the proposed solution
   - alternatives considered
   - any impact on existing users/workflows

## Development environment setup

### Prerequisites

- Go 1.23+
- Docker
- kubectl
- pre-commit
- Trivy

### Setup steps

1. Fork and clone the repository.
2. Create a new branch from `develop`.
3. Copy [.env.sample](.env.sample) to `.env` and update values.
4. Install hooks:
   - `pre-commit install`
5. Validate your setup:
   - `pre-commit run --all-files`
   - `make test-dev`

## Branch naming conventions

Use concise branch names with one of these prefixes:

- `feat/<short-description>`
- `fix/<short-description>`
- `docs/<short-description>`
- `chore/<short-description>`
- `refactor/<short-description>`

Examples:

- `feat/rabbitmq-retry-policy`
- `fix/websocket-reconnect`

## Pull request process

1. Keep PRs focused and small.
2. Rebase on latest target branch before opening PR.
3. Fill out the pull request template completely.
4. Link related issues using keywords (`Closes #123`, `Fixes #456`).
5. Ensure CI is passing and all comments are addressed.

Before requesting review, run:

- `pre-commit run --all-files`
- `make test-dev`
- `make lint`

## Coding standards

- Follow idiomatic Go style and `gofmt` formatting.
- Prefer small, testable functions and explicit error handling.
- Avoid hardcoded secrets, tokens, and private URLs.
- Update docs when behavior/configuration changes.
- Use Conventional Commits (for example: `feat`, `fix`, `docs`, `chore`).

## Security and secrets

- Never commit credentials, API keys, tokens, or kubeconfigs.
- Keep `.env` local only. Use `.env.sample` for placeholders.
- Secret scanning is enforced via pre-commit hooks.

## Code of conduct

By participating in this project, you agree to follow [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
