# kubernetes

A Kubernetes cluster from a [BinX](https://binx-lang.org) program: reading and changing what is in it, following what happens, and controllers that keep it as it should be.

```
import kubernetes

fn main() -> ! {
  let cluster = kubernetes.connect()       // ~/.kube/config, KUBECONFIG, or the pod it runs in

  for pod in cluster.pods().labels({"app": "orders"}).list() {
    print("{pod.metadata.name} on {pod.spec.nodeName ?? "no node yet"}")
  }
  let _ = cluster.deployments().scale_to("orders", 3)
}
```

> **Not tried against a real cluster yet.** Everything here is tested against servers that the tests make: a pretend cluster, and servers with TLS, proxies and wrong answers. They follow Kubernetes' published documentation and API description (v1.38.0). Try it on a cluster that may break first, and [tell us](https://github.com/binx-packages/kubernetes/issues) what differs.

## Contents

- [Installing](#installing)
- [Finding the cluster](#finding-the-cluster)
- [Resources](#resources)
- [Changing things](#changing-things)
- [Whole files](#whole-files)
- [Any kind, and your own](#any-kind-and-your-own)
- [Following what happens](#following-what-happens)
- [Controllers](#controllers)
- [Logs, commands and ports](#logs-commands-and-ports)
- [Webhooks](#webhooks)
- [Who may do what](#who-may-do-what)
- [Failures](#failures)
- [Settings](#settings)
- [Testing your program](#testing-your-program)
- [Compared with Go and Rust](#compared-with-go-and-rust)
- [Limits](#limits)
- [Speed](#speed)
- [Tests](#tests)

## Installing

```
binx add github.com/binx-packages/kubernetes
binx allow kubernetes          # the network, files (kubeconfig) and the environment
```

## Finding the cluster

`kubernetes.connect()` looks where `kubectl` does: the files that `KUBECONFIG` names, merged, then `~/.kube/config`, then the account that Kubernetes gives to a pod.

| Function | Gives |
|---|---|
| `kubernetes.connect()` | The cluster found as above. |
| `kubernetes.connect_with(Finding(context: "staging"))` | The same, with your choices: `files`, `context`, `cluster`, `user`, `namespace`, `run_plugin`, `public_only`, `account`. |
| `kubernetes.in_cluster(Finding())` | Only as the pod that the program runs in. Its token is read again every minute, because Kubernetes renews it. |
| `kubernetes.at("https://203.0.113.7:6443")` | An address you give: add `with_token`, `with_ca`, ... |
| `kubernetes.kubeconfig()`, `kubeconfig_of(paths)` | The files themselves: `contexts()`, `cluster_names()`, `current`, `cluster_of("staging")`. |
| `kubernetes.use_context(path, "staging")` | Changes the current context of a file, and nothing else in it. |

Certificates, keys and tokens may be in the file or in files it names; `proxy-url`, `tls-server-name` and impersonation work.

### Programs that give a token

The kubeconfig of a cluster at Amazon, Google or Microsoft names a program to run (`exec`). **This package runs no program by itself**: yours says which may run, with a function of a few lines ([examples/plugin.bx](examples/plugin.bx)):

```
fn run_plugin(p: Plugin) -> String! {
  if p.command != "aws" {
    return Forbidden("this program doesn't run {p.command}")
  }
  command.new(p.command).args(p.args).run()?.check()?.output()
}

let cluster = kubernetes.connect_with(Finding(run_plugin: run_plugin))
```

What it answers is kept until just before it expires. Without the function, such a kubeconfig is a failure that names the program.

### A kubeconfig from somebody else

**A kubeconfig is a program in disguise.** It can name commands to run on your computer, files to read and send, and an address inside of your network. One that a visitor uploads goes through `kubernetes.read_kubeconfig(text)`: it refuses any file or command (`Forbidden`), and only takes what is inside of the text. Add `public_only()` so that it can't reach your own network:

```
let cluster = kubernetes.read_kubeconfig(upload)?.cluster()?.public_only()
```

## Resources

Each kind has a method on the cluster, named like in `kubectl`: `pods()`, `deployments()`, `config_maps()`, `cron_jobs()`, `persistent_volume_claims()`, ... It gives an `Api`, and the methods of an `Api` are the same for every kind.

```
let pods = cluster.pods()                        // of the cluster's namespace
let all = cluster.pods().everywhere()            // of all of them
let montreal = cluster.pods().in_namespace("montreal")
```

| Method | What it does |
|---|---|
| `get(name)` | One; `NotFound` when it isn't there. |
| `find(name)` | One, or `none`. |
| `list()` | All of them, asked for in pages of 500. |
| `listed()`, `page(count, continue)` | The same with the list's own metadata; one page at a time. |
| `each(fn(pod) -> ! { ... })` | One after another, with only a page in memory. |
| `labels({"app": "web"})`, `labels_matching("app in (web,api)")`, `selected_by(selector)`, `fields("spec.nodeName=node-1")` | Only those. |
| `page_size(n)`, `at_most(n)`, `at_version("0")` | How a list is asked for: 0 for everything in one answer; a limit (a million); an older state from the server's memory. |
| `only_metadata()` | Only the metadata of each: less to send and to read. |

The types have the fields of the manifests, with the same names: `pod.spec.containers[0].image`. A list or a map that's missing is empty; anything else that may be missing is a `T?`. Known choices are enums (`"Always"` is checked when it compiles, and the editor lists them); one that this version doesn't know is `none`. A quantity (`"500m"`) and a port that may be a name are texts.

**With a type**: the core (pods, services, config maps, secrets, nodes, namespaces, events, volumes and their claims, service accounts, quotas, limit ranges, endpoints, replication controllers), apps, batch, autoscaling, networking, policy, RBAC, storage classes, leases, endpoint slices, priority classes and certificate requests. One more is a command: `binx run tools/resources.bx add storage.k8s.io/v1 CSIDriver`. Every other kind works [as JSON or as your own type](#any-kind-and-your-own).

Four functions do the same work on what your program already holds, without asking the cluster:

| | |
|---|---|
| `kubernetes.selector_matches(selector, labels)` | Whether these labels are ones the selector of a deployment, a job or a policy takes. |
| `kubernetes.selector_text(selector)` | That selector as text, to keep, to print, or to give to `labels_matching`. |
| `kubernetes.labels_text(labels)` | `app=web,tier=front` for `{"app": "web", "tier": "front"}`. A name or a value that can't be a label's is an error. |
| `kubernetes.key_of(resource.metadata)` | A resource's name with its namespace, `montreal/web`: a good key for a `Map`, and what a controller is given. |

## Changing things

```
let menu = ConfigMap(metadata: ObjectMeta(name: "menu"), data: {"latte": "5.25"})
cluster.config_maps().create(menu)?

cluster.deployments().change("orders", fn(d: Deployment) -> Deployment! {
  var next = d
  next.spec.replicas = 3
  next
})?
```

| Method | What it does |
|---|---|
| `create(value)` | A new one. `Conflict` when it's there. |
| `change(name, how)` | Reads it, calls `how`, and sends only what is different. When somebody else was quicker it starts again. **Prefer this one**: fields that this package doesn't know stay as they are (but for those inside a list that changed: a list is sent whole). |
| `create_or_change(start, how)` | The same, and makes it first when it isn't there. |
| `apply(value)` | Server-side apply: these fields are yours. `as_manager("orders")` says who you are, `force()` takes fields from another. |
| `replace(value)` | All of it, as it was read before: `Conflict` when it changed since. Fields that this package doesn't know are lost. |
| `merge(name, change)`, `merge_lists(name, change)` | A merge patch, and a strategic one, from any value that becomes JSON: `{"spec": {"replicas": 3}}`. |
| `patch_steps(name, steps)`, `patch(name, type, text)` | A JSON patch of the package `jsonpatch`; any patch as text. |
| `delete(name)`, `delete_if_there(name)`, `delete_with(name, Deleting(...))`, `delete_all(Deleting())` | With `grace_seconds`, `propagation`, and only if it's still this `uid` or `resource_version`. |
| `scale(name)`, `scale_to(name, 3)` | How many copies. |
| `status()`, `part("approval")` | The same methods for one part of a resource: `cafes.status().replace(cafe)`. |
| `dry_run()`, `checking("Strict")` | The server says what would happen; it refuses fields it doesn't know. |
| `add_finalizer`, `remove_finalizer`, `owner(value)`, `reference(value)` | For controllers. |

And for some kinds: `pods().evict(name)`, `deployments().restart(name)` (stateful and daemon sets too), `nodes().cordon(name)` and `uncordon(name)`, `service_accounts().new_token(name, seconds, audiences)`.

**Secrets** are `#[Sensitive]`: a log or `json.encode` shows `"[hidden]"`. `create`, `replace`, `apply` and `change` send them whole. `merge` with a value that holds a hidden secret is refused rather than writing `[hidden]` over your password.

## Whole files

```
for one in cluster.apply_yaml(fs.read("shop.yaml")) {
  print("{one.kind} {one.namespace}/{one.name}")
}
cluster.delete_yaml(fs.read("shop.yaml"))?
```

Several documents, `kind: List`, and any kind that the cluster has, in the order of the file. A kind and the first resource of it may be in the same file. A failure says which resource it was. `apply_yaml_with(text, Applying(manager: "deploy", force: true, dry_run: true))` has the settings. YAML is version 1.2, so `no` and `yes` are texts, not true and false.

## Any kind, and your own

As JSON, by asking the cluster what it has:

```
let certificates = cluster.resource("cert-manager.io/v1", "Certificate")?
for c in certificates.list() {
  print((c.path("metadata.name") ?? jsonvalue.Null).as_string() ?? "")
}
```

`cluster.values(kind)` does the same without asking, `cluster.api_versions()`, `kinds("apps/v1")` and `kind_of("apps/v1", "Deployment")` say what there is, and `cluster.version()` which Kubernetes it is.

As a type of yours, with everything that the others have:

```
#[Resource(group: "cafe.example.com", version: "v1", resource: "cafes")]
type Cafe {
  metadata: ObjectMeta = ObjectMeta()
  spec: CafeSpec = CafeSpec()
}

let cafes = Cafe.on(cluster)
cafes.get("plateau")?
```

The definition that a cluster needs is made from the type:

```
#[Described(description: "A coffee shop")]
type CafeSpec {
  #[Rule(description: "How many tables", minimum: 1, maximum: 40, required: true)]
  tables: Int = 1
}

cluster.define(cafes.target.kind, Definition(CafeSpec.schema(), short_names: ["cf"]), 30_000)?
```

`define` waits until the cluster knows the kind. `Rule` also has `choices`, `pattern`, `longest`; a field that is a type of your own gets its schema with `with_part("address", Address.schema())` or `with_list("tables", Table.schema())`.

## Following what happens

A connection to a cluster ends every few minutes, and now and then the cluster forgets the past. All of these go on by themselves: from the last state they saw, with a pause that grows when the cluster is away, and with a new list when the answer is `410 Gone`.

```
let pods = cluster.pods().store()            // a copy in memory, kept up to date
print("{pods.len()} pods, and web is {pods.get("web")}")

let done = cluster.jobs().wait_for("backup", 600_000, kubernetes.job_is_complete)
```

| Method | What it does |
|---|---|
| `store()`, `store_with(Keeping(...))` | A copy in memory: `get`, `list`, `len`, `matching`, `by(index, value)`. `Keeping` has `indexes`, `on_news`, `on_trouble`, `start_ms`. `listen` lets several parts of a program share one. |
| `watch()`, `watch_with(Watching(...))` | A channel of changes: `Everything(items)`, `Applied(item)`, `Deleted(item)`, `Trouble(error)`. |
| `follow(Watching(), give)` | The same, calling a function in this process, for ever. |
| `wait_for(name, ms, wanted)`, `wait_until_gone(name, ms)` | Until your function says yes. Ready ones: `pod_is_ready`, `pod_is_running`, `pod_is_done`, `deployment_is_ready`, `stateful_set_is_ready`, `daemon_set_is_ready`, `job_is_complete`, `job_has_failed`. |

`Watching(streamed: true)` gets the first ones through the watch too (WatchList), lighter for a cluster with very many. They end with the process that asked for them.

## Controllers

A controller calls your function with a resource whenever it, or something it owns, changes. The function looks at how things are and does what is missing.

```
fn look(shop: Deployment) -> Next! {
  ...
  kubernetes.Done                 // or kubernetes.Again(60_000): once more in a minute
}

kubernetes.controller(cluster.deployments().everywhere(), look)
  .owns(cluster.pods().everywhere())
  .run()
```

- One name is with one worker at a time, however often it changes; `Settings(workers: 4)` looks at four names at once.
- A failure, a panic, or more than `timeout_ms` is tried again, after 100 ms, then twice as long each time, up to 5 minutes.
- What changes now goes before what was there at the start, or comes again with `again_every_ms`.
- `watches(api, keys)` for things that it doesn't own, `only_when(...)` and `only_when_wanted_state_changes()` to skip changes, `on_gone` and `on_trouble` to hear of them.
- `reading(store)`, `owns_from(store)` and `watches_from(store, keys)` take stores that you have: several controllers then share one copy and one watch.
- `start()` instead of `run()` gives a `Running`: `counts()`, `is_alive(ms)` for a liveness probe, `look_at("montreal/web")`, `stop()`.

[examples/cafes.bx](examples/cafes.bx) is a whole one, with a kind of its own.

**Work outside of the cluster** (an account, a bucket) needs a finalizer, so that it's cleaned before the resource goes: `kubernetes.with_finalizer(api, item, "cafe.example.com/account", work, clean)`.

**Of several copies, one works**: `kubernetes.lead(cluster, Leading("cafe-controller"), fn() -> ! { ... })` waits for its turn, runs the function while it holds the lease, and stops it at once when the lease is lost.

**Events** that `kubectl describe` shows: `kubernetes.recorder(cluster, "cafe-controller").tell(api.reference(item), "Normal", "Opened", "The shop is open")`. The same one again is counted, not written twice.

## Logs, commands and ports

```
let pods = cluster.pods()
print(pods.logs_with("web", Logs(tail: 100)))
pods.follow_logs("web", Logs(), fn(line: String) -> ! { print(line) })

let done = pods.exec("web", ["ls", "-l", "/data"])
print("{done.code}: {done.output}{done.complaints}")

let door = pods.forward("web", 80, 8000)     // 127.0.0.1:8000 is port 80 of the pod
```

The words of a command go apart, and no shell looks at them. `exec_with(name, Command(...))` has `container`, `input`, `timeout_ms` and `max_output`; `session(name, command)` and `attach(name, how)` are for talking with a program while it runs (`receive`, `write`, `resize`, `end_input`). `connect(name, port)` is one connection to a port, without a port of this computer.

## Webhooks

Answers for a cluster that asks before it keeps something. Your own `http` server gets the request ([examples/rules.bx](examples/rules.bx)):

```
fn check(req: http.Request) -> http.Response {
  kubernetes.admit(cluster.pods(), req, fn(asked) => decide(asked))
}
```

`decide` answers `Allow`, `AllowWith(["a warning"])`, `Deny("why")`, or `Instead(pod)` with the resource as it should be. `kubernetes.convert(req, turn)` turns resources between the versions of a kind, and `kubernetes.authenticate(req, who)` says whose token it is.

## Who may do what

`cluster.can(Question("delete", "pods", namespace: "montreal"))` asks for this program, `can_person(person, question)` for somebody else, `who_am_i()` who the cluster takes it for, and `check_token(token, audiences)` whose token that is.

## Failures

Kubernetes' own words, as a kind you can match on:

```
let pod = cluster.pods().get("web") catch NotFound {
  return
}
```

| Kind | When |
|---|---|
| `NotFound` | No such resource, or kind. |
| `Conflict` | It's there already, or changed since it was read. |
| `Invalid` | The request is refused as it is; the failure's `fields` name what is wrong with it. |
| `Unauthorized`, `Forbidden` | The cluster doesn't know you, or doesn't allow it. |
| `Unavailable` | The cluster is busy, is starting, or can't be reached. |

`kubernetes.reason_of(e)` gives Kubernetes' own reason when a kind isn't enough. No failure holds a token, a password or the contents of a file.

A request is tried up to 5 times: when the cluster says that it's busy (429), or when to come back (`Retry-After`). A lost connection or another `5xx` is tried again only for reading: a `create` that may have worked isn't sent twice.

## Settings

Each gives another cluster value; copies are cheap, and every process of a program may use the same one.

`in_namespace(name)`, `with_token`, `with_token_file`, `with_identity(Identity(...))` (certificates, a name and a password), `with_ca(path)`, `with_server_name(name)`, `with_proxy(address)` (`http://`, `socks5://`), `public_only()`, `with_timeout(ms)` (30 s), `with_connect_timeout(ms)` (10 s), `with_max_size(bytes)` (1 GB), `with_attempts(n)` (5), `with_rate(per_second, burst)` (no limit), `with_agent(name)`, `impersonate(Impersonation("ada", groups: ["team"]))`, `on_warning(tell)`, and `traced(start, end)`, which calls your tracer around each request, as in the package [aws](https://github.com/binx-packages/aws). `ask(Ask(path: "/metrics"))` is any other request, with all of the above.

## Testing your program

`kubernetes.pretend()` is a cluster in the program's memory, for tests: names, versions, conflicts, patches, selectors, pages, watches, finalizers and owners work as in a real one. No pod runs in it.

```
fn test_the_shop() -> ! {
  let there = kubernetes.pretend()
  there.set('{apiVersion: v1, kind: Pod, metadata: {name: web}, status: {phase: Running}}')
  assert_eq(shop.open_pods(there.cluster()), 1)
}
```

`fail(code, reason, message, times, wait_seconds)` makes requests fail, `drop_watches()` and `forget()` do what a cluster does now and then, `requests()` says what was asked. `pretend_with(Pretending(...))` has `kinds` of yours, `logs`, an answer to `exec`, `ports`, `tokens`, and what is `forbidden`.

## Compared with Go and Rust

Go is client-go 0.38 with controller-runtime 0.25; Rust is kube 5.3 with kube-runtime.

| | Go | Rust | here |
|---|---|---|---|
| kubeconfig: merged files, contexts, certificates, tokens, proxies | yes | yes | yes |
| inside of a pod, with renewed tokens | yes | yes | yes |
| `exec` programs for tokens | yes | yes | yes, by a function you give |
| tokens from OIDC or Google by itself (`auth-provider`, removed from `kubectl`) | OIDC | with a feature | no: `with_identity`, or an `exec` program |
| skipping the check of certificates | yes | yes | no, see [Limits](#limits) |
| types of every built-in resource | yes | yes | the daily ones; one more is a command |
| any resource without a type, discovery | yes | yes | yes |
| get, list, pages, create, replace, four kinds of patch, delete, delete many | yes | yes | yes |
| server-side apply, dry run, field checking | yes | yes | yes |
| status, scale, and any other part | yes | yes | yes |
| only the metadata | yes | yes | yes |
| change with retries on a conflict | yes (`retry`) | yes (`Entry`) | yes, sending only the difference |
| applying a whole YAML file | by hand | by hand | yes |
| watch with bookmarks, `410 Gone`, pauses | yes | yes | yes |
| first list through the watch (WatchList) | yes | yes | yes |
| copy in memory with indexes, shared by several parts | yes | yes | yes |
| controllers: queue, workers, pauses, owned resources, filters | yes | yes | yes |
| what changes now before the first list | yes | no | yes |
| finalizers | yes | yes | yes |
| leader election | yes | other crates | yes |
| events | yes | yes | yes |
| waiting for a condition | yes | yes | yes |
| logs, exec, attach, port-forward | yes | yes | yes |
| evict, restart, cordon, tokens of accounts | in part | yes | yes |
| definitions of your own kinds from a type | another tool | yes | yes |
| admission, conversion | yes | yes | yes |
| token webhook | yes | no | yes |
| may I?, who am I? | by hand | by hand | yes |
| limit of requests in a second | yes | by hand | yes |
| tracing each request | yes | yes | yes |
| metrics ready for Prometheus | yes | by hand | `counts()`, for the package [observe](https://github.com/binx-packages/observe) |
| a pretend cluster for tests | in part | no | yes |
| starting a real control plane for tests (`envtest`) | yes | no | no |
| protobuf instead of JSON | yes | no | no |

## Limits

- **Certificates are always checked.** `insecure-skip-tls-verify: true` is a failure that says so: BinX has no way to skip it. Give the authority with `certificate-authority` or `with_ca`.
- **`exec`, `attach` and `port-forward` can't go through `proxy-url`, nor use `tls-server-name`**: BinX's WebSockets can't take a connection that's made already. Every other request can, with a connection for each one.
- **`end_input()` needs Kubernetes 1.30.** An older cluster can't be told that the input ends, and the failure says it.
- **JSON only**, no protobuf: Go is lighter on a cluster with very many resources.
- **No legacy `auth-provider`** in a kubeconfig: `kubectl` has removed it too.
- **Building takes about 25 seconds.** Today's BinX looks through every name of a package while it checks a program, and this one has about 500. It's known, and a matter of the compiler.
- A field that can hold anything (`x: JSON`) isn't in the types: read such a resource as JSON.

## Speed

The same work against the same pretend API server (written in Go without any Kubernetes library, every answer made beforehand), in milliseconds, on an Apple M1 with macOS. "Tuned" is `binx build --unchecked`. Seven runs of each program, taking turns, the best and the middle one: `bench/run.sh`. The load was 2.8 at the start, from other programs.

| ms, best / middle | kubernetes | kubernetes (tuned) | Rust | Go |
|---|---|---|---|---|
| a list of 5,000 pods | 61 / 79 | 65 / 76 | 63 / 68 | 283 / 299 |
| 20,000 changes kept in memory | 404 / 466 | 369 / 409 | 377 / 384 | 2,321 / 2,393 |
| 2,000 small calls, one after another | 104 / 109 | 102 / 110 | 151 / 159 | 156 / 159 |
| 16,000 small calls, 16 at once | 225 / 244 | 225 / 247 | 210 / 227 | 325 / 344 |

Rust is kube 5.3.0 with kube-runtime and k8s-openapi 0.29.0 (Rust 1.100.1, LTO); Go is client-go 0.38.0 (Go 1.27.0), without its limit of requests in a second and with the 25 open connections that it keeps with TLS. A pod is 4 KB of JSON; the changes are to 1,000 of them, kept up to date in a store, a reflector and an informer. All gave the same answers.

- **Faster than Go in every line**: about four times for the list, five times for the changes, and by a third for small calls. Against a real cluster Go can ask for protobuf instead of JSON, which is lighter; that wasn't measured.
- **Faster than Rust** by a third for small calls one after another.
- **As fast as Rust, or a little slower**, in the rest: the best runs are within a few percent, the middle ones up to a fifth behind. A long list and a busy watch are read by several cores here and by one in Rust, so this package uses more of the processor for the same time, and falls behind on a machine that's busy with something else.

## Tests

`./test.sh` runs them, and requires every line to run. They reach no cluster and read no kubeconfig of yours. Each type that the tool makes is tested with all of its fields.

## License

[Apache License 2.0](LICENSE). The types are made from Kubernetes' API description: see [NOTICE](NOTICE).
