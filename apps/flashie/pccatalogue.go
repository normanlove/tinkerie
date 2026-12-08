package flashie

// PC (x86-64) operating systems for the "Write image" tab: the common Linux
// distributions, and Windows 10 / 11 straight from Microsoft. Nothing here is
// hard-wired to a version number: each list is worked out when the user opens
// it, from the distribution's own checksum file or release feed, so the
// "latest" entries stay current and every download is checked against the
// publisher's SHA-256.

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const pcTag = "x86"

var pcHTTP = &http.Client{Timeout: 25 * time.Second}

func pcGet(u string) ([]byte, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := pcHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s said %s", hostOf(u), resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 48<<20))
}

var (
	reSumGNU = regexp.MustCompile(`(?m)^([0-9a-fA-F]{64})\s+\*?(\S+)\s*$`)
	reSumBSD = regexp.MustCompile(`(?m)^SHA256 \((\S+)\) = ([0-9a-fA-F]{64})\s*$`)
)

// parseSums reads a SHA256SUMS-style file (GNU or BSD layout): name → hash.
func parseSums(b []byte) map[string]string {
	m := map[string]string{}
	for _, g := range reSumGNU.FindAllSubmatch(b, -1) {
		m[string(g[2])] = strings.ToLower(string(g[1]))
	}
	for _, g := range reSumBSD.FindAllSubmatch(b, -1) {
		m[string(g[1])] = strings.ToLower(string(g[2]))
	}
	return m
}

func sortedKeys(m map[string]string) []string {
	k := make([]string, 0, len(m))
	for n := range m {
		k = append(k, n)
	}
	sort.Strings(k)
	return k
}

func pcItem(name, desc, base, file, sha, site string) osItem {
	return osItem{Name: name, Description: desc, URL: base + file, DownloadSHA: sha, ExtractSHA: sha,
		Devices: []string{pcTag}, Website: site, Icon: ""}
}

// highestDir finds the largest "NN/" directory link in an Apache-style index.
var reDirNum = regexp.MustCompile(`href="(\d+(?:\.\d+)*)/"`)

func highestDir(index string) (string, error) {
	b, err := pcGet(index)
	if err != nil {
		return "", err
	}
	best, bestKey := "", []int{}
	for _, g := range reDirNum.FindAllSubmatch(b, -1) {
		v := string(g[1])
		var key []int
		for _, p := range strings.Split(v, ".") {
			n, _ := strconv.Atoi(p)
			key = append(key, n)
		}
		if cmpVer(key, bestKey) > 0 {
			best, bestKey = v, key
		}
	}
	if best == "" {
		return "", errors.New("no versions listed")
	}
	return best, nil
}

func cmpVer(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}

// ------------------------------------------------------------ the distros ---

type distro struct {
	name string
	get  func() ([]osItem, error)
}

func pickSums(base string, sums map[string]string, site string, want []struct{ Match, Name, Desc string }) []osItem {
	var out []osItem
	for _, w := range want {
		re := regexp.MustCompile(w.Match)
		for _, n := range sortedKeys(sums) {
			if re.MatchString(n) {
				out = append(out, pcItem(w.Name, w.Desc+" — "+n, base, n, sums[n], site))
				break
			}
		}
	}
	return out
}

type want = struct{ Match, Name, Desc string }

func getUbuntu() ([]osItem, error) {
	b, err := pcGet("https://changelogs.ubuntu.com/meta-release-lts")
	if err != nil {
		return nil, err
	}
	dist, ver := "", ""
	for _, blk := range strings.Split(string(b), "\n\n") {
		if !strings.Contains(blk, "Supported: 1") {
			continue
		}
		var d, v string
		for _, ln := range strings.Split(blk, "\n") {
			if s, ok := strings.CutPrefix(ln, "Dist: "); ok {
				d = strings.TrimSpace(s)
			}
			if s, ok := strings.CutPrefix(ln, "Version: "); ok {
				v = strings.TrimSpace(s)
			}
		}
		if d != "" {
			dist, ver = d, v // the last supported block is the newest
		}
	}
	if dist == "" {
		return nil, errors.New("couldn't find the current Ubuntu LTS")
	}
	base := "https://releases.ubuntu.com/" + dist + "/"
	sb, err := pcGet(base + "SHA256SUMS")
	if err != nil {
		return nil, err
	}
	return pickSums(base, parseSums(sb), "https://ubuntu.com/download", []want{
		{`-desktop-amd64\.iso$`, "Ubuntu Desktop " + ver, "The popular desktop (long-term support)"},
		{`-live-server-amd64\.iso$`, "Ubuntu Server " + ver, "Text-mode server installer (long-term support)"},
	}), nil
}

func getDebian() ([]osItem, error) {
	var out []osItem
	base := "https://cdimage.debian.org/debian-cd/current/amd64/iso-cd/"
	if b, err := pcGet(base + "SHA256SUMS"); err == nil {
		out = append(out, pickSums(base, parseSums(b), "https://www.debian.org/distrib/", []want{
			{`-amd64-netinst\.iso$`, "Debian (network install)", "Small installer, fetches the rest while installing"},
		})...)
	}
	lbase := "https://cdimage.debian.org/debian-cd/current-live/amd64/iso-hybrid/"
	if b, err := pcGet(lbase + "SHA256SUMS"); err == nil {
		s := parseSums(b)
		for _, de := range []string{"gnome", "kde", "xfce", "cinnamon", "mate", "lxde", "lxqt"} {
			out = append(out, pickSums(lbase, s, "https://www.debian.org/CD/live/", []want{
				{`^debian-live-.*-amd64-` + de + `\.iso$`, "Debian Live " + strings.ToUpper(de[:1]) + de[1:], "Try it without installing"},
			})...)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("Debian's server didn't answer")
	}
	return out, nil
}

func getFedora() ([]osItem, error) {
	b, err := pcGet("https://fedoraproject.org/releases.json")
	if err != nil {
		return nil, err
	}
	var rel []struct {
		Arch, Link, Version, Variant, Subvariant, Sha256, Size string
	}
	if err := json.Unmarshal(b, &rel); err != nil {
		return nil, err
	}
	latest := 0
	for _, r := range rel {
		if n, err := strconv.Atoi(r.Version); err == nil && n > latest && r.Arch == "x86_64" {
			latest = n
		}
	}
	var out []osItem
	for _, r := range rel {
		if r.Version != strconv.Itoa(latest) || r.Arch != "x86_64" || !strings.HasSuffix(r.Link, ".iso") || len(r.Sha256) != 64 {
			continue
		}
		name := ""
		switch {
		case r.Variant == "Workstation":
			name = "Fedora Workstation"
		case r.Variant == "Server" && strings.Contains(r.Link, "dvd"):
			name = "Fedora Server"
		case r.Variant == "KDE":
			name = "Fedora KDE Plasma"
		case r.Variant == "Spins":
			name = "Fedora " + strings.ReplaceAll(r.Subvariant, "_", " ")
		default:
			continue
		}
		it := pcItem(name+" "+r.Version, "Live / installer image — "+r.Link[strings.LastIndex(r.Link, "/")+1:], "", r.Link, strings.ToLower(r.Sha256), "https://fedoraproject.org/")
		if n, err := strconv.ParseInt(r.Size, 10, 64); err == nil {
			it.DownloadSize, it.ExtractSize = flexInt(n), flexInt(n)
		}
		out = append(out, it)
	}
	if len(out) == 0 {
		return nil, errors.New("no Fedora images found")
	}
	return out, nil
}

func getMint() ([]osItem, error) {
	idx := "https://mirrors.kernel.org/linuxmint/stable/"
	v, err := highestDir(idx)
	if err != nil {
		return nil, err
	}
	base := idx + v + "/"
	b, err := pcGet(base + "sha256sum.txt")
	if err != nil {
		return nil, err
	}
	s := parseSums(b)
	var out []osItem
	for _, ed := range []string{"cinnamon", "mate", "xfce"} {
		out = append(out, pickSums(base, s, "https://linuxmint.com/download.php", []want{
			{`^linuxmint-.*-` + ed + `-64bit\.iso$`, "Linux Mint " + v + " " + strings.ToUpper(ed[:1]) + ed[1:], "Friendly desktop, good for newcomers"},
		})...)
	}
	return out, nil
}

func getArch() ([]osItem, error) {
	base := "https://geo.mirror.pkgbuild.com/iso/latest/"
	b, err := pcGet(base + "sha256sums.txt")
	if err != nil {
		return nil, err
	}
	return pickSums(base, parseSums(b), "https://archlinux.org/download/", []want{
		{`^archlinux-x86_64\.iso$`, "Arch Linux", "Rolling release, build it yourself (command-line installer)"},
	}), nil
}

func getSuse() ([]osItem, error) {
	base := "https://download.opensuse.org/tumbleweed/iso/"
	var out []osItem
	for _, f := range []struct{ file, name, desc string }{
		{"openSUSE-Tumbleweed-DVD-x86_64-Current.iso", "openSUSE Tumbleweed (full)", "Rolling release, offline installer"},
		{"openSUSE-Tumbleweed-NET-x86_64-Current.iso", "openSUSE Tumbleweed (network)", "Rolling release, small installer"},
	} {
		b, err := pcGet(base + f.file + ".sha256")
		if err != nil {
			continue
		}
		if m := reSumGNU.FindSubmatch(b); m != nil {
			out = append(out, pcItem(f.name, f.desc, base, f.file, strings.ToLower(string(m[1])), "https://get.opensuse.org/"))
		}
	}
	if len(out) == 0 {
		return nil, errors.New("openSUSE's server didn't answer")
	}
	return out, nil
}

func getKali() ([]osItem, error) {
	base := "https://cdimage.kali.org/current/"
	b, err := pcGet(base + "SHA256SUMS")
	if err != nil {
		return nil, err
	}
	return pickSums(base, parseSums(b), "https://www.kali.org/get-kali/", []want{
		{`^kali-linux-.*-installer-amd64\.iso$`, "Kali Linux (installer)", "Security testing toolkit — only use it on systems you own or may test"},
		{`^kali-linux-.*-live-amd64\.iso$`, "Kali Linux (live)", "Security testing toolkit, runs without installing"},
	}), nil
}

func getEL(name, root, dirIndex, pre string) func() ([]osItem, error) {
	return func() ([]osItem, error) {
		v, err := highestDir(dirIndex)
		if err != nil {
			return nil, err
		}
		base := root + v + "/isos/x86_64/"
		b, err := pcGet(base + "CHECKSUM")
		if err != nil {
			return nil, err
		}
		s := parseSums(b)
		return pickSums(base, s, root, []want{
			{`^` + pre + `-[\d.]+-x86_64-dvd1?\.iso$`, name + " " + v + " (full)", "Complete offline installer"},
			{`^` + pre + `-[\d.]+-x86_64-boot\.iso$`, name + " " + v + " (network)", "Small installer"},
			{`^` + pre + `-[\d.]+-x86_64-minimal\.iso$`, name + " " + v + " (minimal)", "Minimal offline installer"},
		}), nil
	}
}

var reAlpine = regexp.MustCompile(`(?m)^\s+iso: (\S+\.iso)\s*$`)

func getAlpine() ([]osItem, error) {
	base := "https://dl-cdn.alpinelinux.org/alpine/latest-stable/releases/x86_64/"
	b, err := pcGet(base + "latest-releases.yaml")
	if err != nil {
		return nil, err
	}
	var out []osItem
	txt := string(b)
	for _, fl := range []struct{ prefix, name, desc string }{
		{"alpine-standard-", "Alpine Linux (standard)", "Tiny, fast, security-minded"},
		{"alpine-extended-", "Alpine Linux (extended)", "Alpine with more packages on the disk"},
	} {
		i := strings.Index(txt, "iso: "+fl.prefix)
		if i < 0 {
			continue
		}
		blk := txt[i:]
		if j := strings.Index(blk[1:], "\n-"); j > 0 {
			blk = blk[:j+1]
		}
		file := strings.Fields(strings.TrimPrefix(blk[:strings.Index(blk+"\n", "\n")], "iso: "))[0]
		m := regexp.MustCompile(`(?m)^\s+sha256: ([0-9a-f]{64})`).FindStringSubmatch(blk)
		if m == nil {
			continue
		}
		out = append(out, pcItem(fl.name, fl.desc+" — "+file, base, file, m[1], "https://alpinelinux.org/downloads/"))
	}
	if len(out) == 0 {
		return nil, errors.New("no Alpine images found")
	}
	return out, nil
}

func getPop() ([]osItem, error) {
	var out []osItem
	for _, v := range []struct{ key, name string }{{"intel", "Pop!_OS (Intel / AMD graphics)"}, {"nvidia", "Pop!_OS (NVIDIA graphics)"}} {
		b, err := pcGet("https://api.pop-os.org/builds/24.04/" + v.key)
		if err != nil {
			continue
		}
		var r struct {
			URL  string `json:"url"`
			SHA  string `json:"sha_sum"`
			Size int64  `json:"size"`
		}
		if json.Unmarshal(b, &r) != nil || !strings.HasPrefix(r.URL, "https://") || len(r.SHA) != 64 {
			continue
		}
		it := pcItem(v.name, "System76's Ubuntu-based desktop (24.04)", "", r.URL, strings.ToLower(r.SHA), "https://system76.com/pop")
		if r.Size > 0 {
			it.DownloadSize, it.ExtractSize = flexInt(r.Size), flexInt(r.Size)
		}
		out = append(out, it)
	}
	if len(out) == 0 {
		return nil, errors.New("Pop!_OS's server didn't answer")
	}
	return out, nil
}

var distros = []distro{
	{"Ubuntu", getUbuntu},
	{"Debian", getDebian},
	{"Fedora", getFedora},
	{"Linux Mint", getMint},
	{"Arch Linux", getArch},
	{"openSUSE", getSuse},
	{"Pop!_OS", getPop},
	{"Kali Linux", getKali},
	{"Rocky Linux", getEL("Rocky Linux", "https://download.rockylinux.org/pub/rocky/", "https://download.rockylinux.org/pub/rocky/", "Rocky")},
	{"AlmaLinux", getEL("AlmaLinux", "https://repo.almalinux.org/almalinux/", "https://repo.almalinux.org/almalinux/", "AlmaLinux")},
	{"Alpine Linux", getAlpine},
}

var (
	pcMu    sync.Mutex
	pcCache = map[string]struct {
		at    time.Time
		items []osItem
	}{}
)

func linuxList() []osItem {
	type res struct {
		d     distro
		items []osItem
		err   error
	}
	rs := make([]res, len(distros))
	var wg sync.WaitGroup
	for i, d := range distros {
		wg.Add(1)
		go func(i int, d distro) {
			defer wg.Done()
			it, err := d.get()
			rs[i] = res{d, it, err}
		}(i, d)
	}
	wg.Wait()
	var out []osItem
	for _, r := range rs {
		if r.err != nil || len(r.items) == 0 {
			continue // an unreachable mirror just hides that distro for now
		}
		out = append(out, osItem{Name: r.d.name, Description: fmt.Sprintf("%d download%s", len(r.items), map[bool]string{true: "", false: "s"}[len(r.items) == 1]),
			Devices: []string{pcTag}, Subitems: r.items})
	}
	return out
}

// ------------------------------------------------------- Windows 10 / 11 ---

// Microsoft's own download page hands out time-limited links through a small
// web API (the one its download page calls). Flashie asks it the same way,
// then downloads straight from Microsoft. Microsoft gives no checksum here.

const msProfile = "606624d44113"

var msEditions = map[string]struct{ id, name string }{
	"win11": {"3321", "Windows 11"},
	"win10": {"2618", "Windows 10"},
}

func newSession() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// A session keeps its cookies, like a browser tab does; Microsoft's checks
// expect that.
type msSess struct {
	id string
	c  *http.Client
}

func msGet(c *http.Client, u, page string) ([]byte, error) {
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:128.0) Gecko/20100101 Firefox/128.0")
	req.Header.Set("Referer", page)
	req.Header.Set("Accept-Language", "en-GB,en;q=0.8")
	resp, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach Microsoft (%v)", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("Microsoft's download service said %s", resp.Status)
	}
	return b, nil
}

func msSession(page string) (msSess, error) {
	jar, _ := cookiejar.New(nil)
	s := msSess{id: newSession(), c: &http.Client{Timeout: 25 * time.Second, Jar: jar}}
	if _, err := msGet(s.c, page, "https://www.microsoft.com/"); err != nil {
		return s, err
	}
	_, err := msGet(s.c, "https://vlscppe.microsoft.com/tags?org_id=y6jn8c31&session_id="+s.id, page)
	return s, err
}

func msPage(prod string) string {
	return "https://www.microsoft.com/software-download/" + map[string]string{"win11": "windows11", "win10": "windows10ISO"}[prod]
}

func msErrors(b []byte) string {
	var r struct {
		Errors []struct{ Key, Value string }
	}
	if json.Unmarshal(b, &r) == nil && len(r.Errors) > 0 {
		if strings.Contains(r.Errors[0].Key, "Sentinel") || strings.Contains(strings.ToLower(r.Errors[0].Value), "ban") {
			return "Microsoft's website refused to give an automatic download link from this computer or connection (it blocks some networks and automated requests). " +
				"Download the ISO in your browser from microsoft.com/software-download, then pick it with “Use my own image file” — Flashie will make the USB installer from it."
		}
		return "Microsoft said: " + r.Errors[0].Value
	}
	return ""
}

func msLanguages(prod string) ([]osItem, error) {
	ed, ok := msEditions[prod]
	if !ok {
		return nil, errors.New("unknown Windows edition")
	}
	page := msPage(prod)
	sid, err := msSession(page)
	if err != nil {
		return nil, err
	}
	b, err := msGet(sid.c, "https://www.microsoft.com/software-download-connector/api/getskuinformationbyproductedition?profile="+msProfile+
		"&productEditionId="+ed.id+"&SKU=undefined&friendlyFileName=undefined&Locale=en-US&sessionID="+sid.id, page)
	if err != nil {
		return nil, err
	}
	var r struct {
		Skus []struct{ Id, Language, LocalizedLanguage string }
	}
	if err := json.Unmarshal(b, &r); err != nil || len(r.Skus) == 0 {
		if e := msErrors(b); e != "" {
			return nil, errors.New(e)
		}
		return nil, errors.New("Microsoft's language list couldn't be read")
	}
	var out []osItem
	for _, s := range r.Skus {
		out = append(out, osItem{Name: ed.name + " — " + s.LocalizedLanguage, Description: "64-bit ISO, straight from Microsoft",
			URL: "msdl:" + prod + ":" + s.Id, Devices: []string{pcTag}, Website: page})
	}
	// English first, then the rest as Microsoft ordered them.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.Contains(out[i].Name, "English"), strings.Contains(out[j].Name, "English")
		return a && !b
	})
	return out, nil
}

// resolveMSDL turns "msdl:win11:<sku>" into a fresh https link.
func resolveMSDL(spec string) (string, error) {
	parts := strings.Split(spec, ":")
	if len(parts) != 3 {
		return "", errors.New("bad Windows download address")
	}
	prod, sku := parts[1], parts[2]
	if _, ok := msEditions[prod]; !ok {
		return "", errors.New("unknown Windows edition")
	}
	page := msPage(prod)
	sid, err := msSession(page)
	if err != nil {
		return "", err
	}
	b, err := msGet(sid.c, "https://www.microsoft.com/software-download-connector/api/GetProductDownloadLinksBySku?profile="+msProfile+
		"&productEditionId=undefined&SKU="+url.QueryEscape(sku)+"&friendlyFileName=undefined&Locale=en-US&sessionID="+sid.id, page)
	if err != nil {
		return "", err
	}
	var r struct {
		ProductDownloadOptions []struct {
			Uri          string
			DownloadType int
		}
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return "", errors.New("Microsoft's reply couldn't be read")
	}
	for _, o := range r.ProductDownloadOptions {
		pu, err := url.Parse(o.Uri)
		if err == nil && pu.Scheme == "https" && strings.HasSuffix(pu.Host, ".microsoft.com") &&
			strings.Contains(strings.ToLower(pu.Path), "x64") {
			return o.Uri, nil
		}
	}
	if e := msErrors(b); e != "" {
		return "", errors.New(e)
	}
	return "", errors.New("Microsoft didn't offer a 64-bit download for that language")
}

func windowsList() []osItem {
	return []osItem{
		{Name: "Windows 11", Description: "Official ISO from Microsoft — becomes a UEFI USB installer", SubitemsURL: "builtin://win11", Devices: []string{pcTag}, Website: msPage("win11")},
		{Name: "Windows 10", Description: "Official ISO from Microsoft (support has ended) — UEFI USB installer", SubitemsURL: "builtin://win10", Devices: []string{pcTag}, Website: msPage("win10")},
	}
}

// ------------------------------------------------------------ entry point ---

// pcTop is what gets added to the end of the Raspberry Pi list.
func pcTop() ([]osDevice, []osItem) {
	dev := []osDevice{{Name: "PC (Intel / AMD, 64-bit)", Description: "Ordinary computers and laptops", Tags: []string{pcTag}}}
	return dev, []osItem{
		{Name: "Linux for PCs", Description: "Ubuntu, Debian, Fedora, Mint, Arch, openSUSE, Kali and more — bootable USB", SubitemsURL: "builtin://linux", Devices: []string{pcTag}},
		{Name: "Windows for PCs", Description: "Windows 11 and 10 ISOs from Microsoft, made into a USB installer", SubitemsURL: "builtin://windows", Devices: []string{pcTag}},
	}
}

// builtinList answers "builtin://…" catalogue addresses.
func builtinList(u string) ([]osItem, error) {
	name := strings.TrimPrefix(u, "builtin://")
	pcMu.Lock()
	if c, ok := pcCache[name]; ok && time.Since(c.at) < 30*time.Minute {
		pcMu.Unlock()
		return c.items, nil
	}
	pcMu.Unlock()
	var items []osItem
	var err error
	switch name {
	case "linux":
		items = linuxList()
		if len(items) == 0 {
			err = errors.New("couldn't reach any Linux download site — check your internet connection")
		}
	case "windows":
		items = windowsList()
	case "win11", "win10":
		items, err = msLanguages(name)
	default:
		err = errors.New("unknown list")
	}
	if err != nil {
		return nil, err
	}
	pcMu.Lock()
	pcCache[name] = struct {
		at    time.Time
		items []osItem
	}{time.Now(), items}
	pcMu.Unlock()
	return items, nil
}
