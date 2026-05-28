MODEL=./models/qwen2.5-0.5b-instruct-q4_k_m.gguf
curl -sS http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "local",
    "messages": [
      {"role": "user", "content": "Say hello in one sentence."}
    ],
    "max_tokens": 64,
    "temperature": 0.2
  }'