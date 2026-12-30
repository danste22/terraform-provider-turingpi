package bmctest

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
)

const (
	when   = "2026-12-01T10:00:00Z"
	serial = "TP2-TEST"
)

// Ports are the switch ports in the order bmcd uses.
var Ports = []string{"node1", "node2", "node3", "node4", "ge0", "ge1"}

// defaults is a healthy board with nothing changed on it.
func defaults() map[string]any {
	clock := JSON{"rtc": []JSON{{"device": "rtc0", "name": "sunxi-rtc"}}, "synchronised": true, "stratum": 3}
	ports, qos, plugs := JSON{}, []JSON{}, []JSON{}
	for _, name := range Ports {
		kind := "node"
		if strings.HasPrefix(name, "ge") {
			kind = "uplink"
		}
		ports[name] = JSON{"untagged": 1, "tagged": []int{}}
		qos = append(qos, JSON{"name": name, "ingress": 0, "egress": 0, "priority": 0})
		plugs = append(plugs, JSON{"name": name, "kind": kind, "present": true, "link": true, "speed_mbps": 1000, "duplex": "full"})
	}
	return map[string]any{
		"getAbout": JSON{"api": "1.1", "bmcd_version": "2.60.0", "board_model": "Turing Pi 2", "board_revision": "v2.5",
			"board_serial": serial, "build_version": "2025.02", "buildroot": "2025.02", "buildtime": when,
			"hostname": "turingpi", "kernel": "6.18.0", "version": "2.60.0"},
		"getAccess": JSON{"actor": JSON{"name": Username, "scheme": "token"}, "client_ca": nil, "client_ca_pinned_in_config": false,
			"factory_password": false, "identity_header": JSON{"name": "X-Forwarded-User", "source": "default"}, "local_account": Username},
		"getInfo": JSON{"ip": []JSON{{"device": "eth0", "ip": "192.0.2.10", "mac": "02:00:00:00:00:01"}},
			"storage": []JSON{{"name": "BMC", "total_bytes": 1 << 28, "bytes_free": 1 << 27, "mounted": true}}},
		"getHealth": JSON{"clock": clock, "load": JSON{"present": true, "one_minute": 0.1}, "memory": JSON{"present": true, "total_bytes": 1 << 27},
			"nand": JSON{"present": true, "bad_eraseblocks": 0}, "uptime_seconds": 3600},
		"getNodes":    []JSON{{"name": "one"}, {}, {}, {}},
		"getPower":    []JSON{{"node1": "0", "node2": "0", "node3": "0", "node4": "0"}},
		"getHostname": JSON{"hostname": "turingpi", "on_next_boot": "turingpi"},
		"getNtp":      JSON{"clock": clock, "configurable": true, "servers": []string{}, "sources": []JSON{}},
		"getCooling":  []JSON{{"device": "system fan", "speed": 2, "max_speed": 5, "overridden": false}},
		"getThermal": JSON{"cooling": []JSON{{"name": "system fan", "present": true, "cur_state": 2, "max_state": 5}},
			"sensors": []JSON{{"name": "cpu", "present": true, "temperature_c": 41.5, "trips": []JSON{{"index": 0, "kind": "active", "temperature_c": 50}}}}},
		"getUsb":         []JSON{{"node": "Node 1", "mode": "Host", "route": "AlternativePort", "bus_type": "Usb hub"}},
		"getUsbNode1":    JSON{"response": []JSON{{"result": false}}},
		"readUart":       JSON{"response": []JSON{{"uart": "login: "}}},
		"getSdcard":      []JSON{{"total": 1000, "free": 600, "use": 400}},
		"getSdcardFiles": []JSON{{"name": "image.img", "path": "/mnt/sdcard/image.img", "size": 400, "directory": false, "flashable": true}},
		"getStorage":     JSON{"state": "persistent", "backing": "ubi", "reason": nil, "detail": nil, "repairable": false, "repair_blocker": nil},
		"getSshKeys":     JSON{"keys": []JSON{}, "unreadable_lines": []int{}},
		"getFirmwareSlots": JSON{"present": true, "update_staged": false,
			"running":  JSON{"volume": "rootfs_a", "volume_id": 1, "version": "v2.60.0"},
			"rollback": JSON{"volume": "rootfs_b", "volume_id": 2, "version": "v2.59.0"}},
		"getFirmwareSources": JSON{"sources": []JSON{{"id": "official", "kind": "github", "label": "Releases", "location": "example/firmware", "enabled": true}}},
		"getFirmwareAvailable": JSON{"age_seconds": 5, "checked_at": when, "running": "v2.60.0", "refreshing": false,
			"sources": []JSON{{"id": "official", "kind": "github", "label": "Releases", "location": "example/firmware",
				"candidates": []JSON{{"version": "v2.61.0", "relation": "newer", "trust": "verified"}}}}},
		"getFirmwareCheck": JSON{"checked_at": when, "stable": JSON{"channel": "stable", "repo": "example/firmware",
			"running": "v2.60.0", "target": "v2.61.0", "update_available": true}},
		"getTlsCertificate": JSON{"source": "self-signed", "subject": "CN=turingpi", "issuer": "CN=turingpi", "names": []string{"turingpi"},
			"not_before": when, "not_after": "2036-12-01T10:00:00Z", "fingerprint": "00:11:22", "chain_length": 1, "key": "ECDSA P-256"},
		"getTlsAcme": acmeOff(),
		"getOtlp":    otlpOff(),
		"getAddress": JSON{"running": JSON{"mode": "dhcp"}, "configured": JSON{"mode": "dhcp"}, "file": "bmcd", "file_backup": nil,
			"live":              JSON{"mode": "dhcp", "address": "192.0.2.10/24", "interface": "br0", "gateway": "192.0.2.1", "dns": []string{"192.0.2.1"}, "search": nil},
			"interfaces":        []JSON{{"name": "br0", "addresses": []string{"192.0.2.10/24"}, "mac": "02:00:00:00:00:01", "default_route": true}},
			"managed_interface": "br0", "managed_interface_present": true, "pending": nil, "last_revert": nil, "default_window_s": 30},
		"getAddressLimits": JSON{"prefix_min": 8, "prefix_max": 30, "window_default_s": 30, "window_min_s": 10, "window_max_s": 300},
		"getNetwork":       JSON{"ports": plugs},
		"getSwitch": JSON{"running": JSON{"vlan_filtering": false, "stp": true, "second_uplink": "redundant", "ports": ports},
			"confirmed": nil, "pending": nil, "last_revert": nil, "default_window_s": 30, "link_speed_settings": true},
		"getSwitchPresets":  JSON{"limits": JSON{"vid_min": 1, "vid_max": 4094}, "presets": []JSON{{"name": "flat", "preset": JSON{"preset": "flat"}}}},
		"getSwitchMetrics":  JSON{"ports": JSON{"node1": JSON{"rx_bytes": 1, "tx_bytes": 2}}},
		"getSwitchMacs":     JSON{"entries": []JSON{{"port": "ge0", "mac": "02:00:00:00:00:02", "vlan": 1}}, "truncated": false},
		"getSwitchQos":      JSON{"supported": true, "ports": qos, "pending": false, "seconds": 0, "id": ""},
		"getTransferStatus": "Ready",
		"getConfig":         nil, // put together from the others, see answer
		"postBackup":        []byte("\x1f\x8bbackup"),
	}
}

func acmeOff() JSON {
	return JSON{"enabled": false, "directory_url": nil, "ca_bundle": nil, "names": []string{}, "eab_key_id": nil, "requested": 0, "finished": 0,
		"running": false, "waiting_for_clock": false, "last_attempt": nil, "last_error": nil, "last_success": nil, "next_attempt": nil}
}

func otlpOff() JSON {
	return JSON{"enabled": false, "endpoint": nil, "ca_certificate": nil, "header_names": []string{}, "include_kernel": true,
		"status": JSON{"queued": 0, "sent": 0, "dropped": 0, "last_error": nil, "last_success": nil}}
}

// Object is a setting that is a JSON object. Change it with the lock held.
func (b *Board) Object(operation string) JSON { return b.Settings[operation].(JSON) }

func (b *Board) list(operation string) []JSON { return b.Settings[operation].([]JSON) }

// export is GET /config.
func (b *Board) export() JSON {
	nodes := []JSON{}
	for i, node := range b.list("getNodes") {
		nodes = append(nodes, JSON{"id": i + 1, "name": node["name"], "module_name": node["module_name"], "uart_baud": node["uart_baud"]})
	}
	return JSON{"format_version": 1, "exported_at": when, "exported_from": JSON{"board_serial": serial, "firmware": "2.60.0"},
		"hostname": b.Object("getHostname")["on_next_boot"], "ntp_servers": b.Object("getNtp")["servers"], "nodes": nodes,
		"firmware_sources": b.Settings["getFirmwareSources"]}
}

func ok(body any) *Answer { return &Answer{Status: http.StatusOK, Body: body} }

func accepted(body any) *Answer { return &Answer{Status: http.StatusAccepted, Body: body} }

func done(*Board, Request) *Answer { return nil }

// changes is what each operation does to the settings. Without an answer of
// its own, an operation answers 204.
var changes = map[string]func(*Board, Request) *Answer{
	"postReset": done, "postNodeToMsd": done, "postUsbBoot": done, "postUsbBootClear": done, "postNetworkReset": done,

	"writeUart": func(*Board, Request) *Answer { return ok(nil) },
	"testOtlp":  func(*Board, Request) *Answer { return ok(JSON{"ok": true, "status": 200, "error": nil}) },

	"postBackup": func(b *Board, _ Request) *Answer { return ok(b.Settings["postBackup"]) },
	"postReload": func(b *Board, _ Request) *Answer { b.Restart(); return nil },
	"postReboot": func(b *Board, _ Request) *Answer {
		slots := b.Object("getFirmwareSlots")
		if staged, is := slots["staged"].(JSON); is {
			slots["running"].(JSON)["version"] = staged["version"]
			slots["staged"], slots["update_staged"] = nil, false
		}
		b.Restart()
		return nil
	},
	"repairStorage": func(b *Board, _ Request) *Answer {
		b.Object("getStorage")["state"], b.Object("getStorage")["repairable"] = "persistent", false
		b.Restart()
		return accepted(JSON{"rebooting": true})
	},
	"postSdcardFormat": func(b *Board, _ Request) *Answer { b.Settings["getSdcardFiles"] = []JSON{}; return nil },

	"postPower": func(b *Board, r Request) *Answer {
		for node, state := range r.Body {
			b.list("getPower")[0][node] = state
		}
		return nil
	},
	"postUsb": func(b *Board, r Request) *Answer {
		mode, usb := int(r.Body["mode"].(float64)), b.list("getUsb")[0]
		usb["node"] = fmt.Sprintf("Node %v", r.Body["node"].(float64)+1)
		usb["mode"] = []string{"Host", "Device"}[mode&1]
		usb["route"] = []string{"AlternativePort", "Bmc"}[mode>>2]
		return nil
	},
	"postUsbNode1": func(b *Board, r Request) *Answer {
		b.Settings["getUsbNode1"] = JSON{"response": []JSON{{"result": r.Body["alternative_port"]}}}
		return nil
	},
	"postHostname": func(b *Board, r Request) *Answer { b.rename(r.Body["name"]); return nil },
	"postNtp": func(b *Board, r Request) *Answer {
		b.Object("getNtp")["servers"] = strings.FieldsFunc(r.Body["servers"].(string), func(c rune) bool { return c == ',' })
		return nil
	},
	"postCooling": func(b *Board, r Request) *Answer {
		for _, fan := range b.list("getCooling") {
			if fan["device"] == r.Body["device"] {
				fan["overridden"] = r.Body["mode"] != "auto"
				if speed := r.Body["speed"]; speed != nil {
					fan["speed"] = speed
				}
				return nil
			}
		}
		return Refuse(http.StatusBadRequest, "no such cooling device")
	},
	"postConfig": func(b *Board, r Request) *Answer {
		applied := []string{}
		for field, value := range r.Body {
			if value == nil {
				continue
			}
			switch field {
			case "hostname":
				b.rename(value)
			case "ntp_servers":
				b.Object("getNtp")["servers"] = value
			case "firmware_sources":
				b.Settings["getFirmwareSources"] = value
			case "nodes":
				for _, item := range value.([]any) {
					node := item.(JSON)
					b.list("getNodes")[int(node["id"].(float64))-1] = JSON{"name": node["name"], "module_name": node["module_name"], "uart_baud": node["uart_baud"]}
				}
			default:
				continue
			}
			applied = append(applied, field)
		}
		slices.Sort(applied)
		return ok(JSON{"applied": applied, "skipped": []string{}, "failed": []string{}})
	},

	"setPassword": func(b *Board, r Request) *Answer {
		if r.Body["username"] != Username || r.Body["current_password"] != b.Password {
			return Refuse(http.StatusForbidden, "the current password is wrong")
		}
		b.Password = r.Body["new_password"].(string)
		b.Restart()
		return nil
	},
	"addSshKey": func(b *Board, r Request) *Answer {
		field := strings.Fields(r.Body["key"].(string))
		if len(field) < 2 {
			return Refuse(http.StatusBadRequest, "not a public key")
		}
		blob, err := base64.StdEncoding.DecodeString(field[1])
		if err != nil {
			return Refuse(http.StatusBadRequest, "not a public key")
		}
		sum, doc := sha256.Sum256(blob), b.Object("getSshKeys")
		key := JSON{"fingerprint": "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), "type": field[0],
			"comment": strings.Join(field[2:], " "), "bits": 256, "options": false, "cert_authority": false}
		keys := doc["keys"].([]JSON)
		known := slices.ContainsFunc(keys, func(k JSON) bool { return k["fingerprint"] == key["fingerprint"] })
		if !known {
			doc["keys"] = append(keys, key)
		}
		return ok(JSON{"added": !known, "key": key, "keys": len(doc["keys"].([]JSON))})
	},
	"removeSshKey": func(b *Board, r Request) *Answer {
		doc := b.Object("getSshKeys")
		before := doc["keys"].([]JSON)
		after := slices.DeleteFunc(slices.Clone(before), func(k JSON) bool { return k["fingerprint"] == r.Body["fingerprint"] })
		if len(after) == len(before) {
			return Refuse(http.StatusNotFound, "no such key")
		}
		doc["keys"] = after
		return ok(JSON{"removed": len(before) - len(after), "keys": len(after)})
	},
	"putClientCa": func(b *Board, r Request) *Answer {
		cert, count := certificate(r.Body["pem"])
		if cert == nil {
			return Refuse(http.StatusBadRequest, "no certificate in this PEM")
		}
		access := b.Object("getAccess")
		access["client_ca"] = JSON{"count": count, "fingerprint": Fingerprint(cert), "issuer": cert.Issuer.String(),
			"subject": cert.Subject.String(), "not_after": when}
		if name := r.Body["identity_header"]; name != nil {
			access["identity_header"] = JSON{"name": name, "source": "override"}
		}
		return accepted(JSON{"reload_required": true})
	},
	"deleteClientCa": func(b *Board, _ Request) *Answer {
		b.Object("getAccess")["client_ca"] = nil
		b.Object("getAccess")["identity_header"] = JSON{"name": "X-Forwarded-User", "source": "default"}
		return accepted(nil)
	},

	"putTlsCertificate": func(b *Board, r Request) *Answer {
		cert, count := certificate(r.Body["certificate"])
		if cert == nil {
			return Refuse(http.StatusBadRequest, "no certificate in this PEM")
		}
		tls := b.Object("getTlsCertificate")
		tls["source"], tls["fingerprint"], tls["chain_length"] = "installed", Fingerprint(cert), count
		tls["subject"], tls["issuer"] = cert.Subject.String(), cert.Issuer.String()
		return ok(tls)
	},
	"deleteTlsCertificate": func(b *Board, _ Request) *Answer {
		b.Settings["getTlsCertificate"] = defaults()["getTlsCertificate"]
		return ok(b.Settings["getTlsCertificate"])
	},
	"putTlsAcme": func(b *Board, r Request) *Answer {
		acme := b.Object("getTlsAcme")
		acme["enabled"], acme["directory_url"], acme["ca_bundle"] = true, r.Body["directory_url"], r.Body["ca_bundle"]
		acme["names"] = []any{}
		if names := r.Body["names"]; names != nil {
			acme["names"] = names
		}
		if eab, sent := r.Body["eab"]; sent {
			acme["eab_key_id"] = nil
			if eab != nil {
				acme["eab_key_id"] = eab.(JSON)["key_id"]
			}
		}
		return accepted(acme)
	},
	"deleteTlsAcme": func(b *Board, _ Request) *Answer {
		b.Settings["getTlsAcme"] = acmeOff()
		return ok(b.Settings["getTlsAcme"])
	},
	"renewTlsAcme": func(b *Board, _ Request) *Answer { return accepted(b.Settings["getTlsAcme"]) },

	"putOtlp": func(b *Board, r Request) *Answer {
		otlp := b.Object("getOtlp")
		for _, field := range []string{"enabled", "include_kernel", "ca_certificate"} {
			if value, sent := r.Body[field]; sent {
				otlp[field] = value
			}
		}
		if endpoint, sent := r.Body["endpoint"].(string); sent {
			if strings.Count(endpoint, "/") == 2 { // stored as a parsed URL
				endpoint += "/"
			}
			otlp["endpoint"] = endpoint
		}
		if headers, sent := r.Body["headers"].(JSON); sent {
			names := []string{}
			for name := range headers {
				names = append(names, name)
			}
			slices.Sort(names)
			otlp["header_names"] = names
		}
		return ok(otlp)
	},

	"postFirmwareSources": func(b *Board, r Request) *Answer {
		for _, source := range r.Body["sources"].([]any) {
			if source.(JSON)["enabled"] == nil {
				source.(JSON)["enabled"] = true
			}
		}
		b.Settings["getFirmwareSources"] = r.Body
		return nil
	},
	"postFirmwareInstall": func(b *Board, r Request) *Answer {
		b.stage(JSON{"version": r.Body["version"], "source": r.Body["source"], "staged_at": when})
		return nil
	},
	"postFirmwareUnstage": func(b *Board, _ Request) *Answer { b.stage(nil); return ok(b.Settings["getFirmwareSlots"]) },

	"startFlash": func(b *Board, r Request) *Answer { return b.start(r) },
	"startFirmwareUpgrade": func(b *Board, r Request) *Answer {
		b.stage(JSON{"file": r.Params.Get("file"), "source": "upload", "staged_at": when})
		return b.start(r)
	},
	"upload": func(b *Board, r Request) *Answer {
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		part, err := multipart.NewReader(bytes.NewReader(r.Raw), params["boundary"]).NextPart()
		if err != nil {
			return Refuse(http.StatusBadRequest, err.Error())
		}
		b.Uploaded, _ = io.ReadAll(part)
		b.Settings["getTransferStatus"] = JSON{"Done": []int{0, 0}}
		if fmt.Sprint(len(b.Uploaded)) != b.announced {
			b.Settings["getTransferStatus"] = JSON{"Error": "the upload is not as long as announced"}
		}
		return ok(nil)
	},
	"postUploadCancel": func(b *Board, _ Request) *Answer { b.Settings["getTransferStatus"] = "Ready"; return ok(nil) },

	"applyAddress": func(b *Board, r Request) *Answer {
		document := JSON{}
		for _, field := range []string{"mode", "address", "prefix", "gateway", "dns", "search"} {
			if value := r.Body[field]; value != nil && value != "" && fmt.Sprint(value) != "[]" {
				document[field] = value
			}
		}
		b.Object("getAddress")["pending"] = JSON{"token": "address-1", "document": document, "window_s": 30}
		b.old, b.Address = b.Address, b.Lease
		if document["mode"] == "static" {
			b.Address = document["address"].(string)
		}
		return &Answer{HangUp: true} // the old address is gone before the answer
	},
	"confirmAddress": func(b *Board, r Request) *Answer {
		view := b.Object("getAddress")
		pending, is := view["pending"].(JSON)
		if !is || r.Body["token"] != pending["token"] {
			return Refuse(http.StatusGone, "no such change is waiting")
		}
		view["running"], view["pending"] = pending["document"], nil
		if b.Both {
			b.Address = ""
		}
		return ok(nil)
	},
	"revertAddress": func(b *Board, _ Request) *Answer {
		b.Object("getAddress")["pending"], b.Address = nil, b.old
		return ok(nil)
	},

	"applySwitch": func(b *Board, r Request) *Answer {
		b.next = r.Body
		delete(b.next, "window_s")
		delete(b.next, "replace_hand_written")
		if preset := b.next["preset"]; preset != nil {
			b.next = defaults()["getSwitch"].(JSON)["running"].(JSON)
			b.next["vlan_filtering"] = preset != "flat"
		}
		return accepted(JSON{"token": "switch-1", "applied_at": when, "window_s": 30})
	},
	"confirmSwitch": func(b *Board, r Request) *Answer {
		if b.next == nil || r.Body["token"] != "switch-1" {
			return Refuse(http.StatusGone, "no such change is waiting")
		}
		b.Object("getSwitch")["running"], b.Object("getSwitch")["confirmed"], b.next = b.next, b.next, nil
		return ok(nil)
	},
	"revertSwitch": func(b *Board, _ Request) *Answer { b.next = nil; return ok(nil) },
	"changeSwitchQos": func(b *Board, r Request) *Answer {
		qos := b.Object("getSwitchQos")
		if r.Body["action"] == "test" {
			if fmt.Sprint(plain(qos["ports"])) != fmt.Sprint(r.Body["expected_ports"]) {
				return Refuse(http.StatusPreconditionFailed, "the policy is not the expected one")
			}
			b.before = qos["ports"]
			for _, port := range r.Body["ports"].([]any) {
				for _, way := range []string{"ingress", "egress"} { // the switch knows steps of 8 kbit/s
					port.(JSON)[way] = float64(int(port.(JSON)[way].(float64)) / 8 * 8)
				}
			}
			qos["ports"], qos["pending"], qos["seconds"], qos["id"] = r.Body["ports"], true, 120, "qos-1"
			return ok(qos)
		}
		if qos["pending"] != true || r.Body["id"] != qos["id"] {
			return Refuse(http.StatusGone, "no such trial")
		}
		if r.Body["action"] == "revert" {
			qos["ports"] = b.before
		}
		qos["pending"], qos["seconds"], qos["id"] = false, 0, ""
		return ok(qos)
	},
}

func (b *Board) rename(name any) {
	b.Settings["getHostname"] = JSON{"hostname": name, "on_next_boot": name}
	b.Object("getAbout")["hostname"] = name
}

func (b *Board) stage(image JSON) {
	slots := b.Object("getFirmwareSlots")
	slots["update_staged"] = image != nil
	slots["staged"] = nil
	if image != nil {
		slots["staged"] = image
	}
}

// start answers the beginning of a transfer: with a handle when the client
// uploads the file, with null when the board fetches it.
func (b *Board) start(r Request) *Answer {
	b.announced = r.Params.Get("length")
	if b.announced == "" {
		b.Settings["getTransferStatus"] = JSON{"Done": []int{0, 0}}
		return &Answer{Status: http.StatusOK, Body: null{}, Text: true}
	}
	b.Settings["getTransferStatus"] = JSON{"Transferring": JSON{"id": 1, "process_name": "flash", "size": 1, "cancelled": false, "bytes_written": 0}}
	return &Answer{Status: http.StatusOK, Body: JSON{"handle": 1}, Text: true}
}

// null is a body with the word null in it.
type null struct{}

func (null) MarshalJSON() ([]byte, error) { return []byte("null"), nil }

func certificate(text any) (*x509.Certificate, int) {
	var first *x509.Certificate
	count := 0
	rest := []byte(fmt.Sprint(text))
	for {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			return first, count
		}
		if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
			if first == nil {
				first = cert
			}
			count++
		}
	}
}

// Fingerprint is a certificate's SHA-256 as bmcd writes it.
func Fingerprint(cert *x509.Certificate) string {
	return strings.ReplaceAll(fmt.Sprintf("% X", sha256.Sum256(cert.Raw)), " ", ":")
}
