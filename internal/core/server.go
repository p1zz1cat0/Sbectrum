package core

import (
	"encoding/json"
	"html/template"
	"net/http"
	"strings"
)

func Serve(root string, port uint16, ready func(string)) error {
	listener, err := listenWeb(port)
	if err != nil {
		return err
	}
	defer listener.Close()
	ready(localWebURL(listener) + "/")
	return http.Serve(listener, Handler(root))
}

func Handler(root string) http.Handler {
	mux := http.NewServeMux()
	for _, kind := range []string{"files", "features", "guides", "orphans"} {
		kind := kind
		mux.HandleFunc("/api/"+kind, func(w http.ResponseWriter, r *http.Request) {
			var value any
			var err error
			switch kind {
			case "files":
				value, err = ListFiles(root, FileFilter{})
			case "features", "guides":
				value, err = ListRegistry(root, kind, r.URL.Query().Has("all"))
			case "orphans":
				value, err = ListOrphans(root)
			}
			writeHTTPJSON(w, struct {
				Kind  string `json:"kind"`
				Items any    `json:"items"`
			}{kind, value}, err)
		})
	}
	mux.HandleFunc("/api/query/", func(w http.ResponseWriter, r *http.Request) {
		value, err := Query(root, strings.TrimPrefix(r.URL.Path, "/api/query/"), r.URL.Query().Has("all"))
		writeHTTPJSON(w, value, err)
	})
	for _, prefix := range []string{"doc", "feature", "guide"} {
		prefix := prefix
		mux.HandleFunc("/"+prefix+"/", func(w http.ResponseWriter, r *http.Request) {
			value, err := Query(root, strings.TrimPrefix(r.URL.Path, "/"+prefix+"/"), r.URL.Query().Has("all"))
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			data, _ := json.MarshalIndent(value, "", "  ")
			const detail = `<!doctype html><meta charset="utf-8"><title>Sbectrum</title><style>body{font:16px system-ui;max-width:900px;margin:40px auto;padding:0 20px}pre{white-space:pre-wrap}</style><p><a href="/">← Sbectrum</a></p><pre>{{.}}</pre>`
			_ = template.Must(template.New("detail").Parse(detail)).Execute(w, string(data))
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		items, err := ListFiles(root, FileFilter{})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		const page = `<!doctype html><meta charset="utf-8"><title>Sbectrum</title><style>body{font:16px system-ui;max-width:900px;margin:40px auto;padding:0 20px}li{margin:.5rem 0}code{color:#765}</style><h1>Sbectrum</h1><ul>{{range .}}<li><code>{{.Path}}</code>{{if .Stale}} — stale{{end}}</li>{{end}}</ul>`
		_ = template.Must(template.New("index").Parse(page)).Execute(w, items)
	})
	return mux
}

func writeHTTPJSON(w http.ResponseWriter, value any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = encoder.Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = encoder.Encode(value)
}
