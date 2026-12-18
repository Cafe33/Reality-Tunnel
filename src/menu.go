package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const stateRoot = "/etc/reality-tunnel"
const unitRoot = "/etc/systemd/system"

var unitID = regexp.MustCompile("^reality-tunnel-(portal|bridge)-[a-f0-9]{12}$")

type menuReader struct {
	input *bufio.Scanner
	eof   bool
}
type enrollment struct {
	Mode       string `json:",omitempty"`
	SNI        string `json:",omitempty"`
	IP         string
	LinkPort   int
	TargetPort int   `json:",omitempty"`
	Ports      []int `json:",omitempty"`
	Pin        string
	Token      string
}
type record struct {
	Name             string
	Role             string
	Endpoint         string
	Entry            bool
	Kind, Ports, SNI string
}

func (m *menuReader) read(prompt string) (string, error) {
	fmt.Print(prompt)
	if !m.input.Scan() {
		m.eof = true
		if err := m.input.Err(); err != nil {
			return "", err
		}
		return "", io.EOF
	}
	return strings.TrimSpace(m.input.Text()), nil
}
func (m *menuReader) choice(title string, items ...string) (int, error) {
	if title == "Dashboard" {
		items, e := records()
		if e != nil {
			return 0, e
		}
		drawHome(items, false)
	} else {
		panel(title)
		for i, v := range items {
			option(i+1, v)
		}
	}
	for {
		input, err := m.read(aqua("\n  > "))
		if err != nil {
			return 0, err
		}
		number, err := strconv.Atoi(input)
		if err == nil && number >= 1 && number <= len(items) {
			return number, nil
		}
		fmt.Println("Enter one of the listed numbers.")
	}
}
func validPort(n int) bool     { return n >= 1 && n <= 65535 }
func validLinkPort(n int) bool { return n >= 10000 && validPort(n) }
func (m *menuReader) linkPort(prompt string, fallback int) (int, error) {
	for {
		s, err := m.read(prompt)
		if err != nil {
			return 0, err
		}
		if s == "" && fallback != 0 {
			return fallback, nil
		}
		n, err := strconv.Atoi(s)
		if err == nil && validLinkPort(n) {
			return n, nil
		}
		fmt.Println("Enter a five-digit tunnel TCP port from 10000 through 65535.")
	}
}

func runMenu() error {
	if os.Geteuid() != 0 {
		return errors.New("run the menu as root (sudo reality-tunnel menu)")
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return errors.New("systemd is required for the management menu")
	}
	if err := os.MkdirAll(stateRoot, 0700); err != nil {
		return err
	}
	m := menuReader{input: bufio.NewScanner(os.Stdin)}
	for {
		action, err := m.choice("Dashboard", "1", "2", "3", "4", "5", "6", "7", "8")
		if err != nil {
			return nil
		}
		switch action {
		case 1:
			header("New tunnel")
			dir, e := m.choice("Connection direction", "Reverse    Kharej connects to Iran", "Direct     Iran connects to Kharej", "Back")
			if e != nil {
				return nil
			}
			if dir == 3 {
				continue
			}
			direct := dir == 2
			header("This server")
			roles := []string{"Iran   / Generate code", "Kharej / Paste code", "Back"}
			mode := "Reverse"
			if direct {
				mode = "Direct"
				roles = []string{"Kharej / Generate code", "Iran   / Paste code", "Back"}
			}
			r, e := m.choice(mode, roles...)
			if e != nil {
				return nil
			}
			if r == 3 {
				continue
			}
			header(mode + " setup")
			fmt.Println(muted("  Automatic first check on Iran  /  up to 32 MiB per attempt"))
			if r == 1 {
				err = m.createPortal(direct)
			} else {
				err = m.createBridge(direct)
			}
		case 2:
			header("Pairing information")
			err = m.pairing()
		case 3:
			header("Tunnel status")
			_, err = showRecords()
		case 4:
			header("Speed test")
			err = m.speedMenu()
		case 5:
			header("Remove tunnel")
			err = m.removeOne()
		case 6:
			header("Resource usage")
			err = report(true)
		case 7:
			return nil
		case 8:
			header("Test results")
			err = report(false)
		}
		if err != nil {
			fmt.Println(color("31", "  !  "+err.Error()))
		}
		if m.eof {
			return nil
		}
		if _, e := m.read("  Enter to return to dashboard  "); e != nil {
			return nil
		}
	}
}
func newRecord(role, endpoint string) (record, error) {
	var r [6]byte
	if _, err := rand.Read(r[:]); err != nil {
		return record{}, err
	}
	return record{Name: "reality-tunnel-" + role + "-" + hex.EncodeToString(r[:]), Role: role, Endpoint: endpoint}, nil
}

func (m *menuReader) createPortal(direct bool) error {
	prompt := "Iran public IPv4: "
	if direct {
		prompt = "Kharej public IPv4: "
	}
	ip, err := m.read(prompt)
	if err != nil {
		return err
	}
	address, err := netip.ParseAddr(ip)
	if err != nil || !address.Is4() || address.IsUnspecified() || address.IsMulticast() || address.IsLoopback() {
		return errors.New("enter an Portal IPv4 address reachable from the Bridge")
	}
	var mappings []portMapping
	for {
		prompt := "Customer TCP ports (e.g. 6001,6002 or 16009:6009): "
		if direct {
			prompt = "Customer TCP ports (e.g. 6009,443): "
		}
		input, err := m.read(prompt)
		if err != nil {
			return err
		}
		mappings, err = parseMappings(input)
		if err == nil && direct {
			for _, pair := range mappings {
				if pair.input != pair.target {
					err = errors.New("Direct mode uses the same customer port on both servers")
					break
				}
			}
		}
		if err == nil && len(mappings) > 0 {
			break
		}
		if err != nil {
			fmt.Println(err)
		} else {
			fmt.Println("Enter at least one customer port.")
		}
	}
	targets := make([]int, 0, len(mappings))
	targetSet := make(map[int]bool)
	reserved := make(map[uint16]bool)
	for _, pair := range mappings {
		reserved[uint16(pair.input)] = true
		reserved[uint16(pair.target)] = true
		if !targetSet[pair.target] {
			targetSet[pair.target] = true
			targets = append(targets, pair.target)
		}
	}
	link := randomPort(reserved)
	if link == 0 {
		return errors.New("no free five-digit tunnel port found")
	}
	if reserved[uint16(link)] {
		return errors.New("the Bridge port must differ from customer ports")
	}
	const host = "0.0.0.0"
	control := net.JoinHostPort("0.0.0.0", strconv.Itoa(link))
	addresses := []string{control}
	if !direct {
		for _, pair := range mappings {
			addresses = append(addresses, net.JoinHostPort(host, strconv.Itoa(pair.input)))
		}
	}
	for _, addr := range addresses {
		listener, err := net.Listen("tcp4", addr)
		if err != nil {
			return fmt.Errorf("%s unavailable: %w. Check the listener or choose a free Portal port, e.g. 16009:6009", addr, err)
		}
		listener.Close()
	}
	sniInput, err := m.read("TLS SNI [www.digikala.com] or - to omit: ")
	if err != nil {
		return err
	}
	if sniInput == "" {
		sniInput = "www.digikala.com"
	} else if sniInput == "-" {
		sniInput = ""
	}
	sni, err := normalizeSNI(sniInput)
	if err != nil {
		return err
	}
	endpoint := host + " TCP " + formatMappings(mappings)
	if direct {
		endpoint = "Direct link " + control + " | destinations " + formatPorts(targets)
	}
	item, err := newRecord("portal", endpoint)
	if err != nil {
		return err
	}
	folder := filepath.Join(stateRoot, item.Name)
	keys := filepath.Join(folder, "keys")
	if err = os.Mkdir(folder, 0700); err != nil {
		return err
	}
	if err = initKeys([]string{"--dir", keys, "--sni", sni}); err != nil {
		removeCreatedFiles(item.Name)
		return err
	}
	token, err := os.ReadFile(filepath.Join(keys, "token"))
	if err != nil {
		removeCreatedFiles(item.Name)
		return err
	}
	pin, err := os.ReadFile(filepath.Join(keys, "pin.txt"))
	if err != nil {
		removeCreatedFiles(item.Name)
		return err
	}
	args := []string{"portal", "--dir", keys, "--link", control, "--bind", host, "--ports", formatMappings(mappings)}
	if direct {
		args = []string{"direct-server", "--dir", keys, "--link", control, "--ports", formatPorts(targets)}
	}
	item.Endpoint = ip + ":" + strconv.Itoa(link)
	item.Entry = !direct
	item.Kind = "Reverse / Iran"
	item.Ports = formatMappings(mappings)
	item.SNI = sni
	if direct {
		item.Kind = "Direct / Kharej"
	} else {
		args = append(args, "--control", filepath.Join(folder, "speed.sock"))
	}
	if err = installUnit(item, args); err != nil {
		return err
	}
	code := enrollment{SNI: sni, IP: address.String(), LinkPort: link, Ports: targets, Pin: strings.TrimSpace(string(pin)),
		Token: strings.TrimSpace(string(token))}
	if direct {
		code.Mode = "direct"
	}
	raw, err := json.Marshal(code)
	if err != nil {
		return err
	}
	if direct {
		fmt.Printf("Tunnel TCP port: %d | customer TCP ports: %s\n", link, formatPorts(targets))
		fmt.Println("Allow the tunnel TCP port from Iran. Paste this private code in Iran option 1 -> 2 -> 2:\nRT1." + base64.RawURLEncoding.EncodeToString(raw))
		return nil
	}
	fmt.Printf("Bridge TCP port: %d | customer mappings (Portal:Bridge): %s\n", link, formatMappings(mappings))
	fmt.Println("Allow the link TCP port from Kharej. First speed result appears in Status on Iran.")
	fmt.Println("Customer ports are listening on public IPv4. Restrict panel ports to trusted source IPs.")
	fmt.Println("Paste this private code in Kharej option 1 -> 1 -> 2:\nRT1." + base64.RawURLEncoding.EncodeToString(raw))
	return nil
}

func randomPort(exclude map[uint16]bool) int {
	for attempt := 0; attempt < 24; attempt++ {
		var b [2]byte
		if _, err := rand.Read(b[:]); err != nil {
			break
		}
		port := 10000 + ((int(b[0])<<8 | int(b[1])) % 55536)
		if exclude[uint16(port)] {
			continue
		}
		listener, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", port))
		if err == nil {
			listener.Close()
			return port
		}
	}
	return 0
}

func decodeEnrollment(input string) (enrollment, error) {
	var item enrollment
	if len(input) > 4096 || !strings.HasPrefix(input, "RT1.") {
		return item, errors.New("expected an RT1 code from the Portal menu")
	}
	data, err := base64.RawURLEncoding.DecodeString(input[4:])
	if err != nil {
		return item, errors.New("invalid RT1 code")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&item); err != nil {
		return item, errors.New("invalid RT1 fields")
	}
	if err = dec.Decode(new(any)); err != io.EOF {
		return item, errors.New("unexpected trailing data")
	}
	addr, err := netip.ParseAddr(item.IP)
	if err != nil || !addr.Is4() || addr.IsLoopback() || addr.IsUnspecified() || addr.IsMulticast() {
		return item, errors.New("invalid Portal IPv4 address")
	}
	pin, e1 := hex.DecodeString(item.Pin)
	token, e2 := base64.RawURLEncoding.DecodeString(item.Token)
	if item.LinkPort < 10000 || !validPort(item.LinkPort) || e1 != nil || len(pin) != 32 ||
		e2 != nil || len(token) != tokenLength {
		return item, errors.New("invalid RT1 port, token, or certificate pin")
	}
	if item.Mode != "" && item.Mode != "direct" {
		return item, errors.New("unknown code mode")
	}
	if item.Mode == "direct" && (!validLinkPort(item.LinkPort) || len(item.Ports) == 0) {
		return item, errors.New("invalid direct code")
	}
	if len(item.Ports) == 0 {
		return item, errors.New("missing RT1 ports")
	} else {
		allowed, err := portList(item.Ports)
		if err != nil || item.TargetPort != 0 || allowed[uint16(item.LinkPort)] {
			return item, errors.New("invalid RT1 customer port list")
		}
	}
	item.SNI, err = normalizeSNI(item.SNI)
	if err != nil {
		return item, err
	}
	item.IP = addr.String()
	return item, nil
}

func (m *menuReader) createBridge(direct bool) error {
	input, err := m.privateCode()
	if err != nil {
		return err
	}
	data, err := decodeEnrollment(input)
	if err != nil {
		return err
	}
	if direct != (data.Mode == "direct") {
		return errors.New("select the matching Direct or Reverse menu option for this code")
	}
	peer := net.JoinHostPort(data.IP, strconv.Itoa(data.LinkPort))
	target := net.JoinHostPort("127.0.0.1", strconv.Itoa(data.TargetPort))
	existing, err := records()
	if err != nil {
		return err
	}
	for _, item := range existing {
		if item.Role == "bridge" && item.Endpoint == peer {
			return errors.New("a managed Bridge already exists for this endpoint")
		}
	}
	check := data.Ports
	if len(check) == 0 {
		check = []int{data.TargetPort}
	}
	var unavailable []string
	for _, port := range check {
		if direct {
			address := net.JoinHostPort("0.0.0.0", strconv.Itoa(port))
			l, e := net.Listen("tcp4", address)
			if e != nil {
				return fmt.Errorf("Iran customer port %d is already in use: %w", port, e)
			}
			l.Close()
			continue
		}
		address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		conn, err := net.DialTimeout("tcp", address, 2*time.Second)
		if err != nil {
			unavailable = append(unavailable, address)
			continue
		}
		conn.Close()
	}
	if len(unavailable) > 0 {
		return fmt.Errorf("local services unavailable: %s. Start them and retry the same RT1 code", strings.Join(unavailable, ", "))
	}
	item, err := newRecord("bridge", peer)
	if err != nil {
		return err
	}
	folder := filepath.Join(stateRoot, item.Name)
	keys := filepath.Join(folder, "keys")
	if err = os.Mkdir(folder, 0700); err != nil {
		return err
	}
	if err = os.Mkdir(keys, 0700); err != nil {
		removeCreatedFiles(item.Name)
		return err
	}
	for name, value := range map[string]string{"token": data.Token, "pin.txt": data.Pin} {
		if err = os.WriteFile(filepath.Join(keys, name), []byte(value+"\n"), 0600); err != nil {
			removeCreatedFiles(item.Name)
			return err
		}
	}
	mode := "bridge"
	if direct {
		mode = "direct-client"
	}
	args := []string{mode, "--dir", keys, "--connect", peer}
	if len(data.Ports) > 0 {
		args = append(args, "--ports", formatPorts(data.Ports))
	} else {
		args = append(args, "--target", target)
	}
	if data.SNI != "" {
		args = append(args, "--sni", data.SNI)
	}
	item.Entry = direct
	item.Kind = "Reverse / Kharej"
	item.Ports = formatPorts(check)
	item.SNI = data.SNI
	if direct {
		item.Kind = "Direct / Iran"
		args = append(args, "--control", filepath.Join(folder, "speed.sock"))
	}
	if err = installUnit(item, args); err != nil {
		return err
	}
	if direct {
		waitResult(item)
	}
	return nil
}

func system(args ...string) error {
	cmd := exec.Command("systemctl", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func installUnit(item record, args []string) error {
	if !unitID.MatchString(item.Name) {
		return errors.New("invalid unit name")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if !regexp.MustCompile("^/[a-zA-Z0-9/_.,+-]+$").MatchString(exe) {
		return errors.New("install the executable at /opt/reality-tunnel/reality-tunnel first")
	}
	name := item.Name + ".service"
	path := filepath.Join(unitRoot, name)
	encoded, err := json.Marshal(item)
	if err != nil {
		return err
	}
	body := "[Unit]\nDescription=Reality Tunnel 1.0\nAfter=network-online.target\nWants=network-online.target\n" +
		"[Service]\nType=simple\nUMask=0077\nNoNewPrivileges=true\nRestart=on-failure\nRestartSec=2\n" +
		"ExecStart=" + exe + " " + strings.Join(args, " ") + "\n[Install]\nWantedBy=multi-user.target\n"
	fd, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		removeCreatedFiles(item.Name)
		return err
	}
	_, writeErr := fd.WriteString(body)
	closeErr := fd.Close()
	if err = errors.Join(writeErr, closeErr); err != nil {
		os.Remove(path)
		removeCreatedFiles(item.Name)
		return err
	}
	if err = os.WriteFile(filepath.Join(stateRoot, item.Name, "meta.json"), encoded, 0600); err != nil {
		os.Remove(path)
		removeCreatedFiles(item.Name)
		return err
	}
	if err = system("daemon-reload"); err == nil {
		err = system("--quiet", "enable", "--now", name)
	}
	if err == nil {
		time.Sleep(650 * time.Millisecond)
		if serviceStatus(name) != "active" {
			err = errors.New("service did not stay active")
		}
	}
	if err != nil {
		fmt.Println("Inspect logs with: journalctl -u " + name + " -n 25 --no-pager")
		return fmt.Errorf("service start failed; use menu option 5 to remove this managed entry: %w", err)
	}
	fmt.Println(lime("  ● Started  ") + name)
	fmt.Println("Logs: journalctl -fu " + name)
	return nil
}

func records() ([]record, error) {
	dirs, err := os.ReadDir(stateRoot)
	if err != nil {
		return nil, err
	}
	var items []record
	for _, entry := range dirs {
		if !entry.IsDir() || !unitID.MatchString(entry.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(stateRoot, entry.Name(), "meta.json"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var item record
		if err = json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		if item.Name != entry.Name() {
			return nil, errors.New("unit name does not match stored record")
		}
		items = append(items, item)
	}
	return items, nil
}

func serviceStatus(unit string) string {
	out, _ := exec.Command("systemctl", "is-active", unit).Output()
	status := strings.TrimSpace(string(out))
	if status == "" {
		return "unknown"
	}
	return status
}
func showRecords() ([]record, error) {
	items, err := records()
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		fmt.Println("No managed Reality Tunnel tunnels on this server.")
	}
	for i, item := range items {
		showItem(i, item)
	}
	return items, nil
}
func (m *menuReader) removeOne() error {
	items, err := showRecords()
	if err != nil || len(items) == 0 {
		return err
	}
	choices := make([]string, 0, len(items)+1)
	for _, item := range items {
		choices = append(choices, item.Name)
	}
	choices = append(choices, "Cancel")
	i, err := m.choice("Remove tunnel", choices...)
	if err != nil || i > len(items) {
		return err
	}
	ok, e := m.choice("Confirm removal of "+items[i-1].Name, "Cancel", "Remove this tunnel")
	if e != nil || ok != 2 {
		return e
	}
	return removeUnit(items[i-1].Name)
}
func removeCreatedFiles(name string) error {
	if !unitID.MatchString(name) {
		return errors.New("invalid unit name")
	}
	return os.RemoveAll(filepath.Join(stateRoot, name))
}
func removeUnit(name string) error {
	if !unitID.MatchString(name) {
		return errors.New("invalid unit name")
	}
	unit := name + ".service"
	if err := system("disable", "--now", unit); err != nil {
		return err
	}
	path := filepath.Join(unitRoot, unit)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := system("daemon-reload"); err != nil {
		return err
	}
	if err := removeCreatedFiles(name); err != nil {
		return err
	}
	fmt.Println("Removed:", unit)
	return nil
}
