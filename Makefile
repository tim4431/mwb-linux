.PHONY: build install uninstall tray install-tray uninstall-tray clean test fmt lint check bump

SYSTEMD_USER_DIR := $(HOME)/.config/systemd/user
APPLICATIONS_DIR := $(HOME)/.local/share/applications
AUTOSTART_DIR := $(HOME)/.config/autostart

build:
	go build -o mwb ./cmd/mwb

install: build
	install -D mwb $(HOME)/go/bin/mwb
	install -d $(SYSTEMD_USER_DIR)
	install -m 644 mwb.service $(SYSTEMD_USER_DIR)/mwb.service
	systemctl --user daemon-reload
	@echo ""
	@echo "Installed. To start:"
	@echo "  systemctl --user enable --now mwb"
	@echo ""
	@echo "View logs:"
	@echo "  journalctl --user -u mwb -f"

uninstall:
	systemctl --user disable --now mwb || true
	rm -f $(SYSTEMD_USER_DIR)/mwb.service
	rm -f $(HOME)/go/bin/mwb
	systemctl --user daemon-reload

tray:
	go build -o mwb-tray ./cmd/mwb-tray

# Per-user, like `make install`: the binary goes beside mwb in ~/go/bin, with an
# app-grid entry and a login autostart entry. Exec gets an absolute path
# because ~/go/bin is usually not on the desktop session's PATH.
install-tray: tray
	install -D mwb-tray $(HOME)/go/bin/mwb-tray
	install -d $(APPLICATIONS_DIR) $(AUTOSTART_DIR)
	sed -e '/^#/d' -e 's|^Exec=.*|Exec=$(HOME)/go/bin/mwb-tray|' packaging/mwb-tray.desktop > $(APPLICATIONS_DIR)/mwb-tray.desktop
	install -m 644 $(APPLICATIONS_DIR)/mwb-tray.desktop $(AUTOSTART_DIR)/mwb-tray.desktop
	@echo ""
	@echo "Installed. The tray icon starts at your next login. To start it now,"
	@echo "open \"Mouse Without Borders\" from the app grid."

uninstall-tray:
	pkill -x mwb-tray || true
	rm -f $(HOME)/go/bin/mwb-tray $(APPLICATIONS_DIR)/mwb-tray.desktop $(AUTOSTART_DIR)/mwb-tray.desktop

clean:
	rm -f mwb mwb-tray

test:
	go test ./...

fmt:
	gofmt -w .

lint:
	golangci-lint run

check: fmt lint test

bump: ## generate a new version with svu
	@$(MAKE) build
	@$(MAKE) test
	@$(MAKE) fmt
	$(MAKE) lint
	@if [ -n "$$(git status --porcelain)" ]; then \
		echo "Working directory is not clean. Please commit or stash changes before bumping version."; \
		exit 1; \
	fi
	@echo "Creating new tag..."
	@version=$$(svu next); \
		git tag -a $$version -m "Version $$version"; \
		echo "Tagged version $$version"; \
		echo "Pushing tag $$version to origin..."; \
		git push origin $$version

