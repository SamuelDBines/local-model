MODEL=./models/qwen2.5-0.5b-instruct-q4_k_m.gguf
./bin/llama-server \
  -m "$MODEL" \
  --host 127.0.0.1 \
  --port 8080