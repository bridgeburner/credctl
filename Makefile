GO_PACKAGES := ./...
GO_FILES := $(shell find . -type f -name '*.go' -not -path './.git/*')
WORKFLOW_FILES := $(shell find .github/workflows -type f \( -name '*.yml' -o -name '*.yaml' \) 2>/dev/null)
PRE_COMMIT ?= pre-commit

.PHONY: fmt fmt-check test vet actionlint zizmor secrets-check lint check

fmt:
	gofmt -w $(GO_FILES)

fmt-check:
	@test -n "$(GO_FILES)" || { echo "no Go files found"; exit 0; }
	@files="$$(gofmt -l $(GO_FILES))"; \
	if [ -n "$$files" ]; then \
		echo "gofmt needed:"; \
		echo "$$files"; \
		exit 1; \
	fi

test:
	go test $(GO_PACKAGES)

vet:
	go vet $(GO_PACKAGES)

actionlint:
	@test -n "$(WORKFLOW_FILES)" || { echo "no GitHub Actions workflows found"; exit 0; }
	@if command -v actionlint >/dev/null 2>&1; then \
		actionlint $(WORKFLOW_FILES); \
	else \
		go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.9 $(WORKFLOW_FILES); \
	fi

zizmor:
	@if command -v zizmor >/dev/null 2>&1; then \
		zizmor --no-progress --offline .; \
	elif command -v uvx >/dev/null 2>&1; then \
		uvx --from zizmor==1.22.0 zizmor --no-progress --offline .; \
	else \
		echo "zizmor not found; install zizmor 1.22.0 or uvx"; \
		exit 127; \
	fi

secrets-check:
	$(PRE_COMMIT) run detect-secrets --all-files

lint: fmt-check vet actionlint zizmor

check: lint test
