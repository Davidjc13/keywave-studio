PREFIX      ?= $(HOME)/.local
BINDIR      := $(PREFIX)/bin
APPDIR      := $(PREFIX)/share/applications
SYSTEMD_DIR := $(HOME)/.config/systemd/user
BINARY      := keywave-studio

.PHONY: all build install uninstall clean

all: build

build:
	CGO_ENABLED=1 go build -ldflags="-s -w" -o $(BINARY) .

install: build
	install -Dm755 $(BINARY) "$(BINDIR)/$(BINARY)"
	mkdir -p "$(APPDIR)" "$(SYSTEMD_DIR)"
	sed "s|@BINDIR@|$(BINDIR)|g" packaging/keywave-studio.desktop > "$(APPDIR)/keywave-studio.desktop"
	sed "s|@BINDIR@|$(BINDIR)|g" packaging/keywave-studio.service > "$(SYSTEMD_DIR)/keywave-studio.service"
	@if [ ! -f "$(SYSTEMD_DIR)/openrgb.service" ]; then \
		install -Dm644 packaging/openrgb.service "$(SYSTEMD_DIR)/openrgb.service"; \
	fi
	systemctl --user daemon-reload || true
	systemctl --user enable --now openrgb.service keywave-studio.service || true

uninstall:
	systemctl --user disable --now keywave-studio.service || true
	rm -f "$(BINDIR)/$(BINARY)" "$(APPDIR)/keywave-studio.desktop" "$(SYSTEMD_DIR)/keywave-studio.service"
	systemctl --user daemon-reload || true

clean:
	rm -f $(BINARY)
