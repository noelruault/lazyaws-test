# lazydocker-tui handoff ledger

Reviewer index — each block summarizes one shipped ticket for fast audit. Reviewer reads this FIRST to understand intent, then verifies every claim against the diff (claim-vs-diff mismatches are the highest-signal findings).

### s5-secrets-parity-mediumd (a0e1950)
meant: rotation configuration edit per contract §2.15 MEDIUM parity — schedule future rotation (distinct from immediate rotate trigger already in HIGH). New apps/aws method wrapping secretsmanager RotateSecret with RotateImmediately:false. UI chains two prompts (Lambda ARN, interval days 1-1000) into one confirmation panel on the `m` menu.
did: apps/aws/secrets.go Client.ConfigureSecretRotation (wraps RotateSecret API); ui/secrets_actions.go handleSecretsEditRotation wired to menu; parseSecretsRotationDays validator for 1-1000 day range. Hooked into existing secrets_actions.go pattern (WithWaitingStatus, confirmation-gated, gen-checked). Tests: backend nil-client guard + UI parseSecretsRotationDays bounds.
deviations: none
verified: make lint test (go vet + gofmt + go test ./...) exit 0

### s6-attribution (d761a4d)
meant: attribution per contract §2.2 — README Credits section crediting lazydocker by Jesse Duffield + ACKNOWLEDGMENTS.md carrying lazydocker's full MIT license text with copyright line.
did: README.md +Credits section linking to lazydocker repo and noting MIT license; new ACKNOWLEDGMENTS.md file with full MIT license text from upstream (copyright © 2018 Jesse Duffield).
deviations: none
verified: make lint test (go vet + gofmt + go test ./...) exit 0
