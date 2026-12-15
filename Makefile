PREFIX      ?= $(HOME)/.local
BINDIR      := $(PREFIX)/bin
APPDIR      := $(PREFIX)/share/applications
SYSTEMD_DIR := $(HOME)/.config/systemd/user
BINARY      := keywave-studio

.PHONY: all build build-linux build-windows build-all install uninstall clean

all: build

build: build-linux

build-linux:
	CGO_ENABLED=1 GOOS=linux go build -ldflags="-s -w" -o $(BINARY) .

build-windows:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -H=windowsgui" -o dist/keywave-studio-windows-amd64.exe .

build-all: build-linux build-windows
	mkdir -p dist
	cp -f $(BINARY) dist/keywave-studio-linux-amd64

install: build-linux
	install -Dm755 $(BINARY) "$(BINDIR)/$(BINARY)"
	mkdir -p "$(APPDIR)" "$(SYSTEMD_DIR)"
	sed "s|@BINDIR@|$(BINDIR)|g" packaging/keywave-studio.desktop > "$(APPDIR)/keywave-studio.desktop"
	sed "s|@BINDIR@|$(BINDIR)|g" packaging/keywave-studio.service > "$(SYSTEMD_DIR)/keywave-studio.service"
	@if [ ! -f "$(SYSTEMD_DIR)/openrgb.service" ]; then \
		install -Dm644 packaging/openrgb.service "$(SYSTEMD_DIR)/openrgb.service"; \
	fi
	systemctl --user daemon-reload || true
	systemctl --user enable --now openrgb.service keywave-studio.service || true
	systemctl --user restart keywave-studio.service || true

uninstall:
	systemctl --user disable --now keywave-studio.service || true
	rm -f "$(BINDIR)/$(BINARY)" "$(APPDIR)/keywave-studio.desktop" "$(SYSTEMD_DIR)/keywave-studio.service"
	systemctl --user daemon-reload || true

clean:
	rm -rf $(BINARY) dist/
