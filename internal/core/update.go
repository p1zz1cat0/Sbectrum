package core

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"

	"sbectrum/internal/storage"
)

const DefaultReleaseSource = "https://sbectrum.com"

// BuildVersion is set by the release build.
var BuildVersion = "dev"

const updateSchema = 1

// Keep the version and update JSON metadata used by existing consumers.
const updateManifest = `{"schema":1,"product":"sbectrum","artifacts":[{"id":"cli","source":"sbec","root":"bin","path":"sbec","type":"file","mode":493}],"owned_data":[]}`

type VersionInfo struct {
	Product        string          `json:"product"`
	Version        string          `json:"version"`
	Platform       string          `json:"platform"`
	ManifestSchema int             `json:"manifest_schema"`
	Manifest       json.RawMessage `json:"manifest"`
}

func CurrentVersion() VersionInfo {
	return VersionInfo{"sbectrum", BuildVersion, runtimePlatform(), updateSchema, json.RawMessage(updateManifest)}
}

type UpdatePlan struct {
	CurrentVersion string `json:"current_version"`
	TargetVersion  string `json:"target_version"`
	Platform       string `json:"platform"`
	Source         string `json:"source"`
	Path           string `json:"path"`
	executable     os.FileInfo
	checksum       string
}

func (plan UpdatePlan) MarshalJSON() ([]byte, error) {
	type summary UpdatePlan
	type action struct {
		Action string `json:"action"`
		ID     string `json:"id"`
		Path   string `json:"path"`
	}
	actions := []action{}
	if plan.Changed() {
		actions = append(actions, action{"replace", "cli", plan.Path})
	}
	return json.Marshal(struct {
		summary
		Schema     int             `json:"schema"`
		Operation  string          `json:"operation"`
		Home       string          `json:"home"`
		Manifest   json.RawMessage `json:"manifest"`
		Owners     json.RawMessage `json:"owners"`
		Purge      []string        `json:"purge"`
		ModifyPath bool            `json:"modify_path"`
		Actions    []action        `json:"actions"`
		Conflicts  []string        `json:"conflicts"`
	}{
		summary: summary(plan), Schema: updateSchema, Operation: "update",
		Home: filepath.Dir(filepath.Dir(plan.Path)), Manifest: json.RawMessage(updateManifest),
		Owners: json.RawMessage(`{"schema":1,"data":[]}`), Actions: actions, Conflicts: []string{},
	})
}

var releaseVersionPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$`)
var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func runtimePlatform() string {
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	return runtime.GOOS + "-" + arch
}
func updatePlatform() (string, error) {
	platform := runtimePlatform()
	nativeARM := false
	if runtime.GOOS == "darwin" && runtime.GOARCH == "amd64" {
		out, err := exec.Command("/usr/sbin/sysctl", "-n", "hw.optional.arm64").Output()
		if err == nil && strings.TrimSpace(string(out)) == "1" {
			nativeARM = true
		}
	}
	return selectupdatePlatform(platform, nativeARM)
}
func selectupdatePlatform(platform string, nativeARM bool) (string, error) {
	if platform == "darwin-x64" && nativeARM {
		platform = "darwin-arm64"
	}
	switch platform {
	case "darwin-arm64", "darwin-x64", "linux-arm64", "linux-x64":
		return platform, nil
	default:
		return "", fmt.Errorf("unsupported installation platform: %s", platform)
	}
}

func releaseSource(source string) (string, error) {
	u, err := url.Parse(source)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("release source must be an HTTPS base URL without credentials, query or fragment")
	}
	return strings.TrimRight(u.String(), "/"), nil
}
func updateHTTPClient() (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// Use the standard certificate override for isolated TLS release tests.
	if certFile := os.Getenv("SSL_CERT_FILE"); certFile != "" {
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		data, err := os.ReadFile(certFile)
		if err != nil {
			return nil, errors.New("cannot read SSL_CERT_FILE")
		}
		if !pool.AppendCertsFromPEM(data) {
			return nil, errors.New("SSL_CERT_FILE contains no certificates")
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &http.Client{Timeout: 2 * time.Minute, Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.User != nil {
			return errors.New("release redirect must use HTTPS without credentials")
		}
		if len(via) >= 5 {
			return errors.New("too many release redirects")
		}
		return nil
	}}, nil
}
func compareReleaseVersions(a, b string) (int, error) {
	if !releaseVersionPattern.MatchString(a) || !releaseVersionPattern.MatchString(b) {
		return 0, errors.New("cannot compare unknown release versions")
	}
	leftParts := strings.SplitN(strings.TrimPrefix(a, "v"), "-", 2)
	rightParts := strings.SplitN(strings.TrimPrefix(b, "v"), "-", 2)
	for i, part := range strings.Split(leftParts[0], ".") {
		left, _ := new(big.Int).SetString(part, 10)
		right, _ := new(big.Int).SetString(strings.Split(rightParts[0], ".")[i], 10)
		if order := left.Cmp(right); order != 0 {
			return order, nil
		}
	}
	if len(leftParts) == 1 && len(rightParts) == 1 {
		return 0, nil
	}
	if len(leftParts) == 1 {
		return 1, nil
	}
	if len(rightParts) == 1 {
		return -1, nil
	}
	left, right := strings.Split(leftParts[1], "."), strings.Split(rightParts[1], ".")
	for i := 0; i < len(left) && i < len(right); i++ {
		l, lok := new(big.Int).SetString(left[i], 10)
		r, rok := new(big.Int).SetString(right[i], 10)
		if lok && rok {
			if order := l.Cmp(r); order != 0 {
				return order, nil
			}
		} else if lok {
			return -1, nil
		} else if rok {
			return 1, nil
		} else if order := strings.Compare(left[i], right[i]); order != 0 {
			return order, nil
		}
	}
	if len(left) < len(right) {
		return -1, nil
	}
	if len(left) > len(right) {
		return 1, nil
	}
	return 0, nil
}

func fetchUpdate(client *http.Client, asset string, limit int64) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, asset, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "sbec-update/"+BuildVersion)
	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release request failed: HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("release response exceeds size limit")
	}
	return data, nil
}

// PrepareUpdate only accepts a release running from the shared CLI path.
func PrepareUpdate(source, version string) (UpdatePlan, error) {
	var plan UpdatePlan
	if !releaseVersionPattern.MatchString(BuildVersion) {
		return plan, errors.New("update requires an installed release of sbec")
	}
	home, err := globalConfigDir()
	if err != nil {
		return plan, err
	}
	bin := filepath.Join(home, "bin")
	for _, dir := range []string{home, bin} {
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() {
			return plan, errors.New("update requires a real shared CLI directory; use install.sh")
		}
	}
	bin, err = filepath.EvalSymlinks(bin)
	if err != nil {
		return plan, err
	}
	path := filepath.Join(bin, "sbec")
	running, err := os.Executable()
	if err != nil {
		return plan, err
	}
	running, err = filepath.EvalSymlinks(running)
	if err != nil || running != path {
		return plan, errors.New("update must run from the shared bin/sbec installed by install.sh")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return plan, errors.New("shared bin/sbec must be a regular file")
	}
	if source == "" {
		source = DefaultReleaseSource
	}
	source, err = releaseSource(source)
	if err != nil {
		return plan, err
	}
	platform, err := updatePlatform()
	if err != nil {
		return plan, err
	}
	client, err := updateHTTPClient()
	if err != nil {
		return plan, err
	}
	defer client.CloseIdleConnections()
	if version == "" {
		data, err := fetchUpdate(client, source+"/releases/stable.txt", 256)
		if err != nil {
			return plan, err
		}
		version = strings.TrimSpace(string(data))
		if !releaseVersionPattern.MatchString(version) || strings.Contains(version, "-") {
			return plan, errors.New("invalid stable release version")
		}
		order, _ := compareReleaseVersions(version, BuildVersion)
		if order < 0 {
			return plan, errors.New("stable release is older than the installed version; use --version to switch explicitly")
		}
		if order == 0 && platform == runtimePlatform() {
			version = BuildVersion
		}
	}
	if len(version) > 128 || !releaseVersionPattern.MatchString(version) {
		return plan, errors.New("invalid release version")
	}
	plan = UpdatePlan{CurrentVersion: BuildVersion, TargetVersion: version, Platform: platform, Source: source, Path: path, executable: info}
	if plan.Changed() {
		checksum, err := fetchUpdate(client, plan.assetURL()+".sha256", 128)
		if err != nil {
			return plan, err
		}
		plan.checksum = strings.TrimSpace(string(checksum))
		if !sha256Pattern.MatchString(plan.checksum) {
			return plan, errors.New("invalid release checksum")
		}
	}
	return plan, nil
}

func (plan UpdatePlan) Changed() bool {
	return plan.CurrentVersion != plan.TargetVersion || plan.Platform != runtimePlatform()
}

func (plan UpdatePlan) assetURL() string {
	return plan.Source + "/releases/" + plan.TargetVersion + "/" + plan.Platform + "/sbec"
}

func (plan UpdatePlan) Apply() error {
	client, err := updateHTTPClient()
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	binary, err := fetchUpdate(client, plan.assetURL(), 64<<20)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(binary)
	if len(binary) == 0 || hex.EncodeToString(hash[:]) != plan.checksum {
		return errors.New("release checksum mismatch")
	}
	dir, err := os.Open(filepath.Dir(plan.Path))
	if err != nil {
		return err
	}
	defer dir.Close()
	// Lock the directory so concurrent updates cannot replace a newer binary.
	if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	info, err := os.Lstat(plan.Path)
	if err != nil || !os.SameFile(plan.executable, info) {
		return errors.New("shared sbec changed during the update; run sbec update again")
	}
	return storage.WriteAtomic(plan.Path, binary, 0755)
}
