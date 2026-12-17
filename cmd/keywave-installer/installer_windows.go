//go:build windows

package main

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"
)

const (
	defaultOpenRGBZipURL = "https://openrgb.org/releases/release_0.9/OpenRGB_0.9_Windows_64_b5f46e3.zip"
	uninstallRegPath     = `Software\Microsoft\Windows\CurrentVersion\Uninstall\KeyWaveStudio`
	runRegPath           = `Software\Microsoft\Windows\CurrentVersion\Run`
)

type InstallOptions struct {
	InstallOpenRGB  bool
	EnableAutostart bool
	DesktopShortcut bool
	LaunchAfter     bool
}

func keywaveInstallDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "KeyWaveStudio")
}

func openRGBInstallDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "OpenRGB")
}

func FindOpenRGB() string {
	if p, err := exec.LookPath("OpenRGB.exe"); err == nil {
		return p
	}
	localProgs := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")
	candidates := []string{
		filepath.Join(localProgs, "OpenRGB", "OpenRGB.exe"),
		filepath.Join(localProgs, "OpenRGB", "OpenRGB Windows 64-bit", "OpenRGB.exe"),
		filepath.Join(localProgs, "KeyWaveStudio", "OpenRGB", "OpenRGB.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "OpenRGB", "OpenRGB.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "OpenRGB", "OpenRGB.exe"),
		`C:\OpenRGB\OpenRGB.exe`,
	}
	for _, c := range candidates {
		if c != "" {
			if _, err := os.Stat(c); err == nil {
				return c
			}
		}
	}
	return ""
}

func runHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

func startHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func resolveOpenRGBZipURL() string {
	cl := &http.Client{Timeout: 12 * time.Second}
	resp, err := cl.Get("https://openrgb.org/releases.html")
	if err != nil {
		return defaultOpenRGBZipURL
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return defaultOpenRGBZipURL
	}
	re := regexp.MustCompile(`(https?://[^\s"'<>]+OpenRGB[^\s"'<>]*Windows_64[^\s"'<>]*\.zip|releases/[^\s"'<>]+OpenRGB[^\s"'<>]*Windows_64[^\s"'<>]*\.zip)`)
	if m := re.FindString(string(body)); m != "" {
		if !strings.HasPrefix(m, "http://") && !strings.HasPrefix(m, "https://") {
			return "https://openrgb.org/" + strings.TrimPrefix(m, "/")
		}
		return m
	}
	return defaultOpenRGBZipURL
}

func installOpenRGBServer(logFn func(string), progressFn func(float32)) (string, error) {
	if existing := FindOpenRGB(); existing != "" {
		logFn("Found existing OpenRGB at " + existing)
		return existing, nil
	}

	// 1. Try winget first (built into Windows 10/11)
	if _, err := exec.LookPath("winget.exe"); err == nil {
		logFn("Installing OpenRGB SDK Server via winget...")
		progressFn(0.40)
		if err := runHidden("winget.exe", "install",
			"--id", "CalcProgrammer1.OpenRGB",
			"--exact", "--silent",
			"--accept-package-agreements",
			"--accept-source-agreements",
		); err == nil {
			if found := FindOpenRGB(); found != "" {
				logFn("OpenRGB installed via winget: " + found)
				progressFn(0.75)
				return found, nil
			}
		}
		logFn("winget did not locate OpenRGB.exe; downloading official Windows 64-bit ZIP...")
	}

	// 2. Fallback: download & extract official OpenRGB Windows 64-bit portable ZIP
	zipURL := resolveOpenRGBZipURL()
	logFn("Downloading " + zipURL)
	progressFn(0.45)

	cl := &http.Client{Timeout: 5 * time.Minute}
	resp, err := cl.Get(zipURL)
	if err != nil {
		return "", fmt.Errorf("download OpenRGB: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download OpenRGB HTTP %d", resp.StatusCode)
	}

	tmpZip := filepath.Join(os.TempDir(), "keywave-openrgb-win64.zip")
	f, err := os.Create(tmpZip)
	if err != nil {
		return "", err
	}
	var written int64
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = f.Close()
				return "", werr
			}
			written += int64(n)
			if resp.ContentLength > 0 {
				frac := float32(written) / float32(resp.ContentLength)
				progressFn(0.45 + frac*0.25)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = f.Close()
			return "", rerr
		}
	}
	_ = f.Close()
	defer os.Remove(tmpZip)

	logFn("Extracting OpenRGB SDK Server...")
	progressFn(0.72)

	zr, err := zip.OpenReader(tmpZip)
	if err != nil {
		return "", fmt.Errorf("open OpenRGB zip: %w", err)
	}
	defer zr.Close()

	// Find inner prefix containing OpenRGB.exe so we flatten cleanly into %LOCALAPPDATA%\Programs\OpenRGB
	stripPrefix := ""
	for _, zf := range zr.File {
		if strings.EqualFold(filepath.Base(zf.Name), "OpenRGB.exe") {
			dir := filepath.Dir(zf.Name)
			if dir != "." && dir != "" {
				stripPrefix = filepath.ToSlash(dir) + "/"
			}
			break
		}
	}

	destDir := openRGBInstallDir()
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}

	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
	for _, zf := range zr.File {
		rel := filepath.ToSlash(zf.Name)
		if stripPrefix != "" {
			if !strings.HasPrefix(rel, stripPrefix) {
				continue
			}
			rel = strings.TrimPrefix(rel, stripPrefix)
		}
		if rel == "" || strings.HasSuffix(rel, "/") {
			continue
		}
		target := filepath.Join(destDir, filepath.FromSlash(rel))
		if !strings.HasPrefix(filepath.Clean(target), cleanDest) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		rc, err := zf.Open()
		if err != nil {
			return "", err
		}
		out, err := os.Create(target)
		if err != nil {
			_ = rc.Close()
			return "", err
		}
		_, copyErr := io.Copy(out, rc)
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return "", copyErr
		}
	}

	orgbExe := filepath.Join(destDir, "OpenRGB.exe")
	if _, err := os.Stat(orgbExe); err != nil {
		return "", fmt.Errorf("OpenRGB.exe not found after extraction")
	}
	logFn("Installed OpenRGB SDK Server to " + orgbExe)
	progressFn(0.78)
	return orgbExe, nil
}

func createShortcut(lnkPath, targetExe, args, workDir, desc string) error {
	ps := fmt.Sprintf(
		`$s=(New-Object -ComObject WScript.Shell).CreateShortcut('%s');$s.TargetPath='%s';$s.Arguments='%s';$s.WorkingDirectory='%s';$s.Description='%s';$s.Save()`,
		escapePS(lnkPath), escapePS(targetExe), escapePS(args), escapePS(workDir), escapePS(desc),
	)
	return runHidden("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", ps)
}

func escapePS(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func InstallAll(opts InstallOptions, logFn func(string), progressFn func(float32)) error {
	if len(embeddedStudioExe) == 0 {
		return fmt.Errorf("installer payload missing — rebuild with: make build-windows-installer")
	}

	installDir := keywaveInstallDir()
	targetExe := filepath.Join(installDir, "keywave-studio.exe")
	uninstExe := filepath.Join(installDir, "uninstall.exe")

	progressFn(0.08)
	logFn("Preparing installation directory: " + installDir)
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return err
	}

	// Stop existing KeyWave daemon if running so we can overwrite keywave-studio.exe cleanly
	if _, err := os.Stat(targetExe); err == nil {
		logFn("Stopping existing KeyWave Studio daemon...")
		_ = runHidden(targetExe, "--stop")
		time.Sleep(300 * time.Millisecond)
	}

	progressFn(0.20)
	logFn("Installing keywave-studio.exe...")
	if err := os.WriteFile(targetExe, embeddedStudioExe, 0o755); err != nil {
		return fmt.Errorf("write keywave-studio.exe: %w", err)
	}

	// Copy installer itself as uninstall.exe for Windows Apps & Features
	if selfExe, err := os.Executable(); err == nil {
		if data, err := os.ReadFile(selfExe); err == nil {
			_ = os.WriteFile(uninstExe, data, 0o755)
		}
	}

	progressFn(0.32)
	var orgbExe string
	if opts.InstallOpenRGB {
		var err error
		orgbExe, err = installOpenRGBServer(logFn, progressFn)
		if err != nil {
			logFn("Warning: OpenRGB auto-install failed (" + err.Error() + "). You can install OpenRGB manually from https://openrgb.org.")
		}
	} else {
		orgbExe = FindOpenRGB()
	}

	progressFn(0.82)
	logFn("Creating Start Menu shortcuts...")
	startMenuDir := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs")
	_ = createShortcut(
		filepath.Join(startMenuDir, "KeyWave Studio.lnk"),
		targetExe, "", installDir,
		"KeyWave Studio — Pure-Go OpenRGB & Music Spectrum Studio",
	)
	if opts.DesktopShortcut {
		desktopDir := filepath.Join(os.Getenv("USERPROFILE"), "Desktop")
		_ = createShortcut(
			filepath.Join(desktopDir, "KeyWave Studio.lnk"),
			targetExe, "", installDir,
			"KeyWave Studio — Pure-Go OpenRGB & Music Spectrum Studio",
		)
	}

	progressFn(0.88)
	if opts.EnableAutostart {
		logFn("Configuring Windows Login Autostart (OpenRGB Server + KeyWave Daemon)...")
		if k, _, err := registry.CreateKey(registry.CURRENT_USER, runRegPath, registry.SET_VALUE); err == nil {
			if orgbExe != "" {
				_ = k.SetStringValue("OpenRGBServer", fmt.Sprintf(`"%s" --server --startminimized`, orgbExe))
			}
			_ = k.SetStringValue("KeyWaveStudioDaemon", fmt.Sprintf(`"%s" --daemon`, targetExe))
			_ = k.Close()
		}
	}

	progressFn(0.93)
	logFn("Registering Windows Apps & Features uninstaller...")
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallRegPath, registry.SET_VALUE); err == nil {
		_ = k.SetStringValue("DisplayName", "KeyWave Studio")
		_ = k.SetStringValue("Publisher", "KeyWave Studio")
		_ = k.SetStringValue("DisplayIcon", targetExe)
		_ = k.SetStringValue("InstallLocation", installDir)
		_ = k.SetStringValue("UninstallString", fmt.Sprintf(`"%s" --uninstall`, uninstExe))
		_ = k.SetDWordValue("NoModify", 1)
		_ = k.SetDWordValue("NoRepair", 1)
		_ = k.Close()
	}

	if opts.LaunchAfter {
		logFn("Starting OpenRGB SDK Server & KeyWave Studio...")
		if orgbExe != "" {
			_ = startHidden(orgbExe, "--server", "--startminimized")
			time.Sleep(600 * time.Millisecond)
		}
		_ = startHidden(targetExe)
	}

	progressFn(1.0)
	logFn("Installation complete!")
	return nil
}

func UninstallAll(logFn func(string)) error {
	installDir := keywaveInstallDir()
	targetExe := filepath.Join(installDir, "keywave-studio.exe")
	if _, err := os.Stat(targetExe); err == nil {
		logFn("Stopping KeyWave Studio daemon...")
		_ = runHidden(targetExe, "--stop")
		time.Sleep(300 * time.Millisecond)
	}

	if k, err := registry.OpenKey(registry.CURRENT_USER, runRegPath, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue("KeyWaveStudioDaemon")
		_ = k.DeleteValue("OpenRGBServer")
		_ = k.Close()
	}
	_ = registry.DeleteKey(registry.CURRENT_USER, uninstallRegPath)

	startMenuLnk := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "KeyWave Studio.lnk")
	desktopLnk := filepath.Join(os.Getenv("USERPROFILE"), "Desktop", "KeyWave Studio.lnk")
	_ = os.Remove(startMenuLnk)
	_ = os.Remove(desktopLnk)
	_ = os.Remove(targetExe)

	logFn("KeyWave Studio has been uninstalled.")
	return nil
}
