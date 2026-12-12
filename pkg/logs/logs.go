// apparmor.d - Full set of apparmor profiles
// Copyright (C) 2021-2024 Alexandre Pujol <alexandre@pujol.io>
// SPDX-License-Identifier: GPL-2.0-only

// Package logs parses AppArmor denial events from auditd, the systemd
// journal, dmesg, and plain kernel log files (/var/log/kern.log,
// /var/log/messages), and exposes a unified stream consumable by aa-log.
package logs

import (
	"bufio"
	"io"
	"slices"
	"strings"

	"github.com/roddhjav/apparmor.d/pkg/aa"
	"github.com/roddhjav/apparmor.d/pkg/util"
)

// Colors
const (
	reset      = "\033[0m"
	fgGreen    = "\033[32m"
	fgYellow   = "\033[33m"
	fgBlue     = "\033[34m"
	fgMagenta  = "\033[35m"
	fgCian     = "\033[36m"
	fgWhite    = "\033[37m"
	boldRed    = "\033[1;31m"
	boldGreen  = "\033[1;32m"
	boldYellow = "\033[1;33m"
)

const (
	h = `[0-9a-fA-F]`
	d = `[0-9]`
)

var (
	regCleanLogs = util.ToRegexRepl([]string{
		// Clean apparmor log file
		`^.*?apparmor="`, `apparmor="`,
		`(peer_|)pid=[0-9]*\s`, " ",
		`\x1d`, " ",

		// Remove basic rules from abstractions/base
		`(?m)^.*/etc/[^/]+\.so.*$`, ``,
		`(?m)^.*/usr/(lib|lib32|lib64|libexec)/[^/]+\.so.*$`, ``,
		`(?m)^.*/usr/(lib|lib32|lib64|libexec)/locale/.*$`, ``,
		`(?m)^.*/usr/share/locale[^/]?/.*$`, ``,
		`(?m)^.*/usr/share/zoneinfo[^/]?/.*$`, ``,
		`(?m)^.*/dev/(null|zero|full|log).*$`, ``,
	})
	regResolveLogs = util.ToRegexRepl([]string{
		// Resolve re-attached paths variable
		`/att/ns/[^/]+/`, `@{att}/`,
		`/att/[^/]+/`, `@{att}/`,

		// Resolve user variables
		`/home/[^/]+/.cache`, `@{user_cache_dirs}`,
		`/home/[^/]+/.config`, `@{user_config_dirs}`,
		`/home/[^/]+/.local/share`, `@{user_share_dirs}`,
		`/home/[^/]+/.local/state`, `@{user_state_dirs}`,
		`/home/[^/]+/.local/bin`, `@{user_bin_dirs}`,
		`/home/[^/]+/.local/lib`, `@{user_lib_dirs}`,
		`/home/[^/]+/.ssh`, `@{HOME}/@{XDG_SSH_DIR}`,
		`/home/[^/]+/.gnupg`, `@{HOME}/@{XDG_GPG_DIR}`,
		`/home/[^/]+/`, `@{HOME}/`,

		// Resolve system variables
		`/usr/bin/gnu`, `@{bin}/`,
		`/usr/lib/cargo/bin/coreutils/`, `@{bin}/`,
		`/usr/lib(32|64|exec)`, `@{lib}`,
		`/usr/lib`, `@{lib}`,
		`/usr/sbin`, `@{sbin}`,
		`/usr/bin`, `@{bin}`,
		`^/sbin/`, `@{sbin}/`,
		`^/bin/`, `@{bin}/`,
		`(x86_64|amd64|i386|i686)`, `@{arch}`,
		`@{arch}-*linux-gnu[^/]?`, `@{multiarch}`,
		`/usr/etc/`, `@{etc_ro}/`,
		`/var/etc/`, `@{etc_rw}/`,
		`/boot/(|efi/)`, `@{efi}/`,
		`/efi/`, `@{efi}/`,
		`/var/run/`, `@{run}/`,
		`/var/log/`, `@{log}/`,
		`/run/log/`, `@{log}/`,
		`/run/`, `@{run}/`,
		`user/[0-9]*/`, `user/@{uid}/`,
		`/tmp/user/@{uid}/`, `@{tmp}/`,
		`/proc/`, `@{PROC}/`,
		`@{PROC}/1/`, `@{PROC}/one/`, // Go does not support lookahead assertions like (?!1\b)d+, so we have to use a workaround
		`@{PROC}/[0-9]*/`, `@{PROC}/@{pid}/`,
		`@{PROC}/one/`, `@{PROC}/1/`,
		`@{PROC}/@{pid}/task/[0-9]*/`, `@{PROC}/@{pid}/task/@{tid}/`,
		`/sys/`, `@{sys}/`,
		`@{PROC}@{sys}/`, `@{PROC}/sys/`,
		`pci` + strings.Repeat(h, 4) + `:` + strings.Repeat(h, 2), `@{pci_bus}`,
		`@{pci_bus}/[0-9a-f:*./]*/`, `@{pci}/`,
		`1000`, `@{uid}`,

		// Some system glob
		`:not.active.yet`, `@{busname}`, // dbus unique bus name
		`:1.[0-9]*`, `@{busname}`, // dbus unique bus name
		`@{bin}/(|ba|da)sh`, `@{sh_path}`, // collect all shell
		`@{lib}/modules/[^/]+\/`, `@{lib}/modules/*/`, // strip kernel version numbers from kernel module accesses

		// int, hex, uuid
		strings.Repeat(h, 8) + `[-_]` + strings.Repeat(h, 4) + `[-_]` + strings.Repeat(h, 4) + `[-_]` + strings.Repeat(h, 4) + `[-_]` + strings.Repeat(h, 12), `@{uuid}`,
		strings.Repeat(d, 64), `@{int64}`,
		strings.Repeat(h, 64), `@{hex64}`,
		strings.Repeat(h, 38), `@{hex38}`,
		strings.Repeat(d, 32), `@{int32}`,
		strings.Repeat(h, 32), `@{hex32}`,
		strings.Repeat(d, 16), `@{int16}`,
		strings.Repeat(h, 16), `@{hex16}`,
		strings.Repeat(d, 10), `@{int10}`,
		strings.Repeat(d, 8), `@{int8}`,
		strings.Repeat(d, 6), `@{int6}`,
	})
)

type AppArmorLog map[string]string

// AppArmorLogs describes all apparmor log entries
type AppArmorLogs []AppArmorLog

// splitFields splits a string by separator while respecting quoted sections.
func splitFields(s string, sep rune) []string {
	var quoted bool
	return strings.FieldsFunc(s, func(r rune) bool {
		if r == '"' {
			quoted = !quoted
		}
		return !quoted && r == sep
	})
}

// unquote removes the quotes around a value, a doubled quote within it is a
// literal quote.
func unquote(str string) string {
	if len(str) >= 2 && str[0] == '"' && str[len(str)-1] == '"' {
		str = strings.ReplaceAll(str[1:len(str)-1], `""`, `"`)
	}
	return str
}

func toQuote(str string) string {
	if strings.ContainsAny(str, ` "`) {
		return `"` + strings.ReplaceAll(str, `"`, `""`) + `"`
	}
	return str
}

// New returns a new ApparmorLogs list of map from a log file
func New(file io.Reader, profile string, namespace string) AppArmorLogs {
	logs := GetApparmorLogs(file, profile, namespace)

	// Parse log into ApparmorLog struct
	aaLogs := make(AppArmorLogs, 0, len(logs))
	toClean := []string{"profile", "name", "target"}
	for _, log := range logs {
		tmp := splitFields(log, ' ')

		aa := make(AppArmorLog)
		for _, item := range tmp {
			kv := splitFields(item, '=')
			if len(kv) >= 2 {
				key, value := kv[0], unquote(kv[1])
				if slices.Contains(toClean, key) {
					value = regResolveLogs.Replace(value)
				}
				aa[key] = value
			}
		}

		if _, present := aa["family"]; present {
			aa["class"] = "net"
		}
		aaLogs = append(aaLogs, aa)
	}
	return aaLogs
}

// Load reads an ApparmorLogs from file written with AppArmorLogs.String.
func Load(file io.Reader, profile string, namespace string) AppArmorLogs {
	scanner := bufio.NewScanner(file)
	aaLogs := make(AppArmorLogs, 0)
	for scanner.Scan() {
		log := scanner.Text()
		tmp := splitFields(log, ' ')
		if len(tmp) < 3 {
			continue
		}
		if profile != "" && !strings.HasPrefix(tmp[1], profile) {
			continue
		}
		aa := AppArmorLog{
			"apparmor":  tmp[0],
			"profile":   tmp[1],
			"operation": tmp[2],
		}
		tmp = slices.Delete(tmp, 0, 3)
		isDbus := strings.Contains(aa["operation"], "dbus")

		for idx, item := range tmp {
			if strings.Contains(item, "=") {
				break
			}

			switch idx {
			case 0:
				if item == "owner" {
					aa["fsuid"], aa["ouid"] = "1000", "1000"
					aa["FSUID"], aa["OUID"] = "user", "user"
					if idx+1 < len(tmp) {
						aa["name"] = unquote(tmp[idx+1])
					}
				} else {
					aa["name"] = unquote(item)
				}

			case 1:
				if isDbus {
					aa["mask"] = item
				}

			case 2:
				if item == "->" && idx+1 < len(tmp) {
					aa["target"] = unquote(tmp[idx+1])
				}
			}
		}

		for _, item := range tmp {
			kv := strings.SplitN(item, "=", 2)
			if len(kv) == 2 {
				aa[kv[0]] = unquote(kv[1])
			}
		}

		if _, present := aa["family"]; present {
			aa["class"] = "net"
		}
		aaLogs = append(aaLogs, aa)
	}
	return aaLogs
}

// String returns a formatted AppArmor logs string
func (aaLogs AppArmorLogs) String() string {
	// Apparmor log states
	state := map[string]string{
		"DENIED":  boldRed + "DENIED " + reset,
		"ALLOWED": boldGreen + "ALLOWED" + reset,
		"AUDIT":   boldYellow + "AUDIT  " + reset,
	}
	// Print order of impression
	keys := []string{
		"profile", "label", // Profile name
		"operation", "name", "target",
		"mask", "bus", "path", "interface", "member", "method", // dbus
		"info", "comm",
		"laddr", "lport", "faddr", "fport", "family", "sock_type", "protocol",
		"requested_mask", "denied_mask", "signal", "peer", "peer_label",
	}
	// Key to not print
	ignore := map[string]bool{
		"fsuid": true, "ouid": true, "FSUID": true, "OUID": true,
		"exe": true, "SAUID": true, "sauid": true, "terminal": true,
		"UID": true, "AUID": true, "hostname": true, "class": true,
	}
	// Color template to use
	template := map[string]string{
		"namespace":      fgBlue,
		"profile":        fgBlue,
		"label":          fgBlue,
		"operation":      fgYellow,
		"name":           fgMagenta,
		"target":         "-> " + fgMagenta,
		"mask":           boldRed,
		"bus":            fgCian + "bus=",
		"path":           "path=" + fgWhite,
		"requested_mask": "requested_mask=" + boldRed,
		"denied_mask":    "denied_mask=" + boldRed,
		"interface":      "interface=" + fgWhite,
		"member":         "member=" + fgGreen,
		"method":         "method=" + fgGreen,
	}
	var res strings.Builder

	for _, log := range aaLogs {
		seen := map[string]bool{"apparmor": true}
		res.WriteString(state[log["apparmor"]])
		owner := aa.IsOwner(log)
		hasNs := false
		if ns, present := log["namespace"]; present {
			res.WriteString(" ")
			res.WriteString(fgBlue)
			res.WriteString(":")
			res.WriteString(getNameSpace(ns))
			res.WriteString(":")
			res.WriteString(log["profile"])
			res.WriteString(reset)
			hasNs = true
		}

		for _, key := range keys {
			if hasNs && key == "profile" {
				continue
			}
			if item, present := log[key]; present {
				if key == "name" && owner {
					res.WriteString(template[key] + " owner" + reset)
				}
				if temp, present := template[key]; present {
					res.WriteString(" " + temp + toQuote(item) + reset)
				} else {
					res.WriteString(" " + key + "=" + toQuote(item))
				}
				seen[key] = true
			}
		}

		for key, value := range log {
			if ignore[key] {
				continue
			}
			if _, present := seen[key]; !present && value != "" {
				res.WriteString(" " + key + "=" + toQuote(value))
			}
		}
		res.WriteString("\n")
	}
	return res.String()
}

func getNameSpace(rawNamespace string) string {
	return strings.TrimPrefix(rawNamespace, "root//")
}

func profileKey(name, namespace string) string {
	if namespace == "" {
		return name
	}
	return ":" + namespace + ":" + name
}

// ParseToProfiles convert the log data into a new AppArmorProfiles
func (aaLogs AppArmorLogs) ParseToProfiles() map[string]*aa.Profile {
	profiles := make(map[string]*aa.Profile, 0)
	for _, log := range aaLogs {
		name := ""
		if strings.Contains(log["operation"], "dbus") {
			name = log["label"]
		} else {
			name = log["profile"]
		}
		ns := getNameSpace(log["namespace"])
		key := profileKey(name, ns)

		if _, ok := profiles[key]; !ok {
			profile := &aa.Profile{Header: aa.Header{
				Name:      name,
				NameSpace: ns,
			}}
			profile.AddRule(log)
			profiles[key] = profile
		} else {
			profiles[key].AddRule(log)
		}
	}
	return profiles
}
