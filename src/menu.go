package main

import (
	"bufio"

	"crypto/rand"

	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"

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
	fmt.Print(ink(pale, prompt))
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
		input, err := m.read(aqua("\n  › "))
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
	first := os.Args[1] == "start"
	m := menuReader{input: bufio.NewScanner(os.Stdin)}
	for {
		action := 1
		var err error
		if !first {
			action, err = m.choice("Dashboard", "1", "2", "3", "4", "5", "6")
		}
		first = false
		if err != nil {
			return nil
		}
		switch action {
		case 1:
			err = m.setup()
		case 2:
			header("Edit tunnel")
			err = m.edit()
		case 3:
			header("Tunnel status")
			_, err = showRecords()
		case 4:
			header("Remove tunnel")
			err = m.removeOne()
		case 5:
			if sandboxDemo {
				err = errors.New("local demo / nothing installed")
			} else {
				err = m.uninstall()
				if err == nil {
					return nil
				}
			}
		case 6:
			return nil
		}
		if err != nil {
			fmt.Println(ink(rose, "  !  "+err.Error()))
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
		listener, err := net.Listen("tcp4", fmt.Sprintf("%s:%d", wild(), port))
		if err == nil {
			listener.Close()
			return port
		}
	}
	return 0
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
	body := "[Unit]\nDescription=Reality Tunnel 1.1.0\nAfter=network-online.target\nWants=network-online.target\n" +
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
		return fmt.Errorf("service start failed; use menu option 4 to remove this managed entry: %w", err)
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
		if item.Kind == "Pending" {
			var a selection
			if json.Unmarshal([]byte(readText(filepath.Join(stateRoot, item.Name, "selected.json"))), &a) == nil {
				item.Kind = a.label()
				item.Ports = formatPorts(a.Ports)
				item.SNI = a.SNI
			}
		}
		if v, e := loadPlan(filepath.Join(stateRoot, item.Name)); e == nil {
			item.SNI = v.Route.SNI
			item.Ports = formatPorts(v.Route.Ports)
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
