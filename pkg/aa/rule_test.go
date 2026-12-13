// apparmor.d - Full set of apparmor profiles
// Copyright (C) 2021-2024 Alexandre Pujol <alexandre@pujol.io>
// SPDX-License-Identifier: GPL-2.0-only

package aa

import (
	"reflect"
	"strings"
	"testing"
)

func TestRule_FromLog(t *testing.T) {
	for _, tt := range testRule {
		if tt.fromLog == nil {
			continue
		}
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.fromLog(tt.log); !reflect.DeepEqual(got, tt.rule) {
				t.Errorf("RuleFromLog() = %v, want %v", got, tt.rule)
			}
		})
	}
}

func TestRule_String(t *testing.T) {
	for _, tt := range testRule {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rule.String(); got != tt.wString {
				t.Errorf("Rule.String() = %v, want %v", got, tt.wString)
			}
		})
	}
}

func TestRule_Validate(t *testing.T) {
	for _, tt := range testRule {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.rule.Validate(); (err != nil) != tt.wValidErr {
				t.Errorf("Rules.Validate() error = %v, wantErr %v", err, tt.wValidErr)
			}
		})
	}
}

func TestRule_Compare(t *testing.T) {
	for _, tt := range testRule {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rule.Compare(tt.other); got != tt.wCompare {
				t.Errorf("Rule.Compare() = %v, want %v", got, tt.wCompare)
			}
		})
	}
}

func TestRule_Merge(t *testing.T) {
	for _, tt := range testRule {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rule.Merge(tt.other); got != tt.wMerge {
				t.Errorf("Rule.Merge() = %v, want %v", got, tt.wMerge)
			}
		})
	}
}

// bucketKey builds the merge bucket key exactly as Rules.Merge does.
func bucketKey(r Rule) string {
	var b strings.Builder
	b.WriteString(string(r.Kind()))
	b.WriteByte(0)
	r.mergeKey(&b)
	return b.String()
}

// TestRule_MergeKeyInvariant enforces the Rules.Merge bucketing invariant: two
// rules that merge or compare-equal must share a bucket key, otherwise the
// hash-bucketed Merge would never compare them and the merge would be missed.
func TestRule_MergeKeyInvariant(t *testing.T) {
	for _, tt := range testRule {
		if tt.other == nil || tt.rule.Kind() == COMMENT ||
			tt.rule.Kind() != tt.other.Kind() {
			continue // comments never bucket; cross-kind pairs never merge
		}
		if !tt.wMerge && tt.wCompare != 0 {
			continue // not a mergeable pair, no shared-key requirement
		}
		t.Run(tt.name, func(t *testing.T) {
			if k1, k2 := bucketKey(tt.rule), bucketKey(tt.other); k1 != k2 {
				t.Errorf("mergeKey() = %q, want %q (mergeable rules must share a bucket key)", k1, k2)
			}
		})
	}
}

var (
	// Test cases for the Rule interface
	testRule = []struct {
		name      string
		fromLog   func(map[string]string) Rule
		log       map[string]string
		rule      Rule
		wValidErr bool
		other     Rule
		wCompare  int
		wMerge    bool
		wString   string
	}{
		{
			name:     "comment",
			rule:     comment1,
			other:    comment2,
			wCompare: 0,
			wMerge:   false,
			wString:  "#comment",
		},
		{
			name:     "abi",
			rule:     abi1,
			other:    abi2,
			wCompare: 2,
			wMerge:   false,
			wString:  "abi <abi/5.0>,",
		},
		{
			name:     "alias",
			rule:     alias1,
			other:    alias2,
			wCompare: -1,
			wMerge:   false,
			wString:  "alias /mnt/usr -> /usr,",
		},
		{
			name:     "include1",
			rule:     include1,
			other:    includeLocal1,
			wCompare: -11,
			wMerge:   false,
			wString:  "include <abstraction/base>",
		},
		{
			name:     "include2",
			rule:     include1,
			other:    include2,
			wCompare: 1,
			wMerge:   false,
			wString:  "include <abstraction/base>",
		},
		{
			name:     "include-local",
			rule:     includeLocal1,
			other:    include1,
			wCompare: 11,
			wMerge:   false,
			wString:  "include if exists <local/foo>",
		},
		{
			name:     "include-abs",
			rule:     &Include{Path: "/usr/share/apparmor.d/", IsMagic: false},
			other:    &Include{Path: "/usr/share/apparmor.d/", IsMagic: true},
			wCompare: -1,
			wMerge:   false,
			wString:  `include "/usr/share/apparmor.d/"`,
		},
		{
			name:     "variable",
			rule:     variable1,
			other:    variable2,
			wCompare: -3,
			wMerge:   false,
			wString:  "@{bin} = /{,usr/}{,s}bin",
		},
		{
			name:     "all",
			rule:     all1,
			other:    all2,
			wCompare: 0,
			wMerge:   true,
			wString:  "all,",
		},
		{
			name:     "rlimit",
			rule:     rlimit1,
			other:    rlimit2,
			wCompare: 11,
			wMerge:   false,
			wString:  "set rlimit nproc <= 200,",
		},
		{
			name:     "rlimit2",
			rule:     rlimit2,
			other:    rlimit2,
			wCompare: 0,
			wMerge:   false,
			wString:  "set rlimit cpu <= 2,",
		},
		{
			name:     "rlimit3",
			rule:     rlimit3,
			other:    rlimit1,
			wCompare: -1,
			wMerge:   false,
			wString:  "set rlimit nproc < 2,",
		},
		{
			name:     "userns",
			rule:     userns1,
			other:    userns2,
			wCompare: 1,
			wMerge:   true,
			wString:  "userns,",
		},
		{
			name:     "capbability",
			fromLog:  newCapabilityFromLog,
			log:      capability1Log,
			rule:     capability1,
			other:    capability2,
			wCompare: -5,
			wMerge:   false,
			wString:  "capability net_admin,",
		},
		{
			name:     "capability-multi",
			rule:     &Capability{Names: []string{"dac_override", "dac_read_search"}},
			other:    capability2,
			wCompare: -52,
			wMerge:   false,
			wString:  "capability dac_override dac_read_search,",
		},
		{
			name:     "capability-all",
			rule:     &Capability{},
			other:    capability2,
			wCompare: -10,
			wMerge:   false,
			wString:  "capability,",
		},
		{
			name:      "network",
			fromLog:   newNetworkFromLog,
			log:       network1Log,
			rule:      network1,
			wValidErr: true,
			other:     network2,
			wCompare:  5,
			wMerge:    false,
			wString:   "network create netlink raw,",
		},
		{
			name:      "network3",
			fromLog:   newNetworkFromLog,
			log:       network3Log,
			rule:      network3,
			wValidErr: true,
			other:     network1,
			wCompare:  -7,
			wMerge:    false,
			wString:   "network send dgram ip=127.0.0.1 port=57007 peer=(ip=127.0.0.53, port=53), # failed af match",
		},
		{
			name:     "network-merge",
			rule:     network4,
			other:    network5,
			wCompare: 1,
			wMerge:   true,
			wString:  "network create packet dgram,",
		},
		{
			name:     "mount",
			fromLog:  newMountFromLog,
			log:      mount1Log,
			rule:     mount1,
			other:    mount2,
			wCompare: 7,
			wMerge:   false,
			wString:  "mount fstype=overlay overlay -> /var/lib/docker/overlay2/opaque-bug-check1209538631/merged/, # failed perms check",
		},
		{
			name:     "remount",
			rule:     remount1,
			other:    remount2,
			wCompare: -6,
			wMerge:   false,
			wString:  "remount /,",
		},
		{
			name:     "umount",
			fromLog:  newUmountFromLog,
			log:      umount1Log,
			rule:     umount1,
			other:    umount2,
			wCompare: -8,
			wMerge:   false,
			wString:  "umount /,",
		},
		{
			name:     "pivot_root1",
			fromLog:  newPivotRootFromLog,
			log:      pivotroot1Log,
			rule:     pivotroot1,
			other:    pivotroot2,
			wCompare: -5,
			wMerge:   false,
			wString:  "pivot_root oldroot=@{run}/systemd/mount-rootfs/ @{run}/systemd/mount-rootfs/,",
		},
		{
			name:     "pivot_root2",
			rule:     pivotroot1,
			other:    pivotroot3,
			wCompare: 28,
			wMerge:   false,
			wString:  "pivot_root oldroot=@{run}/systemd/mount-rootfs/ @{run}/systemd/mount-rootfs/,",
		},
		{
			name:     "change_profile1",
			fromLog:  newChangeProfileFromLog,
			log:      changeprofile1Log,
			rule:     changeprofile1,
			other:    changeprofile2,
			wCompare: 17,
			wMerge:   false,
			wString:  "change_profile -> systemd-user,",
		},
		{
			name:     "change_profile2",
			rule:     changeprofile2,
			other:    changeprofile3,
			wCompare: -4,
			wMerge:   false,
			wString:  "change_profile -> brwap,",
		},
		{
			name:     "mqueue",
			rule:     mqueue1,
			other:    mqueue2,
			wCompare: -3,
			wMerge:   false,
			wString:  "mqueue r type=posix /,",
		},
		{
			name:     "iouring",
			rule:     iouring1,
			other:    iouring2,
			wCompare: 4,
			wMerge:   false,
			wString:  "io_uring sqpoll label=foo,",
		},
		{
			name:     "signal",
			fromLog:  newSignalFromLog,
			log:      signal1Log,
			rule:     signal1,
			other:    signal2,
			wCompare: -10,
			wMerge:   true,
			wString:  "signal receive set=kill peer=firefox//&firejail-default,",
		},
		{
			name:     "ptrace-xdg-document-portal",
			fromLog:  newPtraceFromLog,
			log:      ptrace1Log,
			rule:     ptrace1,
			other:    ptrace1,
			wCompare: 0,
			wMerge:   true,
			wString:  "ptrace read peer=nautilus,",
		},
		{
			name:     "ptrace-snap-update-ns.firefox",
			fromLog:  newPtraceFromLog,
			log:      ptrace2Log,
			rule:     ptrace2,
			other:    ptrace1,
			wCompare: 2,
			wMerge:   false,
			wString:  "ptrace readby peer=systemd-journald,",
		},
		{
			name:     "unix",
			fromLog:  newUnixFromLog,
			log:      unix1Log,
			rule:     unix1,
			other:    unix1,
			wCompare: 0,
			wMerge:   true,
			wString:  "unix (send receive) type=stream addr=none peer=(label=dbus-daemon, addr=@/tmp/dbus-AaKMpxzC4k),",
		},
		{
			name:     "dbus",
			fromLog:  newDbusFromLog,
			log:      dbus1Log,
			rule:     dbus1,
			other:    dbus1,
			wCompare: 0,
			wMerge:   true,
			wString:  "dbus receive bus=session path=/org/gtk/vfs/metadata\n       interface=org.gtk.vfs.Metadata\n       member=Remove\n       peer=(name=:1.15, label=tracker-extract),",
		},
		{
			name:     "dbus2",
			rule:     dbus2,
			other:    dbus3,
			wCompare: 9,
			wMerge:   false,
			wString:  "dbus bind bus=session name=org.gnome.evolution.dataserver.Sources5,",
		},
		{
			name:     "dbus-bind",
			rule:     &Dbus{Access: MustAccess(DBUS, "bind"), Bus: "session", Name: "org.gnome.*"},
			other:    dbus2,
			wCompare: -39,
			wMerge:   false,
			wString:  `dbus bind bus=session name=org.gnome.*,`,
		},
		{
			name:     "dbus/full",
			rule:     &Dbus{Bus: "accessibility"},
			other:    dbus1,
			wCompare: -7,
			wMerge:   false,
			wString:  `dbus bus=accessibility,`,
		},
		{
			name:     "file",
			fromLog:  newFileFromLog,
			log:      file1Log,
			rule:     file1,
			other:    file2,
			wCompare: -19,
			wMerge:   false,
			wString:  "/usr/share/poppler/cMap/Identity-H r,",
		},
		{
			name:     "file-all",
			rule:     &File{},
			other:    &File{},
			wCompare: 0,
			wMerge:   true,
			wString:  "file,",
		},
		{
			name:      "file-equal",
			rule:      &File{Path: "/usr/share/poppler/cMap/Identity-H"},
			other:     &File{Path: "/usr/share/poppler/cMap/Identity-H"},
			wValidErr: true,
			wCompare:  0,
			wMerge:    true,
			wString:   "/usr/share/poppler/cMap/Identity-H ,",
		},
		{
			name:      "file-owner",
			rule:      &File{Path: "/usr/share/poppler/cMap/Identity-H", Owner: true},
			other:     &File{Path: "/usr/share/poppler/cMap/Identity-H"},
			wCompare:  1,
			wValidErr: true,
			wMerge:    false,
			wString:   "owner /usr/share/poppler/cMap/Identity-H ,",
		},
		{
			name:     "file-access",
			rule:     &File{Path: "/usr/share/poppler/cMap/Identity-H", Access: MustAccess(FILE, "r")},
			other:    &File{Path: "/usr/share/poppler/cMap/Identity-H", Access: MustAccess(FILE, "w")},
			wCompare: -5,
			wMerge:   true,
			wString:  "/usr/share/poppler/cMap/Identity-H r,",
		},
		{
			name:      "file-close",
			rule:      &File{Path: "/usr/share/poppler/cMap/"},
			other:     &File{Path: "/usr/share/poppler/cMap/Identity-H"},
			wCompare:  -10,
			wValidErr: true,
			wMerge:    false,
			wString:   "/usr/share/poppler/cMap/ ,",
		},
		{
			name:     "file-deny",
			rule:     fileDeny1,
			other:    file1,
			wCompare: 1,
			wMerge:   false,
			wString:  "deny /c w,",
		},
		{
			name:     "file-before-deny",
			rule:     file1,
			other:    fileDeny1,
			wCompare: -1,
			wMerge:   false,
			wString:  "/usr/share/poppler/cMap/Identity-H r,",
		},
		{
			name:     "link-deny",
			rule:     linkDeny1,
			other:    linkAudit1,
			wCompare: 1,
			wMerge:   false,
			wString:  "deny link /a -> /b,",
		},
		{
			name:     "link-audit-before-deny",
			rule:     linkAudit1,
			other:    linkDeny1,
			wCompare: -1,
			wMerge:   false,
			wString:  "audit link /a -> /b,",
		},
		{
			name:     "link1",
			fromLog:  newLinkFromLog,
			log:      link1Log,
			rule:     link1,
			other:    link2,
			wCompare: 1,
			wMerge:   false,
			wString:  "link /tmp/mkinitcpio.QDWtza/early@{lib}/firmware/i915/dg1_dmc_ver2_02.bin.zst -> /tmp/mkinitcpio.QDWtza/root@{lib}/firmware/i915/dg1_dmc_ver2_02.bin.zst,",
		},
		{
			name:     "link2",
			fromLog:  newFileFromLog,
			log:      link3Log,
			rule:     link3,
			other:    link1,
			wCompare: -1,
			wMerge:   false,
			wString:  "owner link @{user_config_dirs}/kiorc -> @{user_config_dirs}/#3954,",
		},
		{
			name:     "profile",
			rule:     profile1,
			other:    profile2,
			wCompare: -4,
			wMerge:   false,
			wString:  "profile sudo {\n}\n",
		},
		{
			name:     "hat",
			rule:     hat1,
			other:    hat2,
			wCompare: 3,
			wMerge:   false,
			wString:  "hat user {\n}",
		},
	}
)

func TestNetwork_FromLog(t *testing.T) {
	tests := []struct {
		name string
		log  map[string]string
		want *Network
	}{
		{
			name: "bind-address",
			log: map[string]string{
				"family":    "inet",
				"sock_type": "dgram",
				"protocol":  "17",
				"saddr":     "192.168.122.84",
				"src":       "68",
				"requested": "bind",
			},
			want: &Network{
				LocalAddress: LocalAddress{IP: "192.168.122.84", Port: "68"},
				PeerAddress:  PeerAddress{Src: "192.168.122.84"},
				Access:       MustAccess(NETWORK, "bind"),
				Domain:       "inet",
				Type:         "dgram",
				Protocol:     "17",
			},
		},
		{
			name: "sendmsg-unconnected",
			log: map[string]string{
				"family":    "inet",
				"sock_type": "dgram",
				"protocol":  "17",
				"laddr":     "192.168.122.84",
				"lport":     "51171",
				"saddr":     "192.168.122.84",
				"src":       "51171",
				"daddr":     "239.255.255.250",
				"dest":      "3702",
				"requested": "send",
			},
			want: &Network{
				LocalAddress: LocalAddress{IP: "192.168.122.84", Port: "51171"},
				PeerAddress:  PeerAddress{IP: "239.255.255.250", Port: "3702", Src: "192.168.122.84"},
				Access:       MustAccess(NETWORK, "send"),
				Domain:       "inet",
				Type:         "dgram",
				Protocol:     "17",
			},
		},
		{
			name: "sendmsg-connected",
			log: map[string]string{
				"family":    "inet",
				"sock_type": "stream",
				"protocol":  "6",
				"lport":     "40000",
				"faddr":     "10.0.0.1",
				"fport":     "443",
				"daddr":     "10.0.0.2",
				"dest":      "80",
				"requested": "send",
			},
			want: &Network{
				LocalAddress: LocalAddress{Port: "40000"},
				PeerAddress:  PeerAddress{IP: "10.0.0.1", Port: "443"},
				Access:       MustAccess(NETWORK, "send"),
				Domain:       "inet",
				Type:         "stream",
				Protocol:     "6",
			},
		},
		{
			name: "raw-no-port",
			log: map[string]string{
				"family":    "inet",
				"sock_type": "raw",
				"protocol":  "255",
				"lport":     "255",
				"src":       "255",
				"requested": "getopt",
			},
			want: &Network{
				Access:   MustAccess(NETWORK, "getopt"),
				Domain:   "inet",
				Type:     "raw",
				Protocol: "255",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := newNetworkFromLog(tt.log); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("newNetworkFromLog() = %v, want %v", got, tt.want)
			}
		})
	}
}
