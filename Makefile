PREFIX      ?= $(HOME)/.local
BINDIR      := $(PREFIX)/bin
APPDIR      := $(PREFIX)/share/applications
SYSTEMD_DIR := $(HOME)/.config/systemd/user

BUILD_DIR   := bin
DIST_DIR    := dist
BINARY      := keywave-studio
CMD_PKG     := ./cmd/keywave-studio

.PHONY: all build build-linux build-windows build-windows-installer build-all test install uninstall clean

all: build

build: build-linux

build-linux:
	mkdir -p $(BUILD_DIR)
	CGO_ENABLED=1 GOOS=linux go build -tags novulkan -trimpath -ldflags="-s -w" -o $(BUILD_DIR)/$(BINARY) $(CMD_PKG)

build-windows:
	mkdir -p $(DIST_DIR)
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o $(DIST_DIR)/keywave-studio-windows-amd64.exe $(CMD_PKG)

build-windows-installer: build-windows
	mkdir -p cmd/keywave-installer/payload
	cp -f $(DIST_DIR)/keywave-studio-windows-amd64.exe cmd/keywave-installer/payload/keywave-studio.exe
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags installer -trimpath -ldflags="-s -w -H=windowsgui" -o $(DIST_DIR)/KeyWave-Studio-Setup-amd64.exe ./cmd/keywave-installer
	rm -rf cmd/keywave-installer/payload

build-all: build-linux build-windows-installer
	mkdir -p $(DIST_DIR)
	cp -f $(BUILD_DIR)/$(BINARY) $(DIST_DIR)/keywave-studio-linux-amd64

test:
	go test -tags novulkan ./...

install: build-linux
	install -Dm755 $(BUILD_DIR)/$(BINARY) "$(BINDIR)/$(BINARY)"
	mkdir -p "$(APPDIR)" "$(SYSTEMD_DIR)"
	sed "s|@BINDIR@|$(BINDIR)|g" packaging/linux/desktop/keywave-studio.desktop > "$(APPDIR)/keywave-studio.desktop"
	sed "s|@BINDIR@|$(BINDIR)|g" packaging/linux/systemd/keywave-studio.service > "$(SYSTEMD_DIR)/keywave-studio.service"
	@if [ ! -f "$(SYSTEMD_DIR)/openrgb.service" ]; then \
		install -Dm644 packaging/linux/systemd/openrgb.service "$(SYSTEMD_DIR)/openrgb.service"; \
	fi
	systemctl --user daemon-reload || true
	systemctl --user enable --now openrgb.service keywave-studio.service || true
	systemctl --user restart keywave-studio.service || true

uninstall:
	systemctl --user disable --now keywave-studio.service || true
	rm -f "$(BINDIR)/$(BINARY)" "$(APPDIR)/keywave-studio.desktop" "$(SYSTEMD_DIR)/keywave-studio.service"
	systemctl --user daemon-reload || true

clean:
	rm -rf $(BUILD_DIR)/ $(DIST_DIR)/ $(BINARY)
