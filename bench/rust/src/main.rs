// The same work as speed.bx with kube: what|who|ms|answer.
use futures::StreamExt;
use k8s_openapi::api::core::v1::{ConfigMap, Pod};
use kube::runtime::{WatchStreamExt, reflector, watcher};
use kube::{Api, Client, Config, api::ListParams};
use std::time::Instant;

fn say(what: &str, start: Instant, answer: i64) {
    println!("{what}|Rust|{:.3}|{answer}", start.elapsed().as_secs_f64() * 1000.0);
}

fn restarts(p: &Pod) -> i64 {
    p.status.as_ref().unwrap().container_statuses.as_ref().unwrap()[0].restart_count as i64
}

async fn get(maps: &Api<ConfigMap>) -> i64 {
    maps.get("menu").await.unwrap().data.unwrap().len() as i64
}

#[tokio::main]
async fn main() {
    let address = std::env::args().nth(1).unwrap();
    let client = Client::try_from(Config::new(address.parse().unwrap())).unwrap();
    let maps: Api<ConfigMap> = Api::namespaced(client.clone(), "default");
    get(&maps).await;

    for _ in 0..3 {
        let start = Instant::now();
        let pods: Api<Pod> = Api::namespaced(client.clone(), "default");
        let list = pods.list(&ListParams::default()).await.unwrap();
        say("a list of 5,000 pods", start, list.items.iter().map(restarts).sum());
    }

    {
        let start = Instant::now();
        let pods: Api<Pod> = Api::namespaced(client.clone(), "busy");
        let (reader, writer) = reflector::store::<Pod>();
        let mut news = std::pin::pin!(reflector(writer, watcher(pods, watcher::Config::default())).applied_objects());
        let mut count = 0;
        let mut sum = 0;
        while count < 20_000 {
            sum += restarts(&news.next().await.unwrap().unwrap());
            count += 1;
        }
        assert_eq!(reader.len(), 1000);
        say("20,000 changes kept in memory", start, sum);
    }

    {
        let start = Instant::now();
        let mut sum = 0;
        for _ in 0..2000 {
            sum += get(&maps).await;
        }
        say("2,000 small calls, one after another", start, sum);
    }

    let start = Instant::now();
    let mut all = Vec::new();
    for _ in 0..16 {
        let maps = maps.clone();
        all.push(tokio::spawn(async move {
            let mut sum = 0;
            for _ in 0..1000 {
                sum += get(&maps).await;
            }
            sum
        }));
    }
    let mut sum = 0;
    for one in all {
        sum += one.await.unwrap();
    }
    say("16,000 small calls, 16 at once", start, sum);
}
