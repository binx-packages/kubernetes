# Contributing to kubernetes

Thanks for helping! kubernetes is BinX's package for talking to a Kubernetes cluster, and for writing controllers.

## Reporting a problem or an idea

Questions and open-ended ideas go to the [discussions board](https://github.com/orgs/binx-lang/discussions), shared by every BinX repository. For a bug or a concrete change, use the issue forms: they ask for what's needed to act on it. A program that shows the problem against `kubernetes.pretend()` is the best report there is. Never paste a kubeconfig, a token, a certificate or the names of your own cluster. Search the issues first; it may already be there. A security problem (a secret that shows, a kubeconfig that reaches further than it should, a crash, a hang or endless memory on a hostile answer) goes to GitHub's private [Report a vulnerability](https://github.com/binx-packages/kubernetes/security/advisories/new) form, never a public issue.

## Pull requests

Every change comes with a test, and `./test.sh` passes: it runs the tests and requires every line of the package to run. Format with `binx fmt`, and say what changed in the README.

Three rules come before all others. **What comes from outside may be anything**: an answer, a kubeconfig or a manifest that makes no sense is a failure with words, never a crash, a hang or endless memory. **A secret never shows**: not in a failure, a log or a dump. And **the tests reach no cluster**: they use the pretend one, or a server that the test makes on a free port of 127.0.0.1, and never read `~/.kube`.

- **Where things go**: each folder is a topic, and `kubernetes.bx` is only the door. `cluster/` finds a cluster and asks it, `calls/` knows what can be done with resources, `watching/` follows them, `streams/` has logs, commands and ports, `controllers/` and `webhooks/` are what their names say, and `testing/` is the pretend cluster.
- **The types in `resources/` are made by a tool.** Don't edit them. One more is a command: `binx run tools/resources.bx add storage.k8s.io/v1 CSIDriver`, then `binx fmt .`. It also makes the test that every field comes and goes. A field with a known set of values gets a line in `tools/choices.txt`.
- **Tests import the inner files** (`import calls.api`), not the door: those compile in a second or two, and the door takes much longer.
- **A change that touches speed** comes with the numbers of `bench/run.sh` before and after.

For anything bigger than a fix, open an issue first. One pull request per change.

Everything else (how to behave, what makes a good change) is in the [BinX contributing guide](https://github.com/binx-lang/compiler/blob/main/CONTRIBUTING.md).

## License of contributions

This repository is licensed under the [Apache License, Version 2.0](LICENSE). By sending a pull request, you agree that your contribution is licensed the same way (section 5 of the license), including its patent grant. Only send code you wrote yourself, or code whose license allows it.
