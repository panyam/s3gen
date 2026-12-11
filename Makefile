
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

# devci runs this after a green run on the default branch, in a worktree detached at that
# commit. It tags the next patch version without a GitHub release; `dagbump publish` makes the
# release later. The flags are in dagbump's README, "Staged releases".
tag-next:
	go run github.com/panyam/devloop/cmd/dagbump@v0.8.8 release --next-patch --no-github-release --allow-lagging --branch $(LOCAL_CI_BRANCH)
