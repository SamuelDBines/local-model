# Kubernetes — ragserver (embeddingllama)

Deploy **`ghcr.io/samueldbines/ragserver`** — one pod runs chat + embedding `llama-server` and the HTTP API on **:8090**.

```
┌──────────────────┐
│  Other services  │  POST /v1/datasets, /ingest, /query, /search
└────────┬─────────┘
         │  http://ragserver.ragserver.svc.cluster.local:8090
┌────────▼─────────┐
│  Deployment    │  chat llama :8081 + embed llama :8082 + SQLite
│  ragserver     │
└────────┬─────────┘
         ├── PVC models (2× .gguf)
         └── PVC data   (SQLite)
```

Manifests: **`k8s/ragserver/`**

| File | Purpose |
|------|---------|
| `namespace.yaml` | Namespace `ragserver` |
| `configmap.yaml` | Model paths, env, download settings |
| `models-pvc.yaml` | 12Gi for GGUF files |
| `data-pvc.yaml` | 2Gi for `/data/embeddingllama.db` |
| `deployment.yaml` | Single replica, probes on `/health` |
| `service.yaml` | ClusterIP `:8090` |
| `job-download-models.yaml` | Download chat + embed models |
| `job-smoke-test.yaml` | Create dataset → ingest → query |
| `ingress.yaml` | Optional (not in default kustomize) |
| `kustomization.yaml` | `kubectl apply -k k8s/ragserver` |

---

## Prerequisites

- Image pushed: `ghcr.io/samueldbines/ragserver:latest` (see `cmd/embeddingllama/README.md`)
- Cluster node with **≥8Gi RAM** recommended (two models in one pod)
- `kubectl`, storage class for PVCs

If the cluster cannot pull private GHCR images, create an image pull secret and add to the Deployment `spec.template.spec.imagePullSecrets`.

---

## Quick start

```bash
# 1. Deploy namespace, PVCs, config, deployment, service
kubectl apply -k k8s/ragserver/

# 2. Download models (edit configmap first if embed URL needed)
kubectl apply -f k8s/ragserver/job-download-models.yaml
kubectl -n ragserver wait --for=condition=complete job/download-models --timeout=900s

# 3. Wait for pod (model load can take several minutes)
kubectl -n ragserver rollout status deployment/ragserver --timeout=900s
kubectl -n ragserver get pods

# 4. Smoke test
kubectl apply -f k8s/ragserver/job-smoke-test.yaml
kubectl -n ragserver logs job/ragserver-smoke -f
```

---

## In-cluster URL

```text
http://ragserver.ragserver.svc.cluster.local:8090
```

Examples:

```bash
curl http://ragserver.ragserver.svc.cluster.local:8090/health

curl -X POST http://ragserver.ragserver.svc.cluster.local:8090/v1/datasets \
  -H 'Content-Type: application/json' \
  -d '{"tenant":"samuelbines","name":"api-data","description":"from external API"}'
```

---

## Port-forward (local dev)

```bash
kubectl -n ragserver port-forward svc/ragserver 8090:8090
curl http://127.0.0.1:8090/health
```

---

## Config

Edit **`k8s/ragserver/configmap.yaml`** then:

```bash
kubectl apply -k k8s/ragserver/
kubectl -n ragserver rollout restart deployment/ragserver
```

**Embedding model:** if `nomic-embed-text-v1.5.Q8_0.gguf` is not on the kitsune release, set `EMBED_MODEL_URL` to a direct Hugging Face (or other) download URL in the ConfigMap, or copy the file onto the `models` PVC manually.

---

## Image tag

```bash
kubectl apply -k k8s/ragserver/ \
  --kustomize-build-options="--load-restrictor LoadRestrictionsNone"

# Or patch kustomization.yaml:
# images:
#   - name: ghcr.io/samueldbines/ragserver
#     newTag: v0.1.0
```

---

## Optional Ingress

```bash
kubectl apply -f k8s/ragserver/ingress.yaml
```

---

## Teardown

```bash
kubectl delete namespace ragserver
```

---

## Related

- [cmd/embeddingllama/README.md](./cmd/embeddingllama/README.md) — API reference
- [KUBERNETES.md](./KUBERNETES.md) — older `agent` + `llama` split stack (`k8s/`)
