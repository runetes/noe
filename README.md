# Noe: Kubernetes mutating webhook for node architecture selection

Noe is a [mutating webhook](https://kubernetes.io/docs/reference/access-authn-authz/extensible-admission-controllers/) for clusters that mix CPU architectures, such as amd64 and arm64.
When a pod is created, it reads from the registry which architectures each image was built for, and keeps the pod off nodes that cannot run it.
You no longer write `nodeSelector` entries for architecture by hand.

Maturity: [Experimental](https://runetes.dev/#maturity). Noe is a community fork of [adevinta/noe](https://github.com/adevinta/noe).

![Overview diagram](/noe_global_diagram.svg)

## Prerequisites

- A Kubernetes cluster with [cert-manager](https://cert-manager.io/docs/installation/). The chart creates a self-signed `Issuer` for the webhook certificate.
- Helm, Docker with Buildx, and a registry your cluster can pull from.

## Install

This fork has no release and no image you can pull anonymously, so the chart's default `ghcr.io/runetes/noe:latest` does not work for you.
Build the image and install the chart from a clone:

```bash
git clone https://github.com/runetes/noe.git
cd noe
docker buildx build --platform linux/amd64,linux/arm64 \
  -t registry.example.com/noe:v1 --push .
helm upgrade --install noe ./charts/noe \
  --namespace noe --create-namespace \
  --set image.registry=registry.example.com \
  --set image.repository=noe \
  --set image.tag=v1
```

The chart mounts `/var/lib/kubelet/config.json` from the node. If your nodes do not have that file, Noe's pod does not start: add `--set 'dockerConfigPathCandidates=null'`.

With Argo CD, point an Application at `path: charts/noe` and set the same three image values.

## Example

Create any pod. This server-side dry run goes through the webhook without creating it:

```bash
kubectl run probe --image=nginx --dry-run=server -o jsonpath='{.spec.nodeSelector}'
```

```text
{"kubernetes.io/arch":"amd64"}
```

Noe picks as follows:

- If every image supports the preferred architecture (`amd64` by default), it sets `nodeSelector: kubernetes.io/arch`.
- Otherwise it adds a required node affinity listing the architectures all images share.
- If the images share none, the pod is rejected with `could not find a common image architecture across all containers`.
- A pod that already has a `nodeName`, an architecture selector or affinity, or a `metadata.name` field affinity keeps it.

To prefer another architecture for one workload, label its pod template:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      labels:
        app: web
        arch.noe.runetes.dev/preferred: arm64
    spec:
      containers:
      - name: web
        image: nginx
```

If an image has no arm64 build, the pod gets the common architectures instead and the API server returns the warning `could not select preferred arch: arm64`.

**Noe also deletes pods.** A pod running on a node whose OS and architecture one of its images does not offer, with no architecture choice of its own, is deleted so its owner recreates it. A pod with no owner is not recreated. `Ready` pods are skipped, except StatefulSet pods. No flag turns this off.

## Configure

| Chart value | Default | Effect |
|---|---|---|
| `image.registry`, `image.repository`, `image.tag` | `ghcr.io`, `runetes/noe`, `latest` | Image to run. Override all three. |
| `schedulableArchitectures` | `[]` (all) | Architectures Noe may pick. Must include `amd64`, see Known limitations. |
| `proxies` | `[]` | Query a mirror, for example `docker.io=docker-proxy.company.corp`. The pod's image reference is not changed. |
| `privateRegistries` | `[]` | Registry host patterns, such as `*.example.com`, never queried anonymously. |
| `ha.enabled` | `false` | 2 replicas, leader election, a PodDisruptionBudget and anti-affinity across hosts. |
| `kubeletConfig.binDir`, `.configDir`, `.config` | unset | Kubelet credential provider plugins on the node. |
| `dockerConfigPathCandidates` | `[/var/lib/kubelet/config.json]` | Node files mounted for registry credentials. |
| `containerdConfigPathCandidates` | `[/etc/containerd]` | Node directories mounted. Noe only reads `/etc/containerd`. |

`deployment`, `pod`, `serviceaccount`, `issuer`, `certificate`, `mutatingwebhookconfiguration`, `clusterrole` and `clusterrolebinding` each accept `labels` and `annotations`.

For private images Noe tries the pod's `imagePullSecrets`, then the node-level credentials above, then anonymous access.

The chart does not expose these binary flags: `--preferred-arch` (`amd64`), `--system-os` (`linux`), `--metrics-addr` (`:8080`), `--health-probe-addr` (`:8081`), `--cert-dir` (`./`).

The chart grants Noe read access to nodes and **every Secret in the cluster**, plus pod deletion. The webhook covers pods in all namespaces with `failurePolicy: Ignore`.

## Check and troubleshoot

```bash
kubectl -n noe rollout status deployment/noe
kubectl -n noe logs deployment/noe
kubectl get events -A --field-selector reason=AutomaticNodeSelectorInjection
kubectl get events -A --field-selector reason=PlatformMismatch
```

Metrics are on port 8080 at `/metrics`. Start with `noe_hook_arch_selector_injected_total`, `noe_hook_registry_errors_total` and `noe_pods_deletion_total`.

| You see | Likely cause |
|---|---|
| Noe's pod stuck in `ContainerCreating` | The certificate Secret is missing (is cert-manager running?), or a mounted node file does not exist. |
| Pods admitted unchanged | Noe is unreachable or slow, or every image lookup failed. |
| Pod rejected at creation | The images Noe could read share no allowed architecture. |
| One image ignored in the choice | Its lookup failed; Noe decided from the others. |

To check what an image supports yourself (run `docker login` first for a private registry):

```bash
docker manifest inspect docker.io/fluent/fluent-bit:2.1.10
```

Look at `manifests[].platform.architecture` and `.os`.

## Known limitations

- Private images on registries that issue bearer tokens (Docker Hub, GHCR) fail the lookup: Noe requests the token without your credentials.
- An image published as a single manifest, without a manifest list or index, is assumed to be `linux/amd64`, even if it is arm64.
- The `matchNodeLabels` chart value is ignored: the chart never passes `--match-node-labels`.
- `schedulableArchitectures` without `amd64` stops Noe at startup, because the preferred architecture stays `amd64` and the chart cannot change it.
- On a pod that already has required node affinity terms, Noe appends a new term. Terms are ORed, so the pod can still match the old ones and skip the constraint.
- DaemonSet pods are not constrained, because their affinity already names a node.
- Lookups are cached for one hour, so a re-pushed tag is noticed late.

## Documentation

<https://noe.runetes.dev/> has the full flag and metric reference. It is built from [`site/`](site/).

## Develop

```bash
go test ./...
helm template ./charts/noe -f ./charts/noe/values-test-full.yaml
```

Some tests in `pkg/registry` call public registries and need network access.
Read [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE-CONTRIBUTIONS.md](CODE-CONTRIBUTIONS.md) before opening a pull request.

## Licence

[MIT](LICENSE), copyright Adevinta. See also [DISCLAIMER.md](DISCLAIMER.md).
