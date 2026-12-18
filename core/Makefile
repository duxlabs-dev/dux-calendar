BINARY_NAME=dcal
SOURCE_DIR=cmd/dcal
BUILD_DIR=bin
SHELL_SRC=../quickshell
EMBED_DIR=internal/shellembed/dist
COMPLETIONS_DIR=$(BUILD_DIR)/completions
PREFIX ?= /usr/local
INSTALL_DIR=$(PREFIX)/bin
BASHCOMP_DIR=$(PREFIX)/share/bash-completion/completions
ZSHCOMP_DIR=$(PREFIX)/share/zsh/site-functions
FISHCOMP_DIR=$(PREFIX)/share/fish/vendor_completions.d

GO=go

BASE_VERSION=$(or $(shell git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//'),0.0.0)
COMMIT_COUNT=$(shell git rev-list --count HEAD 2>/dev/null || echo "0")
COMMIT_HASH=$(shell git rev-parse --short=8 HEAD 2>/dev/null || echo "unknown")
VERSION?=$(BASE_VERSION)+git$(COMMIT_COUNT).$(COMMIT_HASH)
BUILD_TIME?=$(shell date -u '+%Y-%m-%d_%H:%M:%S')
COMMIT?=$(COMMIT_HASH)

BUILD_LDFLAGS=-ldflags='-s -w -X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.Commit=$(COMMIT)'

.PHONY: all build dev qtruntime clean-qtruntime sync-shell completions install install-completions uninstall clean test cover fmt vet deps generate migrate migrate-checksum mocks help

all: build completions

# QTRUNTIME=1 builds the quickshell runtime from the dux-qt-runtime submodule and embeds it in dcal as libdux-qt-runtime.so,
# which `dcal qs` dlopens. With the default QTRUNTIME=0, `dcal qs` dlopens an installed libdux-qt-runtime.so.0
# (next to dcal or in the system library dirs, e.g. a dux-qt-runtime package).
QTRUNTIME ?= $(or $(QTBASE),0)
QTRUNTIME_SRC ?= ../dux-qt-runtime
QTRUNTIME_BUILD ?= build/dux-qt-runtime
QTRUNTIME_LIB = $(QTRUNTIME_BUILD)/src/libdux-qt-runtime.so.0
QTRUNTIME_EMBED_DIR = internal/qtruntimeembed/lib
# The crash handler needs cpptrace, so it is built only where cpptrace is installed.
QTRUNTIME_CRASH ?= $(if $(wildcard /usr/lib*/cmake/cpptrace /usr/lib/*/cmake/cpptrace /usr/local/lib*/cmake/cpptrace),ON,OFF)
ifeq ($(QTRUNTIME),0)
QTRUNTIME_DEP =
QTRUNTIME_TAG =
else
QTRUNTIME_DEP = qtruntime
QTRUNTIME_TAG = withqtruntime
endif

qtruntime:
	@test -f $(QTRUNTIME_SRC)/CMakeLists.txt || { echo "dux-qt-runtime missing: run git submodule update --init"; exit 1; }
	@cmake -S $(QTRUNTIME_SRC) -B $(QTRUNTIME_BUILD) -GNinja -DCMAKE_BUILD_TYPE=Release -DDUX_QT_BASE_COMPAT=OFF -DCRASH_HANDLER=$(QTRUNTIME_CRASH) \
		-DDISTRIBUTOR=$(BINARY_NAME)-source -DGIT_REVISION=$$(git -C $(QTRUNTIME_SRC) rev-parse --short=8 HEAD 2>/dev/null || echo unknown)
	cmake --build $(QTRUNTIME_BUILD)
	@mkdir -p $(QTRUNTIME_EMBED_DIR)
	@strip --strip-unneeded -o $(QTRUNTIME_EMBED_DIR)/libdux-qt-runtime.so.0 $(QTRUNTIME_LIB)
	@sha256sum $(QTRUNTIME_EMBED_DIR)/libdux-qt-runtime.so.0 | cut -c1-16 > $(QTRUNTIME_EMBED_DIR)/.dankrev

clean-qtruntime:
	@rm -rf $(QTRUNTIME_BUILD)

# Copy the quickshell UI into the embed dir (gitignored) so tagged builds
# can bake it into the binary. Dev-only files are stripped. tar -h dereferences
# the DCommon submodule symlink; go:embed rejects symlinks. .qmlls.ini is
# excluded at copy time: it's a symlink into the quickshell runtime VFS and
# dereferencing it fails whenever the shell isn't running.
sync-shell:
	@test -f $(SHELL_SRC)/DCommon/Widgets/DIcon.qml || { echo "DCommon missing: run git submodule update --init"; exit 1; }
	@rm -rf $(EMBED_DIR)
	@mkdir -p $(EMBED_DIR)
	@tar -C $(SHELL_SRC) --exclude=.qmlls.ini -chf - . | tar -C $(EMBED_DIR) -xf -
	@rm -rf $(EMBED_DIR)/scripts $(EMBED_DIR)/.claude
	@rm -f $(EMBED_DIR)/translations/extract_translations.py

build: sync-shell $(QTRUNTIME_DEP)
	@echo "Building $(BINARY_NAME)..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 $(GO) build -tags 'withshell $(QTRUNTIME_TAG)' $(BUILD_LDFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME) ./$(SOURCE_DIR)
	@echo "Build complete: $(BUILD_DIR)/$(BINARY_NAME)"

dev: $(QTRUNTIME_DEP)
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 $(GO) build -tags '$(QTRUNTIME_TAG)' -o $(BUILD_DIR)/$(BINARY_NAME) ./$(SOURCE_DIR)

completions: build
	@mkdir -p $(COMPLETIONS_DIR)
	@$(BUILD_DIR)/$(BINARY_NAME) completion bash > $(COMPLETIONS_DIR)/$(BINARY_NAME)
	@$(BUILD_DIR)/$(BINARY_NAME) completion zsh > $(COMPLETIONS_DIR)/_$(BINARY_NAME)
	@$(BUILD_DIR)/$(BINARY_NAME) completion fish > $(COMPLETIONS_DIR)/$(BINARY_NAME).fish
	@$(BUILD_DIR)/$(BINARY_NAME) completion powershell > $(COMPLETIONS_DIR)/$(BINARY_NAME).ps1
	@echo "Completions written to $(COMPLETIONS_DIR)"

install: install-completions
	@install -D -m 755 $(BUILD_DIR)/$(BINARY_NAME) $(DESTDIR)$(INSTALL_DIR)/$(BINARY_NAME)

install-completions:
	@install -D -m 644 $(COMPLETIONS_DIR)/$(BINARY_NAME) $(DESTDIR)$(BASHCOMP_DIR)/$(BINARY_NAME)
	@install -D -m 644 $(COMPLETIONS_DIR)/_$(BINARY_NAME) $(DESTDIR)$(ZSHCOMP_DIR)/_$(BINARY_NAME)
	@install -D -m 644 $(COMPLETIONS_DIR)/$(BINARY_NAME).fish $(DESTDIR)$(FISHCOMP_DIR)/$(BINARY_NAME).fish

uninstall:
	@rm -f $(DESTDIR)$(INSTALL_DIR)/$(BINARY_NAME)
	@rm -f $(DESTDIR)$(BASHCOMP_DIR)/$(BINARY_NAME)
	@rm -f $(DESTDIR)$(ZSHCOMP_DIR)/_$(BINARY_NAME)
	@rm -f $(DESTDIR)$(FISHCOMP_DIR)/$(BINARY_NAME).fish

clean:
	@rm -rf $(BUILD_DIR) $(EMBED_DIR) $(QTRUNTIME_EMBED_DIR)

test:
	CGO_ENABLED=0 $(GO) test ./...

cover:
	CGO_ENABLED=0 $(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out

fmt:
	$(GO) fmt ./...

vet:
	CGO_ENABLED=0 $(GO) vet ./...

deps:
	$(GO) mod tidy
	$(GO) mod download

generate:
	$(GO) generate ./ent/...

# Create a versioned migration by diffing the Ent schema: make migrate name=add_foo
migrate:
	@if [ -z "$(name)" ]; then echo "usage: make migrate name=<migration_name>"; exit 1; fi
	$(GO) run -mod=mod ./ent/migrate/main.go -name=$(name)

# Rebuild ent/migrate/migrations/atlas.sum after editing a migration by hand.
migrate-checksum:
	$(GO) run -mod=mod ./ent/migrate/main.go -checksum

mocks:
	mockery

help:
	@echo "Targets: build dev qtruntime clean-qtruntime sync-shell completions install install-completions uninstall clean test cover fmt vet deps generate migrate migrate-checksum mocks"
	@echo "QTRUNTIME=1 embeds the dux-qt-runtime library from the submodule; by default dcal needs an installed dux-qt-runtime"
