package llamacli

// GenerateRequest matches JSON fields used by the HTTP API and inference helpers.
type GenerateRequest struct {
	Prompt string `json:"prompt"`
	Tokens string `json:"tokens,omitempty"`
	Temp   string `json:"temp,omitempty"`
	Model  string `json:"model,omitempty"`
}
