// A pretend API server for the benchmark, with nothing of any Kubernetes library in it.
// Every answer is made before the first request, so what is measured is the client.
//
//	/api/v1/namespaces/default/pods             a list of 5,000 pods, in one answer
//	/api/v1/namespaces/busy/pods?watch=1        20,000 changes to 1,000 pods, at once
//	/api/v1/namespaces/default/configmaps/menu  something small
//
// It prints its port, and ends when its input does.
package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
)

const Pods = 5000
const Changes = 20000

func pod(i, version int, namespace string) string {
	app := []string{"orders", "billing", "maps", "mail"}[i%4]
	return strings.NewReplacer("$APP", app, "$I", fmt.Sprintf("%05d", i), "$V", fmt.Sprint(version), "$NS", namespace, "$NODE", fmt.Sprint(i%40), "$IP", fmt.Sprintf("10.244.%d.%d", i%250, i/250+1), "$R", fmt.Sprint(i%3)).Replace(podText)
}

func main() {
	var list strings.Builder
	list.WriteString(`{"kind":"PodList","apiVersion":"v1","metadata":{"resourceVersion":"900000"},"items":[`)
	for i := range Pods {
		if i > 0 {
			list.WriteString(",")
		}
		list.WriteString(pod(i, 100000+i, "default"))
	}
	list.WriteString("]}\n")
	pods := []byte(list.String())

	var lines strings.Builder
	for n := range Changes {
		one := pod(n%1000, 200000+n, "busy")
		lines.WriteString(`{"type":"MODIFIED","object":{"kind":"Pod","apiVersion":"v1",` + one[1:] + "}\n")
	}
	changes := []byte(lines.String())
	small := []byte(`{"kind":"ConfigMap","apiVersion":"v1","metadata":{"name":"menu","namespace":"default","uid":"0b0f7a52-6f3c-4a53-9b43-000000000001","resourceVersion":"812","creationTimestamp":"2026-12-17T14:03:22Z","labels":{"app":"shop"}},"data":{"latte":"5.25","croissant":"3.75","city":"Montréal"}}` + "\n")
	empty := []byte(`{"kind":"PodList","apiVersion":"v1","metadata":{"resourceVersion":"150000"},"items":[]}` + "\n")

	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, body []byte) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.Write(body)
	}
	mux.HandleFunc("/api/v1/namespaces/default/pods", func(w http.ResponseWriter, r *http.Request) { answer(w, pods) })
	mux.HandleFunc("/api/v1/namespaces/default/configmaps/menu", func(w http.ResponseWriter, r *http.Request) { answer(w, small) })
	mux.HandleFunc("/api/v1/namespaces/busy/pods", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("sendInitialEvents") != "" {
			// As a cluster without that feature: every client asks for the list then.
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(422)
			io.WriteString(w, `{"kind":"Status","apiVersion":"v1","metadata":{},"status":"Failure","message":"sendInitialEvents is forbidden for watch unless the WatchList feature gate is enabled","reason":"Invalid","code":422}`)
			return
		}
		if q.Get("watch") == "" {
			answer(w, empty)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(changes)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	fmt.Println(listener.Addr().(*net.TCPAddr).Port)
	go http.Serve(listener, mux)
	io.Copy(io.Discard, os.Stdin)
}
