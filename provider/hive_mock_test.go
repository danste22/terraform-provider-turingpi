package provider

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func requestParams(r *http.Request) url.Values {
	values := r.URL.Query()
	if r.Body == nil {
		return values
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil || len(raw) == 0 {
		return values
	}
	r.Body = io.NopCloser(strings.NewReader(string(raw)))
	form, err := url.ParseQuery(string(raw))
	if err != nil {
		return values
	}
	for k, vs := range form {
		for _, v := range vs {
			values.Add(k, v)
		}
	}
	return values
}

func hiveJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func hiveAbout() aboutDocument {
	return aboutDocument{
		API:         "1.0.0",
		Version:     "2.59.0",
		BmcdVersion: "2.59.0",
		Buildroot:   "2025.02",
		Buildtime:   "2024-01-15T10:30:00Z",
		Hostname:    "turingpi",
		Kernel:      "6.18.67",
	}
}

func hivePower(n1, n2, n3, n4 string) []nodePower {
	return []nodePower{{Node1: n1, Node2: n2, Node3: n3, Node4: n4}}
}

func hiveUSB(mode, node, route string) []usbState {
	return []usbState{{Mode: mode, Node: node, Route: route, BusType: "usb"}}
}

func hiveSDCard(total, use, free int64) []sdcardInfo {
	return []sdcardInfo{{Total: total, Use: use, Free: free}}
}

func hiveInfo() boardInfoDocument {
	return boardInfoDocument{
		IP: []networkInterface{{Device: "eth0", IP: "192.168.1.100", MAC: "00:11:22:33:44:55"}},
		Storage: []storageDevice{{
			Name: "bmc", Total: 1073741824, Free: 536870912, Used: 536870912,
		}},
	}
}
