// Copyright 2026 The InfiniFlow Authors. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"errors"
	"strings"
)

// ResolveCompletionQuestion picks explicit question/query text before the final user message.
func ResolveCompletionQuestion(question, query string, messages []map[string]interface{}) (string, error) {
	if question != "" {
		return question, nil
	}
	if query != "" {
		return query, nil
	}
	if len(messages) == 0 {
		return "", nil
	}
	message := messages[len(messages)-1]
	if message["role"] != "user" {
		return "", errors.New("The last content of this conversation is not from user.")
	}
	return normalizeMessageContent(message["content"])
}

func normalizeMessageContent(content interface{}) (string, error) {
	if content == nil {
		return "", nil
	}
	if s, ok := content.(string); ok {
		return s, nil
	}
	if arr, ok := content.([]interface{}); ok {
		parts := make([]string, 0, len(arr))
		for _, p := range arr {
			pm, ok := p.(map[string]interface{})
			if !ok {
				continue
			}
			if pm["type"] != "text" {
				continue
			}
			t, _ := pm["text"].(string)
			if t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\n"), nil
	}
	return "", errors.New("messages[].content must be a string or an array of content parts.")
}
