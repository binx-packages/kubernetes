// The same work as speed.bx with client-go: what|who|ms|answer.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
)

func say(what string, start time.Time, answer int64) {
	fmt.Printf("%s|Go|%.3f|%d\n", what, float64(time.Since(start).Microseconds())/1000, answer)
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	ctx := context.Background()

	// Without its own limit of requests in a second, which would be all that's measured,
	// and with the 25 connections kept open that client-go has with TLS: for plain HTTP it
	// takes Go's default, which keeps 2 and opens thousands here.
	client, err := kubernetes.NewForConfig(&rest.Config{Host: os.Args[1], QPS: -1, Transport: &http.Transport{MaxIdleConnsPerHost: 25}})
	must(err)
	maps := client.CoreV1().ConfigMaps("default")
	get := func() int64 {
		m, err := maps.Get(ctx, "menu", metav1.GetOptions{})
		must(err)
		return int64(len(m.Data))
	}
	get()

	for range 3 {
		start := time.Now()
		list, err := client.CoreV1().Pods("default").List(ctx, metav1.ListOptions{})
		must(err)
		restarts := int64(0)
		for _, p := range list.Items {
			restarts += int64(p.Status.ContainerStatuses[0].RestartCount)
		}
		say("a list of 5,000 pods", start, restarts)
	}

	{
		start := time.Now()
		factory := informers.NewSharedInformerFactoryWithOptions(client, 0, informers.WithNamespace("busy"))
		informer := factory.Core().V1().Pods().Informer()
		var count, restarts atomic.Int64
		done := make(chan struct{})
		take := func(o any) {
			restarts.Add(int64(o.(*v1.Pod).Status.ContainerStatuses[0].RestartCount))
			if count.Add(1) == 20000 {
				close(done)
			}
		}
		_, err := informer.AddEventHandler(cache.ResourceEventHandlerFuncs{AddFunc: take, UpdateFunc: func(_, o any) { take(o) }})
		must(err)
		stop := make(chan struct{})
		factory.Start(stop)
		<-done
		say("20,000 changes kept in memory", start, restarts.Load())
		close(stop)
	}

	{
		start := time.Now()
		sum := int64(0)
		for range 2000 {
			sum += get()
		}
		say("2,000 small calls, one after another", start, sum)
	}

	{
		start := time.Now()
		var sum atomic.Int64
		var all sync.WaitGroup
		for range 16 {
			all.Go(func() {
				for range 1000 {
					sum.Add(get())
				}
			})
		}
		all.Wait()
		say("16,000 small calls, 16 at once", start, sum.Load())
	}
}
