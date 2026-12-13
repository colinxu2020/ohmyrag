package service

import (
	"encoding/json"
	"sync"
	"testing"

	"ragflow/internal/common"
	"ragflow/internal/engine"
)

// recordingMessageQueue is a fake engine.MessageQueue that records publishes.
// It embeds the interface so it satisfies MessageQueue; only PublishTask is
// overridden. Other methods are never called by the publisher under test.
type recordingMessageQueue struct {
	engine.MessageQueue
	mu       sync.Mutex
	subjects []string
	messages []common.TaskMessage
}

func (r *recordingMessageQueue) PublishTask(subject string, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.subjects = append(r.subjects, subject)
	var m common.TaskMessage
	_ = json.Unmarshal(payload, &m)
	r.messages = append(r.messages, m)
	return nil
}

func TestMessageQueueTaskPublisherPublishesIngestionTask(t *testing.T) {
	globalMQ := &recordingMessageQueue{}
	engine.SetMessageQueueEngine(globalMQ)
	defer engine.SetMessageQueueEngine(nil)

	pub := NewMessageQueueTaskPublisher()
	if err := pub.PublishTaskMessage(common.TaskSubject, common.TaskMessage{
		TaskID:   "task-2",
		TaskType: common.TaskTypeIngestionTask,
	}); err != nil {
		t.Fatalf("PublishTaskMessage: %v", err)
	}
	if len(globalMQ.messages) != 1 {
		t.Fatalf("queue got %d publishes, want 1", len(globalMQ.messages))
	}
}
