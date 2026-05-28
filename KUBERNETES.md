# Kubernetes — agent + llama.cpp

Run the **localmodel** stack on Kubernetes:

- **`agent-model` ConfigMap** — model file name, URLs, timeouts
- **`download-model` Job** — fetch GGUF into a PVC (once)
- **`llama` Deployment** — `llama-server` (model loaded in memory)
- **`agent` Deployment** — `POST /generate` at `http://agent.localmodel.svc.cluster.local:8787`
- **`agent-smoke-test` Job** — verify the API inside the cluster

```
┌─────────────────┐     POST /generate     ┌─────────────┐     OpenAI API    ┌──────────────┐
│  Your workload  │ ───────────────────► │ agent:8787  │ ────────────────► │ llama:8080   │
│  (same cluster) │                      │ Deployment  │                   │ Deployment   │
└─────────────────┘                      └─────────────┘                   └──────┬───────┘
                                                                                    │
                                                                              PVC /models
                                                                              (*.gguf)
```

**See also:** [LLAMA-CPP.md](./LLAMA-CPP.md), [DOCKER.md](./DOCKER.md)

---

## Prerequisites

- Kubernetes cluster (kind, minikube, Docker Desktop K8s, or cloud)
- `kubectl`, `docker`
- Enough **memory** on the node for the model (≥2Gi for the default 0.5B Q4; more for larger models)

---

## 1. Build images

From repo root:

```bash
chmod +x scripts/k8s-build-images.sh
./scripts/k8s-build-images.sh
```

Images default to:

- `localmodel/llama-server:latest`
- `localmodel/agent:latest`

Override tag:

```bash
TAG=v1 ./scripts/k8s-build-images.sh
```

### Load into a local cluster (kind)

```bash
kind load docker-image localmodel/llama-server:latest localmodel/agent:latest
```

### Push to a registry (cloud / remote cluster)

```bash
REG=ghcr.io/youruser
docker tag localmodel/llama-server:latest ${REG}/llama-server:latest
docker tag localmodel/agent:latest ${REG}/agent:latest
docker push ${REG}/llama-server:latest
docker push ${REG}/agent:latest
```

Edit `k8s/kustomization.yaml` `images:` section (or patch Deployments) to use your registry.

---

## 2. Configure the agent model

Edit **`k8s/agent-model-configmap.yaml`**:

```yaml
data:
  MODEL_FILE: "qwen2.5-0.5b-instruct-q4_k_m.gguf"
  MODEL_VERSION: "v0.0.1"
  MODEL_REPO: "SamuelDBines/kitsune-models"
  MODE: "server"
  LLAMA_SERVER_URL: "http://llama:8080"
  # ...
```

This ConfigMap is the **agent model** definition: which GGUF to mount and how `agent serve` connects to `llama-server`.

Apply everything except smoke test:

```bash
kubectl apply -k k8s/
```

Or step by step:

```bash
kubectl apply -f k8s/namespace.yaml
kubectl apply -f k8s/agent-model-configmap.yaml
kubectl apply -f k8s/models-pvc.yaml
```

---

## 3. Download model (Job)

```bash
kubectl apply -f k8s/job-download-model.yaml
kubectl -n localmodel wait --for=condition=complete job/download-model --timeout=600s
kubectl -n localmodel logs job/download-model
```

Re-run safely if the file already exists on the PVC (Job skips download).

---

## 4. Start llama + agent (Deployments)

Included in `kubectl apply -k k8s/`:

```bash
kubectl -n localmodel rollout status deployment/llama --timeout=600s
kubectl -n localmodel rollout status deployment/agent --timeout=120s
kubectl -n localmodel get pods,svc
```

**In-cluster URLs:**

| Service | URL |
|---------|-----|
| Agent API | `http://agent.localmodel.svc.cluster.local:8787/generate` |
| Llama (direct) | `http://llama.localmodel.svc.cluster.local:8080/v1/chat/completions` |

Short names inside namespace `localmodel`: `http://agent:8787`, `http://llama:8080`.

---

## 5. Smoke test (Job)

```bash
kubectl apply -f k8s/job-smoke-test.yaml
kubectl -n localmodel wait --for=condition=complete job/agent-smoke-test --timeout=600s
kubectl -n localmodel logs job/agent-smoke-test
```

Expected: JSON with `"output":"..."`.

---

## 6. Call from another Pod

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: llm-client
  namespace: localmodel
spec:
  restartPolicy: Never
  containers:
    - name: curl
      image: curlimages/curl:8.5.0
      command:
        - curl
        - -sS
        - -X
        - POST
        - http://agent:8787/generate
        - -H
        - Content-Type: application/json
        - -d
        - '{"prompt":"Explain Kubernetes Jobs","tokens":"64"}'
```

---

## 7. Expose outside the cluster (optional)

Internal only by default. For dev port-forward:

```bash
kubectl -n localmodel port-forward svc/agent 8787:8787
```

```bash
curl -sS http://127.0.0.1:8787/generate \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"hi","tokens":"32"}'
```

Production: `Ingress`, `Gateway API`, or internal-only Service mesh.

---

## File reference

| File | Kind | Purpose |
|------|------|---------|
| `k8s/namespace.yaml` | Namespace | `localmodel` |
| `k8s/agent-model-configmap.yaml` | ConfigMap | Model + agent env |
| `k8s/models-pvc.yaml` | PVC | 5Gi for `.gguf` |
| `k8s/job-download-model.yaml` | Job | Download GGUF to PVC |
| `k8s/llama-deployment.yaml` | Deployment + Service | `llama-server` |
| `k8s/agent-deployment.yaml` | Deployment + Service | `agent serve` |
| `k8s/job-smoke-test.yaml` | Job | API smoke test |
| `k8s/kustomization.yaml` | Kustomize | Bundle apply |
| `scripts/k8s-build-images.sh` | Script | Build Docker images |

---

## Operations

**Change model:** update ConfigMap, re-run download Job if new file, restart llama:

```bash
kubectl -n localmodel rollout restart deployment/llama
```

**Scale:** keep `llama` at **1 replica** (one loaded model per PVC). `agent` can scale if each instance points at the same `llama` Service (stateless when `USE_HISTORY=false`).

**Logs:**

```bash
kubectl -n localmodel logs deployment/llama -f
kubectl -n localmodel logs deployment/agent -f
```

**Teardown:**

```bash
kubectl delete namespace localmodel
```

---

## Troubleshooting

| Symptom | Fix |
|---------|-----|
| `llama` CrashLoop, model not found | Run `download-model` Job; check `MODEL_FILE` in ConfigMap |
| `llama` slow Ready | First load mmap’s GGUF; increase `readinessProbe.failureThreshold` |
| Agent 502 / connection errors | Wait for `llama` ready; check `LLAMA_SERVER_URL=http://llama:8080` |
| `ImagePullBackOff` | Build/load images (`kind load`) or push to registry and update image names |
| OOMKilled on `llama` | Increase memory limits; use smaller quant / model |
| PVC pending | Install a StorageClass or use `minikube` / cloud default provisioner |

---

## Quick start (copy-paste)

```bash
./scripts/k8s-build-images.sh
kind load docker-image localmodel/llama-server:latest localmodel/agent:latest   # if using kind

kubectl apply -k k8s/
kubectl apply -f k8s/job-download-model.yaml
kubectl -n localmodel wait --for=condition=complete job/download-model --timeout=600s
kubectl -n localmodel wait --for=condition=available deployment/llama --timeout=600s
kubectl -n localmodel wait --for=condition=available deployment/agent --timeout=120s

kubectl apply -f k8s/job-smoke-test.yaml
kubectl -n localmodel wait --for=condition=complete job/agent-smoke-test --timeout=600s
kubectl -n localmodel logs job/agent-smoke-test
```
