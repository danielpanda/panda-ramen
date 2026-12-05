package glm

import "strings"

// Floor is the smallest max_tokens panda sends to a GLM model. glm-5.3-flash
// always reasons before it answers (it ignores thinking = disabled), so a
// small budget (session titles ask for 48 tokens, memory capture for 1024)
// is spent on reasoning and the reply text comes back empty.
const Floor = 16384

// MaxTokensFloor is panda's openai.MaxTokensFloor: Floor for a GLM model (a
// model id starting with "glm-", after any "vendor/" prefix), else 0. It keys
// on the model, so the floor follows GLM through any openai_compat provider.
func MaxTokensFloor(_, model string) int {
	id := model[strings.LastIndex(model, "/")+1:]
	if strings.HasPrefix(strings.ToLower(id), "glm-") {
		return Floor
	}
	return 0
}
