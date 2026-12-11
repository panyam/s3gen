
test:
	go test -v ./...

CI_GROUPS := build

.PHONY: ci $(addprefix ci-,$(CI_GROUPS)) hooks prepush tag-next

ci: ## Run every CI group, the same commands GitHub's Go workflow runs
	@./scripts/ci.sh all

$(addprefix ci-,$(CI_GROUPS)): ## Run one CI group (scripts/ci.sh)
	@./scripts/ci.sh $(@:ci-%=%)

hooks: ## Install local-ci's pre-push hook, which runs make prepush, or make ci when the repo's CI_MODE is local
	@scripts/local-ci install-hook

prepush: ## What the pre-push hook runs while CI runs on GitHub: go vet
	@go vet ./...
