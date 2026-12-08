// Package glm holds panda-ramen's GLM Coding Plan rules. GLM has no client
// of its own: it is the router's openai_compat provider, configured in
// configs/panda.example.toml, so its tool calls run through panda's native
// tools and the panda permission funnel. The package adds the max_tokens
// floor (MaxTokensFloor); its tests pin the profile and the wire format
// against a mock server.
package glm
